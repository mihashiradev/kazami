package watch

import (
	"bytes"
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

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// The formats are those of internal/notify. The agent does not use that package: with its letters and
// dictionaries it would make the agent a third larger.

const (
	maxAnswer = 16 << 10
	rule      = "hub-down"
	// signature is the header of webhooks of the hub, see notify.SignatureHeader.
	signature = "X-Kazami-Signature"
)

// services are the addresses that are the same for everybody, other ones in tests.
type services struct{ telegram, pagerDuty, incidentIO, pushover string }

var world = services{"https://api.telegram.org", "https://events.pagerduty.com", "https://api.incident.io", "https://api.pushover.net"}

// client follows no redirects: they would turn POST into GET.
var client = &http.Client{
	Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, TLSHandshakeTimeout: askLimit, IdleConnTimeout: time.Minute},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func channels(c Config) (out []channel) {
	if c.TelegramToken != "" {
		out = append(out, sender{agentproto.WatchChannel{ID: "own", Type: "telegram", Secret: c.TelegramToken, Chat: c.TelegramChat, Lang: c.Lang, Resolved: true}, world})
	}
	if c.Webhook != "" {
		out = append(out, sender{agentproto.WatchChannel{ID: "own", Type: "webhook", URL: c.Webhook, Lang: c.Lang, Resolved: true}, world})
	}
	for _, one := range c.Channels {
		if !ValidLang(one.Lang) {
			one.Lang = c.Lang
		}
		out = append(out, sender{one, world})
	}
	return out
}

type sender struct {
	agentproto.WatchChannel
	at services
}

type object = map[string]any

func (s sender) name() string { return s.Type + "/" + s.ID }

var (
	marks  = map[string]string{Down: "🔴", Up: "🟢", Test: "🔵"}
	colors = map[string]int{Down: 0xC94A3A, Up: 0x3F9A62, Test: 0x6B7280}
	// slackText escapes what Slack takes for its own markup.
	slackText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	// markdown escapes the markup of Discord and Mattermost.
	markdown = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "~", `\~`, "|", `\|`, ">", `\>`, "[", `\[`, "]", `\]`)
)

func (s sender) send(ctx context.Context, e Event) error {
	if e.Kind == Up && !s.Resolved {
		return nil // as its owner has chosen on the hub
	}
	title, text := words(s.Lang, e)
	marked := marks[e.Kind] + " " + title
	color := fmt.Sprintf("#%06X", colors[e.Kind])
	bearer := []string{"Authorization", "Bearer " + s.Secret}
	// level picks a value of a service: for the end of the hub and for the rest.
	level := func(down, rest int) int {
		if e.Kind == Down {
			return down
		}
		return rest
	}
	switch s.Type {
	case "telegram":
		return post(ctx, s.at.telegram+"/bot"+s.Secret+"/sendMessage", object{
			"chat_id": s.Chat, "text": marked + "\n\n" + text, "link_preview_options": object{"is_disabled": true},
		})
	case "slack":
		return post(ctx, s.Secret, object{"text": "*" + slackText.Replace(marked) + "*", "attachments": []object{{"color": color, "fallback": marked, "text": slackText.Replace(text)}}})
	case "discord":
		return post(ctx, s.Secret, object{
			"username": "Kazami", "allowed_mentions": object{"parse": []string{}},
			"embeds": []object{{"title": marked, "description": markdown.Replace(text), "color": colors[e.Kind]}},
		})
	case "mattermost":
		return post(ctx, s.Secret, object{"username": "Kazami", "attachments": []object{{"color": color, "fallback": marked, "title": marked, "text": markdown.Replace(text)}}})
	case "teams":
		return post(ctx, s.Secret, teams(marked, text))
	case "matrix":
		return s.matrix(ctx, marked, text, bearer)
	case "ntfy":
		if s.Secret == "" { // a topic may be open for everyone
			bearer = nil
		}
		return post(ctx, s.URL, object{"topic": s.Topic, "title": marked, "message": text, "priority": level(5, 3), "click": e.Hub}, bearer...)
	case "gotify":
		return post(ctx, s.URL+"/message", object{"title": marked, "message": text, "priority": level(8, 3)}, "X-Gotify-Key", s.Secret)
	case "pushover":
		return post(ctx, s.at.pushover+"/1/messages.json", object{"token": s.Secret, "user": s.User, "title": marked, "message": text, "priority": level(1, -1), "timestamp": e.At.Unix()})
	case "pagerduty":
		return incident(e, func(open bool) error {
			body := object{"routing_key": s.Secret, "event_action": "resolve", "dedup_key": key(e)}
			if open {
				body["event_action"], body["client"], body["client_url"] = "trigger", "Kazami", e.Hub
				body["payload"] = object{"summary": title + ": " + text, "source": e.Host, "severity": severity(e), "timestamp": e.Since.UTC().Format(time.RFC3339)}
			}
			return post(ctx, s.at.pagerDuty+"/v2/enqueue", body)
		})
	case "incidentio":
		return incident(e, func(open bool) error {
			status := "resolved"
			if open {
				status = "firing"
			}
			return post(ctx, s.at.incidentIO+"/v2/alert_events/http/"+url.PathEscape(s.Source), object{
				"title": title, "description": text, "deduplication_key": key(e), "status": status, "source_url": e.Hub, "metadata": object{"host": e.Host},
			}, bearer...)
		})
	case "webhook":
		return s.webhook(ctx, e, title, text)
	}
	return errors.New("unknown type of channel " + s.Type)
}

