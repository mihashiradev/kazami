package notify

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

const (
	// Timeout limits one request.
	Timeout   = 10 * time.Second
	maxAnswer = 64 << 10

	// SignatureHeader carries the signature of a webhook: t=<unix time>,v1=<hex of HMAC-SHA256 of
	// "<unix time>.<body>">.
	SignatureHeader = "X-Kazami-Signature"
)

// Sender sends messages.
type Sender struct {
	Net safenet.Net
	// Addresses of the services, other ones in tests.
	Telegram, PagerDuty, IncidentIO, Pushover string
}

// NewSender makes a sender for the real services.
func NewSender(n safenet.Net) Sender {
	n.Timeout = Timeout
	return Sender{
		Net: n, Telegram: "https://api.telegram.org", PagerDuty: "https://events.pagerduty.com", IncidentIO: "https://api.incident.io",
		Pushover: "https://api.pushover.net",
	}
}

// Error explains why a message was not delivered.
type Error struct {
	Text string
	// Final means that there is no use to try again.
	Final bool
	After time.Duration // how long the service asks to wait
	// Gone means that the address does not exist any more and never will.
	Gone bool
}

func (e *Error) Error() string { return e.Text }

// Post is the mail server of an organization, nil if mail is off.
type Post = *mail.Server

// Send delivers a message to a channel. Services that keep one incident for one alert get a request
// for each alert.
func (s Sender) Send(ctx context.Context, c Channel, m Message, post Post) error {
	each := func(fn func(alerting.Alert) error) error {
		for _, a := range m.Alerts {
			if err := fn(a); err != nil {
				return err
			}
		}
		return nil
	}
	switch c.Type {
	case Telegram:
		return s.telegram(ctx, c, m)
	case Slack:
		_, err := s.post(ctx, c.Lang, c.Secret, slackBody(m.card(c.Lang)), nil)
		return err
	case Discord:
		_, err := s.post(ctx, c.Lang, c.Secret, discordBody(m.card(c.Lang)), nil)
		return err
	case Teams:
		_, err := s.post(ctx, c.Lang, c.Secret, teamsBody(m.card(c.Lang)), nil)
		return err
	case Mattermost:
		_, err := s.post(ctx, c.Lang, c.Secret, mattermostBody(m.card(c.Lang)), nil)
		return err
	case Matrix:
		return s.matrix(ctx, c, m)
	case Ntfy:
		return s.ntfy(ctx, c, m)
	case Gotify:
		return s.gotify(ctx, c, m)
	case Pushover:
		return s.pushover(ctx, c, m)
	case Push:
		return s.push(ctx, c, m)
	case Email:
		return s.email(ctx, c, m, post)
	case Webhook:
		return each(func(a alerting.Alert) error { return s.webhook(ctx, c, m, a) })
	case PagerDuty:
		return each(func(a alerting.Alert) error { return s.pagerDuty(ctx, c, m, a) })
	case IncidentIO:
		return each(func(a alerting.Alert) error { return s.incidentIO(ctx, c, m, a) })
	}
	return &Error{Text: "unknown type of channel " + c.Type, Final: true}
}

func (s Sender) post(ctx context.Context, lang i18n.Lang, to string, body any, headers map[string]string) ([]byte, error) {
	return s.request(ctx, lang, http.MethodPost, to, body, headers)
}

