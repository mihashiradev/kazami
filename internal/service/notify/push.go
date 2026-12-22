package notify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	send "github.com/mihashiradev/kazami/internal/notify"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/webpush"
)

const (
	maxDevices = 20 // of one person

	// A service may learn about a new device a little later than the hub.
	newDevice  = 2 * time.Minute
	testAgain  = 2 * time.Second
	testsAgain = 7
)

// PushDevice is a browser or a phone where a person gets alerts.
type PushDevice struct {
	ID        string     `json:"id"`
	Device    string     `json:"device" description:"Browser and system"`
	Hash      string     `json:"hash" description:"SHA-256 of the address of the subscription, hex: a browser finds itself by it"`
	CreatedAt time.Time  `json:"createdAt"`
	LastAt    *time.Time `json:"lastAt" description:"When the last message was sent"`
	LastError string     `json:"lastError"`
}

// PushState is what a browser needs to subscribe, and the devices of a person.
type PushState struct {
	Key     string       `json:"key" description:"Public key of the hub for PushManager.subscribe"`
	Devices []PushDevice `json:"devices"`
}

// Subscription is what PushManager.subscribe returns.
type Subscription struct {
	Endpoint string `json:"endpoint" maxLength:"2000"`
	Keys     struct {
		P256dh string `json:"p256dh" maxLength:"200"`
		Auth   string `json:"auth" maxLength:"100"`
	} `json:"keys"`
}

func deviceInfo(r db.PushDevice) PushDevice {
	return PushDevice{ID: r.ID, Device: r.Device, Hash: r.EndpointHash, CreatedAt: core.Millis(r.CreatedAt), LastAt: core.MillisPtr(r.LastAt), LastError: r.LastError}
}

func deviceAAD(device string) string { return crypto.AAD("push_devices", "subscription", device) }

var pushKeyAAD = crypto.AAD("instance", "push_key", "1")

// pushKey reads the key that signs messages. The first one who needs it makes it.
func (s *Service) pushKey(ctx context.Context) (webpush.Key, error) {
	read := func(q *db.Queries) (webpush.Key, bool, error) {
		inst, err := q.GetInstance(ctx)
		if err != nil || inst.PushKey.IsZero() {
			return webpush.Key{}, false, err
		}
		text, err := s.Keys.Open(pushKeyAAD, inst.PushKey)
		if err != nil {
			return webpush.Key{}, false, err
		}
		k, err := webpush.ParseKey(text)
		return k, true, err
	}
	k, ok, err := read(s.Store.Read())
	if err != nil || ok {
		return k, err
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		if k, ok, err = read(q); err != nil || ok {
			return err
		}
		if k, err = webpush.NewKey(); err != nil {
			return err
		}
		text, err := k.Secret()
		if err != nil {
			return err
		}
		return q.SetPushKey(ctx, s.Keys.Seal(pushKeyAAD, text))
	})
	return k, err
}

// PushState lists the devices of a person.
func (s *Service) PushState(ctx context.Context, who *core.Identity) (PushState, error) {
	k, err := s.pushKey(ctx)
	if err != nil {
		return PushState{}, err
	}
	rows, err := s.Store.Read().ListPushDevices(ctx, who.User.ID)
	out := PushState{Key: k.Public(), Devices: []PushDevice{}}
	for _, r := range rows {
		out.Devices = append(out.Devices, deviceInfo(r))
	}
	return out, err
}

