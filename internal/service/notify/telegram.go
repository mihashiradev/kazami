package notify

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	send "github.com/mihashiradev/kazami/internal/notify"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// linkLife is how long a link to a bot works.
const linkLife = 15 * time.Minute

// link waits until a person writes to the bot.
type link struct {
	user, org, channel string
	lang               i18n.Lang
	until              time.Time
	err                string
}

// TelegramLink is the chat of a person with the bot of an organization.
type TelegramLink struct {
	Org      string     `json:"org" description:"Short name"`
	OrgName  string     `json:"orgName"`
	Ready    bool       `json:"ready" description:"The organization has a Telegram channel, whose bot can write to people"`
	Linked   bool       `json:"linked"`
	Username string     `json:"username" description:"Of the person in Telegram"`
	LinkedAt *time.Time `json:"linkedAt"`
	Error    string     `json:"error" description:"Why the bot cannot be listened to"`
}

// bot finds the channel whose bot writes to people: the first Telegram channel that is on.
func (s *Service) bot(ctx context.Context, org string) (*db.Channel, error) {
	rows, err := s.Store.Read().ListChannels(ctx, org)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(rows, func(c db.Channel) bool { return c.Type == send.Telegram && c.Enabled })
	if i < 0 {
		return nil, nil //nolint:nilnil // there is no bot
	}
	return &rows[i], nil
}

// TelegramLinks lists the organizations of a person.
func (s *Service) TelegramLinks(ctx context.Context, who *core.Identity) ([]TelegramLink, error) {
	rows, err := s.Store.Read().ListTelegramLinks(ctx, who.User.ID)
	if err != nil {
		return nil, err
	}
	out := []TelegramLink{}
	for _, m := range who.Orgs {
		bot, err := s.bot(ctx, m.Org.ID)
		if err != nil {
			return nil, err
		}
		l := TelegramLink{Org: m.Org.Slug, OrgName: m.Org.Name, Ready: bot != nil}
		for _, r := range rows {
			if r.UserTelegram.OrgID == m.Org.ID {
				l.Linked, l.Username, l.LinkedAt = true, r.UserTelegram.Username, core.MillisPtr(&r.UserTelegram.LinkedAt)
			}
		}
		s.mu.Lock()
		for _, w := range s.links {
			if w.user == who.User.ID && w.org == m.Org.ID {
				l.Error = w.err
			}
		}
		s.mu.Unlock()
		out = append(out, l)
	}
	return out, nil
}

// StartedLink is a link that a person opens in Telegram.
type StartedLink struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// StartTelegram makes a link to the bot. A bot cannot write first, so the person has to press Start.
func (s *Service) StartTelegram(ctx context.Context, who *core.Identity, org string) (StartedLink, error) {
	i := slices.IndexFunc(who.Orgs, func(m core.Membership) bool { return m.Org.Slug == org && m.Closed() == nil })
	if i < 0 {
		return StartedLink{}, apperr.NotFound()
	}
	orgID := who.Orgs[i].Org.ID
	row, err := s.bot(ctx, orgID)
	if err != nil {
		return StartedLink{}, err
	}
	if row == nil {
		return StartedLink{}, apperr.New(http.StatusConflict, "no_bot", "notify.err.noBot")
	}
	c, err := s.channelOf(*row)
	if err != nil {
		return StartedLink{}, err
	}
	if after, ok := s.tests.Take("link:" + who.User.ID); !ok {
		return StartedLink{}, apperr.TooMany(after)
	}
	bot, err := s.Sender.TelegramBot(ctx, who.Lang, c.Secret)
	if err != nil {
		return StartedLink{}, telegramError(err)
	}
	code, until := rand.Text(), s.Now().Add(linkLife)
	s.mu.Lock()
	for old, w := range s.links {
		if w.user == who.User.ID && w.org == orgID || s.Now().After(w.until) {
			delete(s.links, old)
		}
	}
	s.links[code] = &link{user: who.User.ID, org: orgID, channel: row.ID, lang: i18n.Lang(who.User.Lang), until: until}
	listening := s.polls[row.ID]
	s.polls[row.ID] = true
	s.mu.Unlock()
	if !listening {
		s.Go("telegram-link", func(ctx context.Context) error { s.listen(ctx, row.ID, c.Secret); return nil })
	}
	return StartedLink{URL: "https://t.me/" + bot.Username + "?start=" + code, ExpiresAt: until}, nil
}

func telegramError(err error) error {
	var e *send.Error
	if errors.As(err, &e) {
		return apperr.New(http.StatusBadGateway, "telegram", "err.raw", "text", "Telegram: "+e.Text)
	}
	return err
}

// waiting reports whether somebody still has to write to a bot. If not, the bot is not listened to
// any more.
func (s *Service) waiting(channel string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now()
	for _, w := range s.links {
		if w.channel == channel && w.err == "" && now.Before(w.until) {
			return true
		}
	}
	delete(s.polls, channel)
	return false
}

// listen reads messages to a bot while somebody has a link to it.
func (s *Service) listen(ctx context.Context, channel, token string) {
	offset, failures := int64(0), 0
	for ctx.Err() == nil && s.waiting(channel) {
		list, err := s.Sender.TelegramUpdates(ctx, i18n.Default, token, offset)
		if err != nil {
			failures++
			var e *send.Error
			if errors.As(err, &e) && (e.Final || failures >= 5) {
				s.mu.Lock()
				for _, w := range s.links {
					if w.channel == channel {
						w.err = e.Text
					}
				}
				s.mu.Unlock()
				continue
			}
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
			continue
		}
		failures = 0
		for _, u := range list {
			offset = u.UpdateID + 1
			if err := s.linked(ctx, channel, token, u); err != nil {
				s.Log.ErrorContext(ctx, "telegram chat is not saved", "error", err)
			}
		}
	}
}

func (s *Service) linked(ctx context.Context, channel, token string, u send.TelegramUpdate) error {
	code, ok := strings.CutPrefix(strings.TrimSpace(u.Message.Text), "/start ")
	if !ok || u.Message.Chat.Type != "private" {
		return nil
	}
	s.mu.Lock()
	w := s.links[code]
	if w == nil || w.channel != channel || s.Now().After(w.until) {
		s.mu.Unlock()
		return nil
	}
	delete(s.links, code)
	s.mu.Unlock()
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.PutTelegramLink(ctx, db.PutTelegramLinkParams{
			OrgID: w.org, UserID: w.user, ChannelID: channel, ChatID: u.Message.Chat.ID, Username: u.Message.From.Username, LinkedAt: s.Now().UnixMilli(),
		})
	}); err != nil {
		return err
	}
	return s.Sender.TelegramSay(ctx, w.lang, token, u.Message.Chat.ID, i18n.T(w.lang, apperr.M("notify.linked")))
}

// UnlinkTelegram forgets the chat of a person.
func (s *Service) UnlinkTelegram(ctx context.Context, who *core.Identity, org string) error {
	i := slices.IndexFunc(who.Orgs, func(m core.Membership) bool { return m.Org.Slug == org })
	if i < 0 {
		return apperr.NotFound()
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.DeleteTelegramLink(ctx, db.DeleteTelegramLinkParams{OrgID: who.Orgs[i].Org.ID, UserID: who.User.ID})
	})
}