// request sends JSON. An answer that is not 2xx becomes an error with the words of the service.
func (s Sender) request(ctx context.Context, lang i18n.Lang, method, to string, body any, headers map[string]string) ([]byte, error) {
	raw, ok := body.([]byte)
	if !ok {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, to, bytes.NewReader(raw))
	if err != nil {
		return nil, &Error{Text: i18n.T(lang, apperr.M("net.failed")), Final: true}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Kazami")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return s.do(s.Net.Client(), lang, req)
}

func (s Sender) do(client *http.Client, lang i18n.Lang, req *http.Request) ([]byte, error) {
	res, err := client.Do(req) //nolint:gosec // both clients of safenet check the address before they connect
	if err != nil {
		// The text of the error has the address, and the address may be a secret.
		return nil, &Error{Text: i18n.T(lang, *check.Network(err)), Final: errors.Is(err, safenet.ErrBlocked)}
	}
	defer func() { _ = res.Body.Close() }()
	answer, _ := io.ReadAll(io.LimitReader(res.Body, maxAnswer)) // the status is enough
	if res.StatusCode/100 == 2 {
		return answer, nil
	}
	e := &Error{Text: fmt.Sprintf("%d %s", res.StatusCode, http.StatusText(res.StatusCode)), Gone: res.StatusCode == http.StatusGone || res.StatusCode == http.StatusNotFound}
	if words := reason(answer); words != "" {
		e.Text += ": " + words
	}
	switch code := res.StatusCode; {
	case code == http.StatusRequestTimeout, code == http.StatusTooEarly, code == http.StatusTooManyRequests:
		if sec, err := strconv.ParseFloat(res.Header.Get("Retry-After"), 64); err == nil && sec > 0 {
			e.After = time.Duration(min(sec, 3600) * float64(time.Second))
		}
	case code < 500:
		e.Final = true
	}
	return answer, e
}

// reason finds an explanation in the answer of a service.
func reason(answer []byte) string {
	var body struct {
		Description string `json:"description"`
		Message     string `json:"message"`
		Error       any    `json:"error"`
		Errors      []any  `json:"errors"`
	}
	if json.Unmarshal(answer, &body) == nil {
		text, _ := body.Error.(string)
		if text = cmp.Or(body.Description, body.Message, text); text == "" && len(body.Errors) > 0 {
			text = fmt.Sprint(body.Errors[0])
		}
		return short(text, 200)
	}
	if text := strings.TrimSpace(string(answer)); !strings.HasPrefix(text, "<") { // not a page
		return short(strings.ToValidUTF8(text, ""), 200)
	}
	return ""
}

func mark(c card) string {
	switch {
	case c.Resolved:
		return "🟢"
	case c.Color == colors[alerting.Critical]:
		return "🔴"
	case c.Color == colors[alerting.Warning]:
		return "🟠"
	}
	return "🔵"
}

func (s Sender) telegram(ctx context.Context, c Channel, m Message) error {
	card := m.card(c.Lang)
	var b strings.Builder
	fmt.Fprintf(&b, "%s <b>%s</b>\n", mark(card), html.EscapeString(card.Title))
	for _, i := range card.Items {
		b.WriteString("\n")
		if i.Title != "" {
			title := html.EscapeString(i.Title)
			if i.URL != "" {
				title = fmt.Sprintf("<a href=\"%s\">%s</a>", html.EscapeString(i.URL), title)
			}
			fmt.Fprintf(&b, "<b>%s</b>\n", title)
		}
		if i.Text != "" {
			b.WriteString(html.EscapeString(i.Text) + "\n")
		}
		if i.Line != "" {
			fmt.Fprintf(&b, "<blockquote>%s</blockquote>\n", html.EscapeString(i.Line))
		}
		if i.Labels != "" {
			fmt.Fprintf(&b, "<code>%s</code>\n", html.EscapeString(short(i.Labels, 250)))
		}
	}
	if card.More != "" {
		b.WriteString("\n" + html.EscapeString(card.More) + "\n")
	}
	fmt.Fprintf(&b, "\n<a href=\"%s\">%s</a>", html.EscapeString(card.URL), html.EscapeString(card.OpenText))
	return s.telegramCall(ctx, c.Lang, c.Secret, "sendMessage", map[string]any{
		"chat_id": c.Config.Chat, "text": b.String(), "parse_mode": "HTML", "link_preview_options": map[string]bool{"is_disabled": true},
	}, nil)
}

// telegramCall calls a method of a bot. The result goes to out.
func (s Sender) telegramCall(ctx context.Context, lang i18n.Lang, token, method string, body, out any) error {
	answer, err := s.post(ctx, lang, s.Telegram+"/bot"+token+"/"+method, body, nil)
	var res struct {
		Result     json.RawMessage `json:"result"`
		Parameters struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	known := json.Unmarshal(answer, &res) == nil
	if err != nil {
		var e *Error
		if errors.As(err, &e) && known && res.Parameters.RetryAfter > 0 {
			e.After = time.Duration(res.Parameters.RetryAfter) * time.Second
		}
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(res.Result, out)
}

// TelegramUser is a bot or a person.
type TelegramUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// TelegramUpdate is a message that a bot has received.
type TelegramUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  struct {
		Text string       `json:"text"`
		From TelegramUser `json:"from"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
	} `json:"message"`
}

// TelegramBot returns the name of a bot.
func (s Sender) TelegramBot(ctx context.Context, lang i18n.Lang, token string) (bot TelegramUser, err error) {
	err = s.telegramCall(ctx, lang, token, "getMe", map[string]any{}, &bot)
	return bot, err
}

// TelegramUpdates waits a few seconds for messages to a bot.
func (s Sender) TelegramUpdates(ctx context.Context, lang i18n.Lang, token string, offset int64) (list []TelegramUpdate, err error) {
	const seconds = 5 // less than Timeout
	err = s.telegramCall(ctx, lang, token, "getUpdates", map[string]any{"offset": offset, "timeout": seconds, "allowed_updates": []string{"message"}}, &list)
	return list, err
}

// TelegramSay sends a plain text.
func (s Sender) TelegramSay(ctx context.Context, lang i18n.Lang, token string, chat int64, text string) error {
	return s.telegramCall(ctx, lang, token, "sendMessage", map[string]any{"chat_id": chat, "text": text}, nil)
}

type object = map[string]any

// slackText escapes what Slack takes for its own markup.
var slackText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func slackBody(c card) any {
	text := func(s string) object { return object{"type": "mrkdwn", "text": slackText.Replace(s)} }
	small := func(s string) object { return object{"type": "context", "elements": []object{text(s)}} }
	var blocks []object
	for _, i := range c.Items {
		body := text(i.Text)
		if i.Title != "" {
			title := slackText.Replace(i.Title)
			if i.URL != "" {
				title = "<" + i.URL + "|" + strings.ReplaceAll(title, "|", "/") + ">"
			}
			body["text"] = "*" + title + "*\n" + slackText.Replace(i.Text)
		}
		if i.Title != "" || i.Text != "" {
			blocks = append(blocks, object{"type": "section", "text": body})
		}
		if i.Line != "" { // plain text has no mentions and no markup
			blocks = append(blocks, object{"type": "section", "text": object{"type": "plain_text", "text": i.Line, "emoji": false}})
		}
		if i.Labels != "" {
			blocks = append(blocks, small(i.Labels))
		}
	}
	if c.More != "" {
		blocks = append(blocks, small(c.More))
	}
	blocks = append(blocks, object{"type": "actions", "elements": []object{
		{"type": "button", "text": object{"type": "plain_text", "text": c.OpenText}, "url": c.URL},
	}})
	title := mark(c) + " " + c.Title
	return object{
		"text":        "*" + slackText.Replace(title) + "*",
		"attachments": []object{{"color": fmt.Sprintf("#%06X", c.Color), "fallback": title, "blocks": blocks}},
	}
}

// discordText escapes the markup of Discord. Mentions are turned off by allowed_mentions.
var discordText = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "~", `\~`, "|", `\|`, ">", `\>`, "[", `\[`, "]", `\]`)

func discordBody(c card) any {
	var b strings.Builder
	for _, i := range c.Items {
		if i.Title != "" {
			title := discordText.Replace(i.Title)
			if i.URL != "" {
				title = "[" + title + "](" + i.URL + ")"
			}
			b.WriteString("**" + title + "**\n")
		}
		if i.Text != "" {
			b.WriteString(discordText.Replace(i.Text) + "\n")
		}
		if i.Line != "" {
			b.WriteString("```\n" + strings.ReplaceAll(i.Line, "```", "'''") + "\n```\n")
		}
		if i.Labels != "" {
			b.WriteString("-# " + discordText.Replace(short(i.Labels, 250)) + "\n")
		}
	}
	b.WriteString(discordText.Replace(c.More))
	return object{
		"username": "Kazami", "allowed_mentions": object{"parse": []string{}},
		"embeds": []object{{"title": short(mark(c)+" "+c.Title, 250), "url": c.URL, "description": short(b.String(), 4000), "color": c.Color}},
	}
}

func (s Sender) email(ctx context.Context, c Channel, m Message, post Post) error {
	to := c.Config.Recipients()
	if post == nil || len(to) == 0 {
		return &Error{Text: i18n.T(c.Lang, apperr.M("notify.err.mailOff")), Final: true}
	}
	card := m.card(c.Lang)
	raw := func(s string) apperr.Msg { return apperr.M("mail.raw", "text", s) }
	letter := mail.Letter{
		To: to[0], Also: to[1:], Lang: c.Lang, Subject: raw(mark(card) + " " + card.Title), Title: raw(card.Title),
		Button: &mail.Button{Text: raw(card.OpenText), URL: card.URL}, Footer: apperr.M("mail.footer", "hub", m.Hub),
	}
	add := func(texts ...string) {
		for _, text := range texts {
			if text != "" {
				letter.Text = append(letter.Text, raw(text))
			}
		}
	}
	for _, i := range card.Items {
		add(i.Title, i.Text, i.Line, i.Labels)
	}
	add(card.More)
	if err := mail.Send(ctx, s.Net, *post, letter); err != nil {
		return &Error{Text: i18n.T(c.Lang, *mail.Reason(err))}
	}
	return nil
}

// HookBody is what webhooks get.
type HookBody struct {
	Version int       `json:"version"`
	Kind    string    `json:"kind"`
	Org     string    `json:"org"`
	Project string    `json:"project,omitempty"`
	Alert   HookAlert `json:"alert"`
}

// HookAlert is an alert in a webhook.
type HookAlert struct {
	Key       string            `json:"key"`
	Rule      string            `json:"rule"`
	Name      string            `json:"name"`
	Severity  string            `json:"severity"`
	State     string            `json:"state"`
	Value     float64           `json:"value"`
	ValueText string            `json:"valueText"`
	Summary   string            `json:"summary"`
	Labels    map[string]string `json:"labels"`
	StartsAt  time.Time         `json:"startsAt"`
	EndsAt    *time.Time        `json:"endsAt,omitempty"`
	URL       string            `json:"url"`
	Line      *alerting.Line    `json:"line,omitempty"`  // of a log, for alerts on logs
	Cause     *alerting.Cause   `json:"cause,omitempty"` // why a container or a service of a cluster has failed
}

// Sign makes the signature of a webhook.
func Sign(secret string, at time.Time, body []byte) string {
	t := strconv.FormatInt(at.Unix(), 10)
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(t + "."))
	h.Write(body)
	return "t=" + t + ",v1=" + hex.EncodeToString(h.Sum(nil))
}

