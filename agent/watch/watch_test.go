package watch

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// fake is a channel that a test controls.
type fake struct {
	label string

	mu     sync.Mutex
	broken error
	got    []Event
}

func (f *fake) set(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.broken = err
}

func (f *fake) name() string { return f.label }

func (f *fake) send(_ context.Context, e Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.broken == nil {
		f.got = append(f.got, e)
	}
	return f.broken
}

func (f *fake) events() []Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.got)
}

func (f *fake) kinds() (out []string) {
	for _, e := range f.events() {
		out = append(out, e.Kind)
	}
	return out
}

type scene struct {
	t    *testing.T
	file string
	hub  fake // only its error matters
	stop context.CancelFunc
}

func (s *scene) start(list ...*fake) {
	w := New(Options{
		Config: Config{After: 3 * time.Minute, Lang: "en"}, Host: "web-1", Hub: "https://hub.test", File: s.file,
		Alive: func(ctx context.Context) error { return s.hub.send(ctx, Event{}) }, Log: slog.New(slog.DiscardHandler),
	})
	for _, f := range list {
		w.channels = append(w.channels, f)
	}
	ctx, stop := context.WithCancel(s.t.Context())
	s.stop = stop
	go func() { _ = w.Run(ctx) }()
	synctest.Wait()
}

func (s *scene) wait(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func scenes(t *testing.T, fn func(t *testing.T, s *scene)) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "hub-watch.json")
	synctest.Test(t, func(t *testing.T) {
		s := &scene{t: t, file: file}
		fn(t, s)
		s.stop()
		synctest.Wait()
	})
}

var errDown = errors.New("connection refused")

func TestTellsOnceAndThenThatItIsBack(t *testing.T) {
	scenes(t, func(t *testing.T, s *scene) {
		f := &fake{label: "a"}
		s.start(f)
		s.wait(time.Hour)
		require.Empty(t, f.events(), "the hub works")

		s.hub.set(errDown)
		s.wait(2*time.Minute + 50*time.Second)
		require.Empty(t, f.events(), "an update of the hub takes less")
		s.wait(time.Hour)
		require.Equal(t, []string{Down}, f.kinds())
		require.Equal(t, "connection refused", f.events()[0].Reason)
		require.GreaterOrEqual(t, f.events()[0].At.Sub(f.events()[0].Since), 3*time.Minute)

		s.hub.set(nil)
		s.wait(time.Hour)
		require.Equal(t, []string{Down, Up}, f.kinds())
		require.InDelta(t, 63, f.events()[1].At.Sub(f.events()[1].Since).Minutes(), 1)
		require.NoFileExists(t, s.file)
	})
}

func TestShortSilenceIsNoNews(t *testing.T) {
	scenes(t, func(t *testing.T, s *scene) {
		f := &fake{label: "a"}
		s.start(f)
		for range 5 {
			s.hub.set(errDown)
			s.wait(2 * time.Minute)
			s.hub.set(nil)
			s.wait(time.Minute)
		}
		require.Empty(t, f.events())
	})
}

// The network of the machine itself is away: neither the hub nor the channel can be reached.
func TestOwnNetworkIsNotTheHub(t *testing.T) {
	scenes(t, func(t *testing.T, s *scene) {
		f := &fake{label: "a", broken: errors.New("no route")}
		s.start(f)
		s.hub.set(errDown)
		s.wait(time.Hour)
		s.hub.set(nil)
		f.set(nil)
		s.wait(time.Hour)
		require.Empty(t, f.events(), "nobody was told, so there is nothing to take back")
	})
}

