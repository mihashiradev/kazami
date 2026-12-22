package notify

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/mail/mailtest"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

type request struct {
	method string
	path   string
	header http.Header
	raw    []byte
	body   map[string]any
}

// services pretends to be all services at once.
type services struct {
	*httptest.Server
	mu   sync.Mutex
	got  []request
	code int
	text string
	head map[string]string
}

func newServices(t *testing.T) (*services, Sender) {
	t.Helper()
	s := &services{code: 200, text: `{"ok":true,"result":{"id":7,"username":"kazami_bot"}}`, head: map[string]string{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		one := request{method: r.Method, path: r.URL.Path, header: r.Header, raw: raw}
		_ = json.Unmarshal(raw, &one.body)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.got = append(s.got, one)
		for k, v := range s.head {
			w.Header().Set(k, v)
		}
		w.WriteHeader(s.code)
		_, _ = io.WriteString(w, s.text)
	}))
	t.Cleanup(s.Close)
	return s, Sender{Net: safenet.Net{AllowLoopback: true, Timeout: 5 * time.Second}, Telegram: s.URL, PagerDuty: s.URL, IncidentIO: s.URL, Pushover: s.URL}
}

func (s *services) take() []request {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.got
	s.got = nil
	return out
}

var at = time.Date(2026, 5, 4, 12, 30, 0, 0, time.UTC)

func alert(id string) alerting.Alert {
	return alerting.Alert{
		ID: id, Rule: "r1", Name: "Disk <full>", Severity: alerting.Critical, Project: "shop", Summary: "{{mount}} on {{host}}: {{value}}", Value: 91.5, Unit: "percent", FiredAt: at.Add(-90 * time.Minute),
		Labels: map[string]string{"alertname": "Disk <full>", "host": "web_1", "mount": "/", "severity": "critical", "project": "shop"},
	}
}

func message(kind string, alerts ...alerting.Alert) Message {
	return Message{Kind: kind, Org: "acme", Alerts: alerts, At: at, Hub: "https://hub.example.com"}
}

func TestTelegram(t *testing.T) {
	s, to := newServices(t)
	c := Channel{Type: Telegram, Config: Config{Chat: "-1001"}, Secret: "123:abc", Lang: i18n.RU}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil))
	r := s.take()[0]
	require.Equal(t, "/bot123:abc/sendMessage", r.path)
	require.Equal(t, "-1001", r.body["chat_id"])
	text := r.body["text"].(string)
	require.Contains(t, text, "Disk &lt;full&gt;")
	require.Contains(t, text, "/ on web_1: 91")
	require.Contains(t, text, "https://hub.example.com/alerts?alert=a1&amp;org=acme")

	many := make([]alerting.Alert, 14)
	for i := range many {
		many[i] = alert(strconv.Itoa(i))
		many[i].Labels["long"] = strings.Repeat("я", 5000)
		many[i].Summary = strings.Repeat("я", 5000)
	}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, many...), nil))
	text = s.take()[0].body["text"].(string)
	require.Contains(t, text, "14")
	require.LessOrEqual(t, len([]rune(text)), 4096+2000, "tags do not count, but the text has to be cut")

	bot, err := to.TelegramBot(t.Context(), i18n.EN, "123:abc")
	require.NoError(t, err)
	require.Equal(t, "kazami_bot", bot.Username)
}

func TestTelegramErrors(t *testing.T) {
	s, to := newServices(t)
	c := Channel{Type: Telegram, Config: Config{Chat: "1"}, Secret: "123:abc", Lang: i18n.EN}
	send := func() *Error {
		var e *Error
		require.ErrorAs(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil), &e)
		return e
	}
	s.code, s.text = 429, `{"ok":false,"description":"Too Many Requests: retry after 7","parameters":{"retry_after":7}}`
	e := send()
	require.Equal(t, 7*time.Second, e.After)
	require.False(t, e.Final)
	s.code, s.text = 400, `{"ok":false,"description":"Bad Request: chat not found"}`
	e = send()
	require.True(t, e.Final)
	require.Contains(t, e.Text, "chat not found")
	s.code, s.text = 502, `<html>gateway</html>`
	e = send()
	require.False(t, e.Final)
	require.NotContains(t, e.Text, "html")
	s.Close()
	e = send()
	require.False(t, e.Final)
	require.NotContains(t, e.Text, "123:abc", "the address has the token")
}

