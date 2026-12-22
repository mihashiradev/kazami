package httpapi

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	send "github.com/mihashiradev/kazami/internal/notify"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/webpush/webpushtest"
)

// phone subscribes a browser.
func phone(b *client, s *webpushtest.Service, name string) result {
	b.h.t.Helper()
	sub := s.Subscription(name)
	return b.ok("POST", "/me/push", m{"endpoint": sub.Endpoint, "keys": m{"p256dh": sub.P256dh, "auth": sub.Auth}})
}

func TestPush(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	s := webpushtest.New(t)
	h.deps.Notify.Sender.Net.RootCAs = s.Pool()
	key := b.ok("GET", "/me/push", nil).at("key").(string)
	require.Len(t, key, 87)
	require.Equal(t, key, b.ok("GET", "/me/push", nil).at("key"), "the key stays, subscriptions depend on it")

	first := phone(b, s, "one")
	id := first.at("id").(string)
	require.NotContains(t, first.text, s.URL, "the address is a secret")
	require.Equal(t, id, phone(b, s, "one").at("id"), "the same browser is the same device")
	phone(b, s, "two")
	devices := func(b *client) []any { return b.ok("GET", "/me/push", nil).at("devices").([]any) }
	require.Len(t, devices(b), 2)

	require.Equal(t, true, b.ok("POST", "/me/push/"+id+"/test", nil).at("ok"))
	got := s.Take()
	require.Len(t, got, 1)
	require.Equal(t, "/one", got[0].Path)
	require.Contains(t, got[0].Header.Get("Authorization"), "k="+key)

	// An alert comes to every device, although the person has changed no other setting.
	_, agent := newKey(b, "shop", newProject(b, "Shop"))
	h.write(agent, sample(h.now(), 95, "__name__", "load", "host", "web"))
	b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"forMs": 0}))
	b.ok("PATCH", "/me/notify", m{"onlyMine": false})
	tell := func() {
		for range 3 {
			h.evaluate()
			h.wait(31 * time.Second)
			h.write(agent, sample(h.now(), 95, "__name__", "load", "host", "web"))
		}
	}
	tell()
	got = s.Take()
	require.Len(t, got, 2)
	require.ElementsMatch(t, []string{"/one", "/two"}, []string{got[0].Path, got[1].Path})
	var body send.PushBody
	require.NoError(t, json.Unmarshal([]byte(got[0].Text), &body))
	require.Equal(t, 8030, body.WebPush)
	require.Contains(t, body.Notification.Body, "host=web")
	require.Contains(t, body.Notification.Navigate, "https://hub.example.com/alerts?alert=")
	require.Equal(t, got[0].Header.Get("Topic"), body.Notification.Tag)
	require.Len(t, body.Notification.Tag, 32)
	require.NotContains(t, b.ok("GET", "/orgs/acme/deliveries", nil).text, "user:")

	// The person has removed the site from the phone.
	h.wait(3 * time.Minute)
	s.Answer(410)
	b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"name": "Second", "forMs": 0}))
	tell()
	require.Empty(t, devices(b), "the services do not know them any more")

	// Google does not know a new subscription for some seconds.
	id = phone(b, s, "one").at("id").(string)
	s.Answer(410, 201)
	require.Equal(t, true, b.ok("POST", "/me/push/"+id+"/test", nil).at("ok"))
	require.Len(t, devices(b), 1)
	s.Answer(403)
	res := b.ok("POST", "/me/push/"+id+"/test", nil)
	require.Equal(t, false, res.at("ok"))
	require.Contains(t, res.at("error"), "403")
	require.Contains(t, devices(b)[0].(m)["lastError"], "403")
	s.Answer(201)

	// Nobody can touch the devices of others; a browser that changes hands belongs to the new person.
	ed := invite(h, b, "ed@example.com", "viewer")
	ed.do("DELETE", "/me/push/"+id, nil).fails(404, "not_found")
	ed.do("POST", "/me/push/"+id+"/test", nil).fails(404, "not_found")
	phone(ed, s, "one")
	require.Empty(t, devices(b))
	require.Len(t, devices(ed), 1)

	for _, bad := range []m{{"endpoint": "http://push.example.com/x", "keys": m{"p256dh": "a", "auth": "b"}}, {"endpoint": s.URL, "keys": m{"p256dh": "a", "auth": "b"}}} {
		ed.do("POST", "/me/push", bad).fails(422, "validation_failed")
	}
}

// A device that is signed out does not show alerts any more.
func TestPushEndsWithSession(t *testing.T) {
	h, b := ready(t)
	s := webpushtest.New(t)
	left := func() string { return h.value("SELECT count(*) FROM push_devices") }
	other := h.client().login(ownerEmail, ownerPassword)
	phone(b, s, "one")
	phone(other, s, "two")
	b.ok("DELETE", "/me/sessions/others", nil)
	require.Equal(t, "1", left())
	b.ok("POST", "/auth/logout", nil)
	require.Equal(t, "0", left())
}

// Anybody in an organization may send an address, so it must not lead into the network of the hub.
func TestPushStaysOutside(t *testing.T) {
	h, b := ready(t)
	s := webpushtest.New(t)
	h.deps.Notify.Sender.Net = safenet.Net{Timeout: time.Second}
	for _, host := range []string{"10.0.0.5", "192.168.1.1", "100.64.0.1", "[fd00::1]", "127.0.0.1", "169.254.169.254"} {
		sub := s.Subscription("x")
		id := b.ok("POST", "/me/push", m{"endpoint": "https://" + host + "/x", "keys": m{"p256dh": sub.P256dh, "auth": sub.Auth}}).at("id").(string)
		started := time.Now()
		res := b.ok("POST", "/me/push/"+id+"/test", nil)
		require.Equal(t, false, res.at("ok"), host)
		require.Less(t, time.Since(started), 500*time.Millisecond, "%s: no connection is even tried", host)
	}
}