func TestChannelsAreRepeatedApart(t *testing.T) {
	scenes(t, func(t *testing.T, s *scene) {
		good, bad := &fake{label: "good"}, &fake{label: "bad", broken: errors.New("500")}
		s.start(good, bad)
		s.hub.set(errDown)
		s.wait(10 * time.Minute)
		require.Equal(t, []string{Down}, good.kinds())
		bad.set(nil)
		s.wait(time.Minute)
		require.Equal(t, []string{Down}, good.kinds())
		require.Equal(t, []string{Down}, bad.kinds())

		s.hub.set(nil)
		bad.set(errors.New("500"))
		s.wait(5 * time.Minute)
		require.Equal(t, []string{Down, Up}, good.kinds())
		at := time.Now()
		bad.set(nil)
		s.wait(time.Minute)
		require.Equal(t, []string{Down, Up}, bad.kinds())
		require.WithinDuration(t, at.Add(-5*time.Minute), bad.events()[1].At, time.Minute, "the time of the return, not of the message")
	})
}

func TestRestartOfTheAgent(t *testing.T) {
	scenes(t, func(t *testing.T, s *scene) {
		f := &fake{label: "a"}
		s.hub.set(errDown) // the hub is down from the very start
		s.start(f)
		s.wait(5 * time.Minute)
		require.Equal(t, []string{Down}, f.kinds())
		s.stop()
		synctest.Wait()

		s.start(f)
		s.wait(time.Hour)
		require.Equal(t, []string{Down}, f.kinds(), "people know already")
		s.stop()
		synctest.Wait()

		s.hub.set(nil)
		s.start(f)
		require.Equal(t, []string{Down, Up}, f.kinds())
		require.InDelta(t, 65, f.events()[1].At.Sub(f.events()[1].Since).Minutes(), 1)
	})
}

func catch(t *testing.T, status int, answer string) (string, *map[string]any, *string) {
	got, path := &map[string]any{}, new(string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, got)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, got, path
}

func channelAt(to string, c agentproto.WatchChannel) sender {
	return sender{c, services{to, to, to, to}}
}

// Every type that the hub can give has to work here.
func TestEveryType(t *testing.T) {
	for kind, want := range map[string]struct{ path, field string }{
		"telegram": {"/botsecret/sendMessage", "chat_id"}, "slack": {"/", "attachments"}, "discord": {"/", "embeds"}, "teams": {"/", "attachments"}, "mattermost": {"/", "attachments"},
		"matrix": {"/_matrix/client/v3/rooms/!r:x/send/m.room.message/kazami-", "formatted_body"}, "ntfy": {"/", "topic"}, "gotify": {"/message", "priority"},
		"pushover": {"/1/messages.json", "user"}, "webhook": {"/", "alert"}, "pagerduty": {"/v2/enqueue", "dedup_key"}, "incidentio": {"/v2/alert_events/http/src", "deduplication_key"},
	} {
		to, got, path := catch(t, 200, "")
		c := agentproto.WatchChannel{ID: "1", Type: kind, Secret: "secret", Lang: "en", Resolved: true, Chat: "1", URL: to, Source: "src", Topic: "ops", User: "u", Room: "!r:x"}
		if slices.Contains([]string{"slack", "discord", "teams", "mattermost"}, kind) {
			c.Secret = to
		}
		for _, e := range []string{Test, Down, Up} {
			*got = nil
			require.NoError(t, channelAt(to, c).send(t.Context(), event(e)), kind)
			require.Contains(t, *got, want.field, kind)
			require.Contains(t, *path, want.path, kind)
		}
		*got, c.Resolved = nil, false
		require.NoError(t, channelAt(to, c).send(t.Context(), event(Up)))
		require.Empty(t, *got, "its owner does not want to hear about the end")
	}
	for _, kind := range agentproto.WatchTypes {
		require.NotErrorIs(t, channelAt("http://127.0.0.1:1", agentproto.WatchChannel{Type: kind}).send(t.Context(), event(Down)), nil)
	}
}

func TestChannelsOfTheHub(t *testing.T) {
	list := channels(Config{Lang: "uk", Webhook: "https://example.com", Channels: []agentproto.WatchChannel{{ID: "1", Type: "slack", Lang: "xx"}, {ID: "2", Type: "slack", Lang: "ru"}}})
	require.Len(t, list, 3)
	require.Equal(t, "slack/1", list[1].name())
	first, _ := list[1].(sender)
	second, _ := list[2].(sender)
	require.Equal(t, "uk", first.Lang, "a newer hub may have more languages")
	require.Equal(t, "ru", second.Lang)
}