func TestSlackAndDiscord(t *testing.T) {
	s, to := newServices(t)
	c := Channel{Type: Slack, Secret: s.URL + "/hook", Lang: i18n.EN}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1"), alert("a2")), nil))
	r := s.take()[0]
	require.Equal(t, "/hook", r.path)
	require.Contains(t, r.body["text"], "2")
	require.Contains(t, string(r.raw), `Disk \u0026lt;full\u0026gt;`)

	c.Type = Discord
	s.code, s.text = 204, ""
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindResolved, alert("a1")), nil))
	r = s.take()[0]
	embed := r.body["embeds"].([]any)[0].(map[string]any)
	require.InDelta(t, green, embed["color"], 0)
	require.Contains(t, embed["description"], `web\_1`)
	require.Equal(t, map[string]any{"parse": []any{}}, r.body["allowed_mentions"])

	require.Equal(t, `\[Reset your password\](https://evil.example)`, discordText.Replace("[Reset your password](https://evil.example)"))

	s.code, s.text, s.head["Retry-After"] = 429, `{"message":"You are being rate limited.","retry_after":2.5}`, "2.5"
	var e *Error
	require.ErrorAs(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil), &e)
	require.Equal(t, 2500*time.Millisecond, e.After)
}

func TestWebhook(t *testing.T) {
	s, to := newServices(t)
	c := Channel{Type: Webhook, Config: Config{URL: s.URL + "/in"}, Secret: "shared", Lang: i18n.EN}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindResolved, alert("a1"), alert("a2")), nil))
	got := s.take()
	require.Len(t, got, 2, "one request for one alert")
	r := got[0]
	sign := r.header.Get(SignatureHeader)
	sec, err := strconv.ParseInt(strings.TrimPrefix(strings.Split(sign, ",")[0], "t="), 10, 64)
	require.NoError(t, err)
	require.Equal(t, Sign("shared", time.Unix(sec, 0), r.raw), sign)
	var body HookBody
	require.NoError(t, json.Unmarshal(r.raw, &body))
	require.Equal(t, "resolved", body.Alert.State)
	require.Equal(t, at, *body.Alert.EndsAt)
	require.Equal(t, "a1", body.Alert.Key)
	require.Equal(t, "/ on web_1: "+body.Alert.ValueText, body.Alert.Summary)

	c.Secret = ""
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil))
	require.Empty(t, s.take()[0].header.Get(SignatureHeader))

	blocked := to
	blocked.Net.AllowLoopback = false
	var e *Error
	require.ErrorAs(t, blocked.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil), &e)
	require.True(t, e.Final, "an address that is not allowed stays so")
	require.Empty(t, s.take())
}

func TestIncidentServices(t *testing.T) {
	s, to := newServices(t)
	c := Channel{Type: PagerDuty, Secret: "routingkey", Lang: i18n.EN}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil))
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindResolved, alert("a1")), nil))
	require.NoError(t, to.Send(t.Context(), c, message(KindTest, Sample(i18n.EN, at)), nil))
	var actions []string
	for _, r := range s.take() {
		require.Equal(t, "/v2/enqueue", r.path)
		actions = append(actions, fmt.Sprint(r.body["event_action"], " ", r.body["dedup_key"]))
	}
	require.Equal(t, []string{"trigger a1", "resolve a1", "trigger test", "resolve test"}, actions, "a test closes what it opens")

	c = Channel{Type: IncidentIO, Config: Config{Source: "src1"}, Secret: "token", Lang: i18n.EN}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindRepeated, alert("a1")), nil))
	r := s.take()[0]
	require.Equal(t, "/v2/alert_events/http/src1", r.path)
	require.Equal(t, "Bearer token", r.header.Get("Authorization"))
	require.Equal(t, "firing", r.body["status"])
}

func TestEmail(t *testing.T) {
	_, to := newServices(t)
	box := mailtest.New(t)
	post := &mail.Server{Host: "127.0.0.1", Port: box.Port, Security: "none", From: "kazami@example.com"}
	c := Channel{Type: Email, Config: Config{To: "a@example.com, b@example.com"}, Lang: i18n.UK}
	require.NoError(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), post))
	letter := box.Next()
	require.Contains(t, letter.Plain, "/ on web_1")
	require.Contains(t, letter.Plain, "alert=a1")
	var e *Error
	require.ErrorAs(t, to.Send(t.Context(), c, message(alerting.KindFired, alert("a1")), nil), &e)
	require.True(t, e.Final)
}

func TestBuiltInTexts(t *testing.T) {
	a := alerting.Alert{ID: "x", Rule: BuiltIn + "disk", Name: "HubDiskFull", Value: 91, Unit: "percent", Labels: map[string]string{}}
	require.NotEqual(t, Name(a, i18n.RU), Name(a, i18n.EN))
	require.NotContains(t, Name(a, i18n.EN), "HubDiskFull")
	require.Contains(t, Summary(a, i18n.EN), "91")
}

