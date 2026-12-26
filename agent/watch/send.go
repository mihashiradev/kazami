package watch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	telegramAPI = "https://api.telegram.org"
	maxAnswer   = 16 << 10
	rule        = "hub-down"
)

// client follows no redirects: they would turn POST into GET.
var client = &http.Client{
	Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, TLSHandshakeTimeout: askLimit, IdleConnTimeout: time.Minute},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func channels(c Config) (out []channel) {
	if c.TelegramToken != "" {
		out = append(out, telegram{telegramAPI, c.TelegramToken, c.TelegramChat, c.Lang})
	}
	if c.Webhook != "" {
		out = append(out, webhook{c.Webhook, c.Lang})
	}
	return out
}

type telegram struct{ api, token, chat, lang string }

func (telegram) name() string { return "telegram" }

func (t telegram) send(ctx context.Context, e Event) error {
	title, text := words(t.lang, e)
	mark := map[string]string{Down: "🔴", Up: "🟢", Test: "🔵"}[e.Kind]
	return post(ctx, t.api+"/bot"+t.token+"/sendMessage", map[string]any{
		"chat_id": t.chat, "text": mark + " " + title + "\n\n" + text, "link_preview_options": map[string]bool{"is_disabled": true},
	})
}

type webhook struct{ url, lang string }

func (webhook) name() string { return "webhook" }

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

func (w webhook) send(ctx context.Context, e Event) error {
	title, text := words(w.lang, e)
	body := hook{Version: 1, Kind: e.Kind, Alert: hookAlert{
		Key: rule + "/" + e.Host, Rule: rule, Name: title, Severity: "critical", State: "firing", Summary: text,
		Labels: map[string]string{"host": e.Host}, StartsAt: e.Since.UTC(), URL: e.Hub,
	}}
	switch e.Kind {
	case Up:
		at := e.At.UTC()
		body.Alert.State, body.Alert.EndsAt = "resolved", &at
	case Test:
		body.Alert.Severity = "info"
	}
	return post(ctx, w.url, body)
}

// post sends JSON. Errors never have the address: it holds a secret.
func post(ctx context.Context, to string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, bytes.NewReader(raw))
	if err != nil {
		return errors.New("the address is wrong")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Kazami")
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
