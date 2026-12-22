package notify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/alerting"
)

// The limits of the services. ntfy turns a longer message into a file.
const (
	maxNtfy          = 4000 // bytes
	maxPushover      = 1024 // characters
	maxPushoverTitle = 250
	maxPushoverURL   = 512
)

// plain writes a card without any markup, for services that show a text on a phone.
func plain(c card, links bool) string {
	var b strings.Builder
	line := func(s string) {
		if s != "" {
			b.WriteString(s + "\n")
		}
	}
	for n, i := range c.Items {
		if n > 0 {
			b.WriteString("\n")
		}
		line(i.Title)
		line(i.Text)
		line(i.Line)
		line(i.Labels)
		if links {
			line(i.URL)
		}
	}
	line(c.More)
	return strings.TrimSpace(b.String())
}

// cut shortens a text to a number of bytes.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	n -= len("…")
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// urgency picks a value of a service: for critical alerts, for warnings and for the rest.
func urgency(c card, critical, warning, rest int) int {
	switch {
	case c.Resolved:
	case c.Color == colors[alerting.Critical]:
		return critical
	case c.Color == colors[alerting.Warning]:
		return warning
	}
	return rest
}

func (s Sender) ntfy(ctx context.Context, c Channel, m Message) error {
	card := m.card(c.Lang)
	headers := map[string]string{}
	if c.Secret != "" {
		headers["Authorization"] = "Bearer " + c.Secret
	}
	// JSON goes to the root of the server, the topic is in the body.
	_, err := s.post(ctx, c.Lang, c.Config.URL, object{
		"topic": c.Config.Topic, "title": mark(card) + " " + card.Title, "message": cut(plain(card, true), maxNtfy), "priority": urgency(card, 5, 4, 3),
		"click": card.URL, "actions": []object{{"action": "view", "label": card.OpenText, "url": card.URL}},
	}, headers)
	return err
}

func (s Sender) gotify(ctx context.Context, c Channel, m Message) error {
	card := m.card(c.Lang)
	_, err := s.post(ctx, c.Lang, c.Config.URL+"/message", object{
		"title": mark(card) + " " + card.Title, "message": plain(card, true) + "\n\n" + card.URL, "priority": urgency(card, 8, 5, 3),
		"extras": object{"client::notification": object{"click": object{"url": card.URL}}},
	}, map[string]string{"X-Gotify-Key": c.Secret})
	return err
}

func (s Sender) pushover(ctx context.Context, c Channel, m Message) error {
	card := m.card(c.Lang)
	body := object{
		"token": c.Secret, "user": c.Config.User, "title": short(mark(card)+" "+card.Title, maxPushoverTitle), "message": short(plain(card, false), maxPushover),
		// 1 sounds in quiet hours too. 2 would ask to confirm every message.
		"priority": urgency(card, 1, 0, -1), "timestamp": m.At.Unix(),
	}
	if len(card.URL) <= maxPushoverURL {
		body["url"], body["url_title"] = card.URL, card.OpenText
	}
	_, err := s.post(ctx, c.Lang, s.Pushover+"/1/messages.json", body, nil)
	return err
}

// teamsBody makes an Adaptive Card. All texts are runs of a RichTextBlock: unlike in a TextBlock,
// Markdown does not work there, so a log cannot draw a link.
func teamsBody(c card) any {
	run := func(text string, more object) object {
		more["type"], more["text"] = "TextRun", text
		return more
	}
	block := func(runs ...object) object { return object{"type": "RichTextBlock", "inlines": runs} }
	color := "good"
	if !c.Resolved {
		color = [...]string{"accent", "warning", "attention"}[urgency(c, 2, 1, 0)]
	}
	body := []object{block(run(mark(c)+" "+c.Title, object{"weight": "bolder", "size": "medium", "color": color}))}
	for _, i := range c.Items {
		if i.Title != "" {
			look := object{"weight": "bolder"}
			if i.URL != "" {
				look["selectAction"] = object{"type": "Action.OpenUrl", "url": i.URL}
			}
			body = append(body, block(run(i.Title, look)))
		}
		if i.Text != "" {
			body = append(body, block(run(i.Text, object{})))
		}
		if i.Line != "" {
			body = append(body, block(run(i.Line, object{"fontType": "monospace"})))
		}
		if i.Labels != "" {
			body = append(body, block(run(i.Labels, object{"isSubtle": true, "size": "small"})))
		}
	}
	if c.More != "" {
		body = append(body, block(run(c.More, object{"isSubtle": true})))
	}
	return object{"type": "message", "attachments": []object{{
		"contentType": "application/vnd.microsoft.card.adaptive", "contentUrl": nil,
		"content": object{
			"$schema": "http://adaptivecards.io/schemas/adaptive-card.json", "type": "AdaptiveCard", "version": "1.2", "body": body,
			"actions": []object{{"type": "Action.OpenUrl", "title": c.OpenText, "url": c.URL}},
		},
	}}}
}

