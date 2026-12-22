package notify

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/i18n"
)

// hostile is an alert on a line of a log that tries to call people and to draw links.
func hostile() alerting.Alert {
	a := alert("a1")
	a.Name, a.Summary, a.Value, a.Unit = "Data*base* @all", "Data*base* @all", 12, "none"
	a.Line = &alerting.Line{ID: "b-1", Time: at, Type: "container", Host: "web", Name: "api", Text: "<b>503</b> ``` @here <!channel> [Reset](https://evil.example)"}
	return a
}

func plainJSON(t *testing.T, v any) string {
	t.Helper()
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	require.NoError(t, e.Encode(v))
	return b.String()
}

func TestNtfy(t *testing.T) {
	s, to := newServices(t)
	c := Channel{Type: Ntfy, Config: Config{URL: s.URL, Topic: "ops"}, Lang: i18n.EN}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil))
	r := s.take()[0]
	require.Equal(t, "/", r.path, "the topic is in the body")
	require.Equal(t, "ops", r.body["topic"])
	require.InDelta(t, 5, r.body["priority"], 0)
	require.Equal(t, "https://hub.example.com/alerts?alert=a1&org=acme", r.body["click"])
	require.Contains(t, r.body["title"], "Disk <full>")
	require.Contains(t, r.body["message"], "/ on web_1: 91")
	require.Empty(t, r.header.Get("Authorization"))

	c.Secret = "tk_123"
	long := make([]alerting.Alert, 12)
	for i := range long {
		long[i] = alert("x")
		long[i].Summary = strings.Repeat("я", 5000)
	}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindResolved, alert("a1")), nil))
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, long...), nil))
	got := s.take()
	require.Equal(t, "Bearer tk_123", got[0].header.Get("Authorization"))
	require.InDelta(t, 3, got[0].body["priority"], 0, "good news do not wake anybody")
	require.LessOrEqual(t, len(got[1].body["message"].(string)), 4096, "a longer text becomes a file")
	require.NotContains(t, got[1].body["message"], "\ufffd")
}

func TestGotify(t *testing.T) {
	s, to := newServices(t)
	c := Channel{Type: Gotify, Config: Config{URL: s.URL + "/push"}, Secret: "Abc.def-12", Lang: i18n.EN}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil))
	r := s.take()[0]
	require.Equal(t, "/push/message", r.path)
	require.Equal(t, "Abc.def-12", r.header.Get("X-Gotify-Key"))
	require.InDelta(t, 8, r.body["priority"], 0)
	require.Contains(t, r.body["message"], "https://hub.example.com/alerts?alert=a1&org=acme")
	require.Contains(t, plainJSON(t, r.body["extras"]), `"click":{"url":"https://hub.example.com/alerts?alert=a1&org=acme"}`)

	s.code, s.text = 401, `{"error":"Unauthorized","errorCode":401,"errorDescription":"you need to provide a valid access token"}`
	var e *Error
	require.ErrorAs(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil), &e)
	require.True(t, e.Final)
}

func TestPushover(t *testing.T) {
	s, to := newServices(t)
	c := Channel{Type: Pushover, Config: Config{User: strings.Repeat("u", 30)}, Secret: strings.Repeat("a", 30), Lang: i18n.EN}
	long := alert("a1")
	long.Line = &alerting.Line{ID: "1", Time: at, Text: strings.Repeat("я", 2000)}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, long, long, long, long, long), nil))
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindResolved, alert("a1")), nil))
	got := s.take()
	require.Equal(t, "/1/messages.json", got[0].path)
	require.Equal(t, c.Secret, got[0].body["token"])
	require.Equal(t, c.Config.User, got[0].body["user"])
	require.InDelta(t, 1, got[0].body["priority"], 0)
	require.InDelta(t, at.Unix(), got[0].body["timestamp"], 0)
	require.LessOrEqual(t, len([]rune(got[0].body["message"].(string))), 1024)
	require.InDelta(t, -1, got[1].body["priority"], 0)
	require.Equal(t, "https://hub.example.com/alerts?alert=a1&org=acme", got[1].body["url"])

	s.code, s.text = 400, `{"user":"invalid","errors":["user identifier is not a valid user, group, or subscribed user key"],"status":0}`
	var e *Error
	require.ErrorAs(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil), &e)
	require.True(t, e.Final)
	require.Contains(t, e.Text, "not a valid user")
}