// AddPush remembers a browser. The browser repeats it after every sign-in: the device stays the same,
// only its session is new.
func (s *Service) AddPush(ctx context.Context, who *core.Identity, in Subscription) (PushDevice, error) {
	sub := webpush.Subscription{Endpoint: in.Endpoint, P256dh: in.Keys.P256dh, Auth: in.Keys.Auth}
	if sub.Check() != nil {
		return PushDevice{}, apperr.Field("endpoint", "err.value")
	}
	raw, err := json.Marshal(sub)
	if err != nil {
		return PushDevice{}, err
	}
	sum := sha256.Sum256([]byte(in.Endpoint))
	hash := hex.EncodeToString(sum[:])
	var out PushDevice
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		rows, err := q.ListPushDevices(ctx, who.User.ID)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(rows, func(r db.PushDevice) bool { return r.EndpointHash == hash }); i >= 0 {
			r := rows[i]
			r.Device = who.Session.Device
			out = deviceInfo(r)
			return q.RenewPushDevice(ctx, db.RenewPushDeviceParams{
				Subscription: s.Keys.Seal(deviceAAD(r.ID), string(raw)), SessionID: who.Session.ID, Device: r.Device, ID: r.ID,
			})
		}
		if len(rows) >= maxDevices {
			return apperr.Field("endpoint", "err.tooMany", "n", maxDevices)
		}
		add := db.AddPushDeviceParams{
			ID: id.New(), UserID: who.User.ID, EndpointHash: hash, SessionID: who.Session.ID, Device: who.Session.Device, CreatedAt: s.Now().UnixMilli(),
		}
		add.Subscription = s.Keys.Seal(deviceAAD(add.ID), string(raw))
		out = PushDevice{ID: add.ID, Device: add.Device, Hash: hash, CreatedAt: core.Millis(add.CreatedAt)}
		return errors.Join(q.DeletePushEndpoint(ctx, hash), q.AddPushDevice(ctx, add))
	})
	return out, err
}

// RemovePush forgets a device.
func (s *Service) RemovePush(ctx context.Context, who *core.Identity, device string) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		n, err := q.DeletePushDevice(ctx, db.DeletePushDeviceParams{ID: device, UserID: who.User.ID})
		if err == nil && n == 0 {
			return apperr.NotFound()
		}
		return err
	})
}

// deviceOf opens the address of a device.
func (s *Service) deviceOf(ctx context.Context, user, device string, lang i18n.Lang) (c send.Channel, err error) {
	row, err := s.Store.Read().GetPushDevice(ctx, db.GetPushDeviceParams{ID: device, UserID: user})
	if meta.NotFound(err) {
		return c, errGone
	}
	if err != nil {
		return c, err
	}
	text, err := s.Keys.Open(deviceAAD(row.ID), row.Subscription)
	if err != nil {
		return c, err
	}
	d := &send.Device{Contact: "https://localhost", New: s.Now().Sub(core.Millis(row.CreatedAt)) < newDevice} // services do not accept an http address
	if s.PublicURL.Scheme == "https" {
		d.Contact = s.PublicURL.String()
	}
	if err := json.Unmarshal([]byte(text), &d.Subscription); err != nil {
		return c, err
	}
	d.Key, err = s.pushKey(ctx)
	return send.Channel{Type: send.Push, Lang: lang, Device: d}, err
}

// TestPush sends a message to a device of the person.
func (s *Service) TestPush(ctx context.Context, who *core.Identity, device string) (TestResult, error) {
	c, err := s.deviceOf(ctx, who.User.ID, device, i18n.Lang(who.User.Lang))
	if errors.Is(err, errGone) {
		return TestResult{}, apperr.NotFound()
	}
	if err != nil {
		return TestResult{}, err
	}
	if after, ok := s.tests.Take("push:" + who.User.ID); !ok {
		return TestResult{}, apperr.TooMany(after)
	}
	now, org := s.Now(), ""
	if m := who.Current(); m != nil {
		org = m.Org.Slug
	}
	started := time.Now()
	msg := send.Message{Kind: send.KindTest, Org: org, Alerts: []alerting.Alert{send.Sample(c.Lang, now)}, At: now, Hub: s.PublicURL.String()}
	var e *send.Error
	for n := 0; ; n++ {
		e, err = nil, s.Sender.Send(ctx, c, msg, nil)
		if err != nil && !errors.As(err, &e) {
			return TestResult{}, err
		}
		if e == nil || e.Final || !c.Device.New || n == testsAgain {
			break
		}
		select {
		case <-ctx.Done():
			return TestResult{}, ctx.Err()
		case <-time.After(testAgain):
		}
	}
	res := TestResult{OK: e == nil, LatencyMs: time.Since(started).Milliseconds()}
	at := now.UnixMilli()
	if e != nil {
		res.Error = e.Text
	}
	return res, s.Store.Tx(ctx, func(q *db.Queries) error {
		if e != nil && e.Gone {
			return q.DeletePush(ctx, device)
		}
		return q.SetPushResult(ctx, db.SetPushResultParams{LastAt: &at, LastError: res.Error, ID: device})
	})
}
