package notify

import (
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/valid"
)

// Types of channels.
const (
	Telegram   = "telegram"
	Slack      = "slack"
	Discord    = "discord"
	Email      = "email"
	Webhook    = "webhook"
	PagerDuty  = "pagerduty"
	IncidentIO = "incidentio"
)

const (
	maxRecipients = 20
	maxSecret     = 2000
)

// Config holds the fields of a channel that are not secret. Every type uses its own.
type Config struct {
	Chat    string `json:"chat,omitempty" description:"Telegram: @name of a channel or the number of a chat"`
	Channel string `json:"channel,omitempty" description:"Slack and Discord: a caption for people"`
	To      string `json:"to,omitempty" description:"Email: addresses separated by commas"`
	URL     string `json:"url,omitempty" description:"Webhook: the address"`
	Source  string `json:"source,omitempty" description:"incident.io: the id of the HTTP alert source"`
}

// Channel is where messages go.
type Channel struct {
	Type   string
	Config Config
	// Secret is the token of a Telegram bot, the address of a Slack or Discord webhook, the key for
	// signatures of a webhook, the key of PagerDuty or the token of incident.io.
	Secret string
	Lang   i18n.Lang
}

var (
	reBot    = regexp.MustCompile(`^\d{3,20}:[A-Za-z0-9_-]{20,100}$`)
	reChat   = regexp.MustCompile(`^(@[A-Za-z][A-Za-z0-9_]{3,63}|-?\d{1,20})$`)
	reSource = regexp.MustCompile(`^[A-Za-z0-9_-]{4,100}$`)
	reKey    = regexp.MustCompile(`^[A-Za-z0-9]{8,64}$`)
)

func webAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil && len(s) <= maxSecret
}

// Recipients splits a list of addresses.
func (c Config) Recipients() []string {
	var out []string
	for part := range strings.FieldsFuncSeq(c.To, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		if part = strings.TrimSpace(part); part != "" && !slices.Contains(out, part) {
			out = append(out, part)
		}
	}
	return out
}

func goodRecipients(list []string) bool {
	return len(list) > 0 && len(list) <= maxRecipients && !slices.ContainsFunc(list, func(s string) bool {
		a, err := mail.ParseAddress(s)
		return err != nil || a.Address != s || !valid.Email(s)
	})
}

// Validate tidies the fields and reports problems. Fields of other types are dropped.
func (c *Channel) Validate(f apperr.Fields) {
	in := c.Config
	c.Config, c.Secret = Config{}, strings.TrimSpace(c.Secret)
	secret := func(ok bool, key string) {
		if c.Secret == "" {
			f.Add("secret", "err.required")
		} else if !ok {
			f.Add("secret", key)
		}
	}
	switch c.Type {
	case Telegram:
		secret(reBot.MatchString(c.Secret), "notify.err.bot")
		if c.Config.Chat = strings.TrimSpace(in.Chat); !reChat.MatchString(c.Config.Chat) {
			f.Add("chat", "notify.err.chat")
		}
	case Slack, Discord:
		secret(webAddress(c.Secret), "notify.err.url")
		if c.Config.Channel = strings.TrimSpace(in.Channel); !valid.Text(c.Config.Channel, 0, 100) {
			f.Add("channel", "err.value")
		}
	case Email:
		list := in.Recipients()
		if !goodRecipients(list) {
			f.Add("to", "notify.err.to")
		}
		c.Config.To, c.Secret = strings.Join(list, ", "), ""
	case Webhook:
		if c.Config.URL = strings.TrimSpace(in.URL); !webAddress(c.Config.URL) {
			f.Add("url", "notify.err.url")
		}
	case PagerDuty:
		secret(reKey.MatchString(c.Secret), "notify.err.key")
	case IncidentIO:
		secret(len(c.Secret) >= 10, "notify.err.key")
		if c.Config.Source = strings.TrimSpace(in.Source); !reSource.MatchString(c.Config.Source) {
			f.Add("source", "notify.err.source")
		}
	default:
		f.Add("type", "err.value")
	}
	if len(c.Secret) > maxSecret || strings.ContainsAny(c.Secret, "\r\n") {
		f.Add("secret", "err.value")
	}
}