func (s Sender) webhook(ctx context.Context, c Channel, m Message, a alerting.Alert) error {
	body := HookBody{Version: 1, Kind: m.Kind, Org: m.Org, Project: a.Project, Alert: HookAlert{
		Key: a.ID, Rule: a.Rule, Name: Name(a, c.Lang), Severity: a.Severity, State: "firing", Value: a.Value,
		ValueText: alerting.FormatValue(a.Value, a.Unit, string(c.Lang)), Summary: Summary(a, c.Lang),
		Labels: a.Labels, StartsAt: a.FiredAt.UTC(), URL: m.link(&a), Line: a.Line, Cause: a.Cause,
	}}
	if m.Kind == alerting.KindResolved {
		at := m.At.UTC()
		body.Alert.State, body.Alert.EndsAt = "resolved", &at
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	headers := map[string]string{}
	if c.Secret != "" {
		headers[SignatureHeader] = Sign(c.Secret, time.Now(), raw)
	}
	_, err = s.post(ctx, c.Lang, c.Config.URL, raw, headers)
	return err
}

func (s Sender) pagerDuty(ctx context.Context, c Channel, m Message, a alerting.Alert) error {
	return incident(m, func(open bool) error {
		body := object{"routing_key": c.Secret, "event_action": "resolve", "dedup_key": a.ID}
		if open {
			body["event_action"], body["client"], body["client_url"] = "trigger", "Kazami", m.link(&a)
			body["payload"] = object{
				"summary": short(Name(a, c.Lang)+": "+withLine(Summary(a, c.Lang), a, c.Lang), 1000), "source": cmp.Or(a.Labels["host"], a.Labels["service"], m.Org),
				"severity": a.Severity, "timestamp": a.FiredAt.UTC().Format(time.RFC3339), "custom_details": a.Labels,
			}
		}
		_, err := s.post(ctx, c.Lang, s.PagerDuty+"/v2/enqueue", body, nil)
		return err
	})
}

func (s Sender) incidentIO(ctx context.Context, c Channel, m Message, a alerting.Alert) error {
	return incident(m, func(open bool) error {
		status := "resolved"
		if open {
			status = "firing"
		}
		_, err := s.post(ctx, c.Lang, s.IncidentIO+"/v2/alert_events/http/"+url.PathEscape(c.Config.Source), object{
			"title": Name(a, c.Lang), "description": withLine(Summary(a, c.Lang), a, c.Lang), "deduplication_key": a.ID, "status": status, "source_url": m.link(&a), "metadata": a.Labels,
		}, map[string]string{"Authorization": "Bearer " + c.Secret})
		return err
	})
}

// withLine adds the cause and the line of a log to the text of an alert.
func withLine(text string, a alerting.Alert, lang i18n.Lang) string {
	parts := []string{text, Cause(a, lang)}
	switch {
	case a.Line != nil:
		parts = append(parts, a.Line.Text)
	case a.Cause != nil:
		parts = append(parts, a.Cause.Line)
	}
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), "\n")
}

// incident opens or closes an incident. A test does both, so that nothing stays open.
func incident(m Message, send func(open bool) error) error {
	if m.Kind != alerting.KindResolved {
		if err := send(true); err != nil || m.Kind != KindTest {
			return err
		}
	}
	return send(false)
}