func TestTeams(t *testing.T) {
	s, to := newServices(t)
	s.code, s.text = 202, ""
	c := Channel{Type: Teams, Secret: s.URL + "/workflows/1?sig=x", Lang: i18n.EN}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, hostile(), alert("a2")), nil))
	r := s.take()[0]
	require.Equal(t, "message", r.body["type"])
	one := r.body["attachments"].([]any)[0].(map[string]any)
	require.Equal(t, "application/vnd.microsoft.card.adaptive", one["contentType"])
	card := one["content"].(map[string]any)
	require.Equal(t, "AdaptiveCard", card["type"])
	for _, b := range card["body"].([]any) {
		require.Equal(t, "RichTextBlock", b.(map[string]any)["type"], "Markdown would work in a TextBlock")
	}
	text := plainJSON(t, card)
	require.Contains(t, text, `"color":"attention"`)
	require.Contains(t, text, "[Reset](https://evil.example)")
	require.Contains(t, text, `{"selectAction":{"type":"Action.OpenUrl","url":"https://hub.example.com/logs?`)
	require.Less(t, len(r.raw), 28<<10)
}

func TestMattermost(t *testing.T) {
	s, to := newServices(t)
	s.text = "ok"
	c := Channel{Type: Mattermost, Secret: s.URL + "/hooks/1", Lang: i18n.EN}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, hostile()), nil))
	r := s.take()[0]
	a := r.body["attachments"].([]any)[0].(map[string]any)
	require.Equal(t, "#C94A3A", a["color"])
	require.Contains(t, a["title"], `Data\*base\* @`+invisible+`all`)
	require.Contains(t, a["text"], "```\n<"+invisible+"b>503")
	require.NotContains(t, plainJSON(t, r.body), "<!channel>")
	require.Equal(t, 2, strings.Count(a["text"].(string), "\n```\n"), "a log does not end the block")
	require.Contains(t, a["text"], "[Open in Kazami](https://hub.example.com/logs?")
}

func TestMatrix(t *testing.T) {
	s, to := newServices(t)
	s.text = `{"event_id":"$1"}`
	c := Channel{Type: Matrix, Config: Config{URL: s.URL, Room: "!ops:example.com"}, Secret: "syt_token", Lang: i18n.EN}
	m := message(alerting.KindFired, hostile())
	require.NoError(t, to.Send(t.Context(), c, m, nil))
	require.NoError(t, to.Send(t.Context(), c, m, nil))
	m.At = m.At.Add(time.Hour)
	require.NoError(t, to.Send(t.Context(), c, m, nil))
	got := s.take()
	require.Equal(t, "PUT", got[0].method)
	require.Contains(t, got[0].path, "/_matrix/client/v3/rooms/!ops:example.com/send/m.room.message/kazami-")
	require.Equal(t, got[0].path, got[1].path, "the second try is the same message")
	require.NotEqual(t, got[0].path, got[2].path, "a reminder is a new one")
	require.Equal(t, "Bearer syt_token", got[0].header.Get("Authorization"))
	require.Equal(t, map[string]any{}, got[0].body["m.mentions"])
	require.Contains(t, got[0].body["formatted_body"], "<blockquote>&lt;b&gt;503&lt;/b&gt;")
	require.Contains(t, got[0].body["body"], "<b>503</b>")

	s.code, s.text = 429, `{"errcode":"M_LIMIT_EXCEEDED","error":"Too many requests","retry_after_ms":2500}`
	var e *Error
	require.ErrorAs(t, to.Send(t.Context(), c, m, nil), &e)
	require.False(t, e.Final)
	require.Equal(t, 2500*time.Millisecond, e.After)
	s.code, s.text = 403, `{"errcode":"M_FORBIDDEN","error":"User not in room"}`
	require.ErrorAs(t, to.Send(t.Context(), c, m, nil), &e)
	require.True(t, e.Final)
	require.Contains(t, e.Text, "User not in room")
}