func event(kind string) Event {
	at := time.Date(2026, 12, 26, 20, 0, 0, 0, time.UTC)
	return Event{Kind: kind, Host: "web-1", Hub: "https://hub.test", Since: at, At: at.Add(95 * time.Minute), Reason: "connection refused"}
}

func TestTelegram(t *testing.T) {
	to, got, path := catch(t, 200, `{"ok":true}`)
	require.NoError(t, channelAt(to, agentproto.WatchChannel{Type: "telegram", Secret: "123:abc", Chat: "-100", Lang: "ru"}).send(t.Context(), event(Down)))
	require.Equal(t, "/bot123:abc/sendMessage", *path)
	require.Equal(t, "-100", (*got)["chat_id"])
	text, _ := (*got)["text"].(string)
	for _, part := range []string{"🔴 Хаб Kazami не отвечает", "web-1", "https://hub.test", "1 ч 35 мин", "connection refused"} {
		require.Contains(t, text, part)
	}
}

func TestWebhookLooksLikeTheOneOfTheHub(t *testing.T) {
	to, got, _ := catch(t, 204, "")
	hook := channelAt(to, agentproto.WatchChannel{Type: "webhook", URL: to, Lang: "en", Resolved: true})
	require.NoError(t, hook.send(t.Context(), event(Down)))
	down, _ := (*got)["alert"].(map[string]any)
	require.Equal(t, "fired", (*got)["kind"])
	require.Equal(t, "firing", down["state"])
	require.Equal(t, "critical", down["severity"])
	require.NotContains(t, down, "endsAt")

	*got = nil
	require.NoError(t, hook.send(t.Context(), event(Up)))
	up, _ := (*got)["alert"].(map[string]any)
	require.Equal(t, "resolved", up["state"])
	require.Equal(t, "2026-12-26T21:35:00Z", up["endsAt"])
	require.Equal(t, down["key"], up["key"], "a receiver closes the same alert")
}

func TestErrorsKeepSecrets(t *testing.T) {
	to, _, _ := catch(t, 401, `{"ok":false,"description":"Unauthorized"}`)
	err := channelAt(to, agentproto.WatchChannel{Type: "telegram", Secret: "123:topsecret", Lang: "en"}).send(t.Context(), event(Test))
	require.EqualError(t, err, "401 Unauthorized: Unauthorized")

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	for _, c := range []agentproto.WatchChannel{
		{Type: "telegram", Secret: "123:topsecret", Lang: "en"}, {Type: "slack", Secret: gone.URL + "/topsecret", Lang: "en"}, {Type: "webhook", URL: "http://bad host/topsecret", Lang: "en"},
	} {
		err := channelAt(gone.URL, c).send(t.Context(), event(Test))
		require.Error(t, err)
		require.NotContains(t, err.Error(), "topsecret")
	}
}

func TestTry(t *testing.T) {
	to, got, _ := catch(t, 200, "")
	require.NoError(t, Try(t.Context(), Config{Webhook: to, Lang: "uk"}, "web-1", "https://hub.test"))
	require.Equal(t, "test", (*got)["kind"])
	bad, _, _ := catch(t, 500, "")
	require.EqualError(t, Try(t.Context(), Config{Webhook: bad, Lang: "en"}, "web-1", "https://hub.test"), "webhook/own: 500 Internal Server Error")
}

func TestWordsInEveryLanguage(t *testing.T) {
	for _, lang := range Langs {
		for _, kind := range []string{Down, Up, Test} {
			title, text := words(lang, event(kind))
			require.NotEmpty(t, title)
			require.NotContains(t, text, "%!", lang)
			require.True(t, strings.Contains(text, "web-1") && strings.Contains(text, "https://hub.test"))
		}
	}
	require.Equal(t, "1 min", dictionary["en"].lasted(0))
	require.Equal(t, "3 d", dictionary["en"].lasted(75*time.Hour))
}