// key is the same for the beginning and the end, so that a receiver closes the same alert.
func key(e Event) string { return rule + "/" + e.Host }

func severity(e Event) string {
	if e.Kind == Test {
		return "info"
	}
	return "critical"
}

// incident opens or closes an incident. A test does both, so that nothing stays open.
func incident(e Event, send func(open bool) error) error {
	if e.Kind != Up {
		if err := send(true); err != nil || e.Kind != Test {
			return err
		}
	}
	return send(false)
}

func teams(title, text string) object {
	block := func(text string, look object) object {
		look["type"], look["text"] = "TextRun", text
		return object{"type": "RichTextBlock", "inlines": []object{look}}
	}
	return object{"type": "message", "attachments": []object{{
		"contentType": "application/vnd.microsoft.card.adaptive", "contentUrl": nil,
		"content": object{
			"$schema": "http://adaptivecards.io/schemas/adaptive-card.json", "type": "AdaptiveCard", "version": "1.2",
			"body": []object{block(title, object{"weight": "bolder", "size": "medium"}), block(text, object{})},
		},
	}}}
}

func (s sender) matrix(ctx context.Context, title, text string, headers []string) error {
	safe := func(s string) string { return strings.ReplaceAll(html.EscapeString(s), "\n", "<br>") }
	body := object{
		"msgtype": "m.text", "body": title + "\n\n" + text, "m.mentions": object{},
		"format": "org.matrix.custom.html", "formatted_body": "<p><strong>" + safe(title) + "</strong></p><p>" + safe(text) + "</p>",
	}
	// The minute makes the id of a transaction: a second try does not make a second message.
	id := sha256.Sum256(fmt.Appendf(nil, "%d %s", time.Now().Unix()/60, text))
	return request(ctx, http.MethodPut, s.URL+"/_matrix/client/v3/rooms/"+url.PathEscape(s.Room)+"/send/m.room.message/kazami-"+hex.EncodeToString(id[:16]), body, headers...)
}

// hook has the form of the webhooks of the hub, so one receiver understands both.
type hook struct {
	Version int       `json:"version"`
	Kind    string    `json:"kind"`
	Org     string    `json:"org"`
	Alert   hookAlert `json:"alert"`
}

type hookAlert struct {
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
}

func (s sender) webhook(ctx context.Context, e Event, title, text string) error {
	body := hook{Version: 1, Kind: e.Kind, Alert: hookAlert{
		Key: key(e), Rule: rule, Name: title, Severity: severity(e), State: "firing", Summary: text,
		Labels: map[string]string{"host": e.Host}, StartsAt: e.Since.UTC(), URL: e.Hub,
	}}
	if e.Kind == Up {
		at := e.At.UTC()
		body.Alert.State, body.Alert.EndsAt = "resolved", &at
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	var headers []string
	if s.Secret != "" {
		t := strconv.FormatInt(time.Now().Unix(), 10)
		h := hmac.New(sha256.New, []byte(s.Secret))
		h.Write([]byte(t + "."))
		h.Write(raw)
		headers = []string{signature, "t=" + t + ",v1=" + hex.EncodeToString(h.Sum(nil))}
	}
	return post(ctx, s.URL, json.RawMessage(raw), headers...)
}

func post(ctx context.Context, to string, body any, headers ...string) error {
	return request(ctx, http.MethodPost, to, body, headers...)
}

// request sends JSON. Errors never have the address: it may hold a secret.
func request(ctx context.Context, method, to string, body any, headers ...string) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, to, bytes.NewReader(raw))
	if err != nil {
		return errors.New("the address is wrong")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Kazami")
	for pair := range slices.Chunk(headers, 2) {
		req.Header.Set(pair[0], pair[1])
	}
	res, err := client.Do(req)
	if err != nil {
		var with *url.Error
		if errors.As(err, &with) {
			err = with.Err
		}
		return err
	}
	defer func() { _ = res.Body.Close() }()
	answer, _ := io.ReadAll(io.LimitReader(res.Body, maxAnswer)) // the status is enough
	if res.StatusCode/100 == 2 {
		return nil
	}
	var why struct {
		Description string `json:"description"` // of Telegram
	}
	_ = json.Unmarshal(answer, &why) // others explain it in their own way
	return errors.New(strings.TrimSuffix(fmt.Sprintf("%d %s: %s", res.StatusCode, http.StatusText(res.StatusCode), why.Description), ": "))
}
