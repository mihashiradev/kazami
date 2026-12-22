package notify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/webpush"
)

const (
	pushLife = 24 * time.Hour // how long a service keeps a message for a phone that is off
	maxPush  = 500            // characters of the text
	// declarative marks the format that Safari shows even if the service worker of the site does not
	// work.
	declarative = 8030
	maxTopic    = 32
)

// Device is a browser or a phone of a person.
type Device struct {
	webpush.Subscription
	Key     webpush.Key
	Contact string // an address of the hub for the people who run the service
	// New marks a subscription that has just been made. Google answers "gone" to messages for it for
	// some seconds, so it is worth trying again.
	New bool
}

// Networks of one's own. Services of push messages are never there, and every person of an
// organization may send an address, not only those who manage channels.
var private = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("fc00::/7"),
}

// PushBody is what the service worker of the UI gets, see public/sw.js.
type PushBody struct {
	WebPush      int              `json:"web_push"`
	Notification PushNotification `json:"notification"`
}

// PushNotification is a notification on a screen.
type PushNotification struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Navigate string `json:"navigate"`
	Lang     string `json:"lang"`
	Tag      string `json:"tag,omitempty"`
}

func (s Sender) push(ctx context.Context, c Channel, m Message) error {
	card := m.card(c.Lang)
	body := PushBody{declarative, PushNotification{
		Title: mark(card) + " " + card.Title, Body: short(plain(card, false), maxPush), Navigate: card.URL, Lang: string(c.Lang),
	}}
	topic := ""
	if len(m.Alerts) == 1 {
		// News about an alert takes the place of the earlier one, on the screen and in the queue of
		// the service.
		sum := sha256.Sum256([]byte(m.Org + "/" + m.Alerts[0].ID))
		topic = base64.RawURLEncoding.EncodeToString(sum[:])[:maxTopic]
		body.Notification.Tag = topic
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	sealed, err := webpush.Encrypt(c.Device.Subscription, raw)
	if err != nil {
		return err
	}
	auth, err := c.Device.Key.Authorization(c.Device.Endpoint, c.Device.Contact, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Device.Endpoint, bytes.NewReader(sealed))
	if err != nil {
		return &Error{Text: i18n.T(c.Lang, apperr.M("net.failed")), Final: true}
	}
	urgency := "normal"
	if m.Kind == KindTest || !card.Resolved && card.Color != colors[alerting.Info] {
		urgency = "high" // wakes a sleeping phone
	}
	for k, v := range map[string]string{
		"Authorization": auth, "Content-Encoding": "aes128gcm", "Content-Type": "application/octet-stream", "User-Agent": "Kazami",
		"TTL": strconv.Itoa(int(pushLife.Seconds())), "Urgency": urgency, "Topic": topic,
	} {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	n := s.Net
	n.Deny = append(append([]netip.Prefix{}, n.Deny...), private...)
	_, err = s.do(n.Direct(), c.Lang, req)
	if e := (*Error)(nil); errors.As(err, &e) && e.Gone && c.Device.New {
		e.Gone, e.Final = false, false
	}
	return err
}