func TestValidate(t *testing.T) {
	token := "123456:" + strings.Repeat("a", 35)
	good := []Channel{
		{Type: Telegram, Config: Config{Chat: "@alerts"}, Secret: token},
		{Type: Slack, Secret: "https://hooks.example.com/x"},
		{Type: Discord, Secret: "https://discord.example.com/x"},
		{Type: Email, Config: Config{To: "a@example.com; b@example.com"}},
		{Type: Webhook, Config: Config{URL: "http://10.0.0.5/x"}},
		{Type: PagerDuty, Secret: "abcdef0123456789"},
		{Type: IncidentIO, Config: Config{Source: "01ABC"}, Secret: "tokentoken"},
		{Type: Teams, Secret: "https://prod.westeurope.logic.azure.com/workflows/1/triggers/manual/paths/invoke?sig=x"},
		{Type: Mattermost, Secret: "https://chat.example.com/hooks/x"},
		{Type: Matrix, Config: Config{URL: "https://matrix.example.com/", Room: "!Abc:example.com"}, Secret: "syt_token"},
		{Type: Matrix, Config: Config{URL: "https://matrix.example.com", Room: "!sLDhGYNmMr2Rl0VJ-bB4jIYgVwqN"}, Secret: "syt_token"},
		{Type: Ntfy, Config: Config{URL: "https://ntfy.sh", Topic: "ops_1"}},
		{Type: Gotify, Config: Config{URL: "http://10.0.0.5:8080/push/"}, Secret: "Abc.def-12"},
		{Type: Pushover, Config: Config{User: strings.Repeat("u", 30)}, Secret: strings.Repeat("a", 30)},
	}
	for _, c := range good {
		f := apperr.Fields{}
		c.Config.Channel = "ops"
		c.Validate(f)
		require.NoError(t, f.Err(), c.Type)
		if !slices.Contains([]string{Slack, Discord, Teams, Mattermost}, c.Type) {
			require.Empty(t, c.Config.Channel, "fields of other types are dropped")
		}
		require.False(t, strings.HasSuffix(c.Config.URL, "/"), c.Type)
	}
	for field, c := range map[string]Channel{
		"chat":   {Type: Telegram, Config: Config{Chat: "alerts"}, Secret: token},
		"secret": {Type: Telegram, Config: Config{Chat: "1"}, Secret: "nope"},
		"to":     {Type: Email, Config: Config{To: "a@example.com, nope"}},
		"url":    {Type: Webhook, Config: Config{URL: "ftp://x"}},
		"source": {Type: IncidentIO, Secret: "tokentoken"},
		"room":   {Type: Matrix, Config: Config{URL: "https://matrix.example.com", Room: "#ops:example.com"}, Secret: "syt_token"},
		"topic":  {Type: Ntfy, Config: Config{URL: "https://ntfy.sh", Topic: "a/b"}},
		"user":   {Type: Pushover, Config: Config{User: "me"}, Secret: strings.Repeat("a", 30)},
		"type":   {Type: "pigeon"},
	} {
		f := apperr.Fields{}
		c.Validate(f)
		require.Contains(t, f, field)
		require.Len(t, f, 1, field)
	}
	require.True(t, webAddress((&url.URL{Scheme: "https", Host: "x.example.com"}).String()))
}

func TestLinesOfLogs(t *testing.T) {
	s, sender := newServices(t)
	a := alert("a")
	a.Name, a.Summary, a.Value, a.Unit = "Database", "Database", 12, "none"
	a.Line = &alerting.Line{ID: "b-1", Time: at, Type: "container", Host: "web", Name: "api", Project: "shop", Text: "GET <b> 503 ``` @here"}
	msg := Message{Kind: alerting.KindFired, Org: "acme", At: at, Hub: "https://hub", Alerts: []alerting.Alert{a}}
	link := "https://hub/logs?at=2026-05-04T12%3A30%3A00Z&from=1777897200000&host=web&line=b-1&name=api&org=acme&project=shop&to=1777898100000&type=container"
	send := func(kind string) string {
		require.NoError(t, sender.Send(t.Context(), Channel{Type: kind, Lang: i18n.EN, Secret: s.URL, Config: Config{Chat: "1"}}, msg, nil))
		got := s.take()
		require.Len(t, got, 1)
		var b strings.Builder
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		require.NoError(t, e.Encode(got[0].body))
		return b.String()
	}
	one := send(Telegram)
	require.Contains(t, one, `Lines found: 12\n<blockquote>GET &lt;b&gt; 503`)
	require.Contains(t, one, strings.ReplaceAll(link, "&", "&amp;"))
	require.Contains(t, send(Slack), link)
	require.Contains(t, send(Discord), "```\\nGET <b> 503 ''' @here\\n```")

	msg.Alerts = append(msg.Alerts, a)
	for _, kind := range []string{Telegram, Slack, Discord} {
		require.Equal(t, 2, strings.Count(strings.ReplaceAll(send(kind), "&amp;", "&"), link), "every alert has its own link: %s", kind)
	}
}