const invisible = "\u200b"

// mattermostText escapes the markup of Mattermost and breaks mentions: @here, and <!here> that it
// takes from Slack.
var (
	mattermostText = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "~", `\~`, "|", `\|`, ">", `\>`, "[", `\[`, "]", `\]`, "#", `\#`, "@", "@"+invisible, "<", "<"+invisible)
	mattermostCode = strings.NewReplacer("```", "'''", "<", "<"+invisible)
)

func mattermostBody(c card) any {
	var b strings.Builder
	for _, i := range c.Items {
		if i.Title != "" {
			title := mattermostText.Replace(i.Title)
			if i.URL != "" {
				title = "[" + title + "](" + i.URL + ")"
			}
			b.WriteString("**" + title + "**\n")
		}
		if i.Text != "" {
			b.WriteString(mattermostText.Replace(i.Text) + "\n")
		}
		if i.Line != "" {
			b.WriteString("```\n" + mattermostCode.Replace(i.Line) + "\n```\n")
		}
		if i.Labels != "" {
			b.WriteString(mattermostText.Replace(i.Labels) + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(mattermostText.Replace(c.More) + "\n[" + c.OpenText + "](" + c.URL + ")")
	title := mark(c) + " " + mattermostText.Replace(c.Title)
	return object{"username": "Kazami", "attachments": []object{{
		"color": fmt.Sprintf("#%06X", c.Color), "fallback": title, "title": title, "title_link": c.URL, "text": b.String(),
	}}}
}

// matrixHTML writes a card with the tags that clients of Matrix show.
func matrixHTML(c card) string {
	safe := func(s string) string { return strings.ReplaceAll(html.EscapeString(s), "\n", "<br>") }
	link := func(url, text string) string {
		return `<a href="` + html.EscapeString(url) + `">` + safe(text) + "</a>"
	}
	var b strings.Builder
	b.WriteString("<p>" + mark(c) + " <strong>" + safe(c.Title) + "</strong></p>")
	for _, i := range c.Items {
		var parts []string
		if i.Title != "" {
			title := safe(i.Title)
			if i.URL != "" {
				title = link(i.URL, i.Title)
			}
			parts = append(parts, "<strong>"+title+"</strong>")
		}
		if i.Text != "" {
			parts = append(parts, safe(i.Text))
		}
		if i.Labels != "" {
			parts = append(parts, "<code>"+safe(i.Labels)+"</code>")
		}
		if len(parts) > 0 {
			b.WriteString("<p>" + strings.Join(parts, "<br>") + "</p>")
		}
		if i.Line != "" {
			b.WriteString("<blockquote>" + safe(i.Line) + "</blockquote>")
		}
	}
	if c.More != "" {
		b.WriteString("<p>" + safe(c.More) + "</p>")
	}
	return b.String() + "<p>" + link(c.URL, c.OpenText) + "</p>"
}

func (s Sender) matrix(ctx context.Context, c Channel, m Message) error {
	card := m.card(c.Lang)
	raw, err := json.Marshal(object{
		"msgtype": "m.text", "body": mark(card) + " " + card.Title + "\n\n" + plain(card, true) + "\n\n" + card.URL,
		"format": "org.matrix.custom.html", "formatted_body": matrixHTML(card),
		"m.mentions": object{}, // nobody is called by a text of a log
	})
	if err != nil {
		return err
	}
	// With the same id of a transaction a second try does not make a second message.
	id := sha256.Sum256(fmt.Appendf(nil, "%d %s", m.At.UnixMilli(), raw))
	to := c.Config.URL + "/_matrix/client/v3/rooms/" + url.PathEscape(c.Config.Room) + "/send/m.room.message/kazami-" + hex.EncodeToString(id[:16])
	answer, err := s.request(ctx, c.Lang, http.MethodPut, to, raw, map[string]string{"Authorization": "Bearer " + c.Secret})
	var e *Error
	var limit struct {
		RetryAfterMs int64 `json:"retry_after_ms"` // servers of earlier versions do not send the header
	}
	if errors.As(err, &e) && e.After == 0 && json.Unmarshal(answer, &limit) == nil && limit.RetryAfterMs > 0 {
		e.After = min(time.Duration(limit.RetryAfterMs)*time.Millisecond, time.Hour)
	}
	return err
}
