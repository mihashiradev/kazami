package account

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	notifyKey    = "notify"
	maxPrefs     = 200
	maxPrefBytes = 64 << 10
)

var (
	rePrefKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9.:_-]{0,63}$`)
	reClock   = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

// Preferences the hub itself understands; the others are kept as they are for the UI.
func checkPref(key, value string) bool {
	var s string
	switch key {
	case "timezone":
		return json.Unmarshal([]byte(value), &s) == nil && (s == "org" || valid.Timezone(s))
	case "timeFormat":
		return json.Unmarshal([]byte(value), &s) == nil && (s == "org" || s == "24" || s == "12")
	case "startPage":
		// A path inside the UI, never another site.
		return json.Unmarshal([]byte(value), &s) == nil && strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") &&
			!strings.Contains(s, `\`) && len(s) <= 200
	}
	return true
}

// Pref reads one preference, null if it was never set.
func (s *Service) Pref(ctx context.Context, who *core.Identity, key string) (json.RawMessage, error) {
	if !rePrefKey.MatchString(key) || key == notifyKey {
		return nil, apperr.NotFound()
	}
	value, err := s.Store.Read().GetUserPref(ctx, db.GetUserPrefParams{UserID: who.User.ID, Key: key})
	if meta.NotFound(err) {
		return json.RawMessage("null"), nil
	}
	return json.RawMessage(value), err
}

// SetPref stores one preference.
func (s *Service) SetPref(ctx context.Context, who *core.Identity, key string, value json.RawMessage) error {
	if !rePrefKey.MatchString(key) || key == notifyKey {
		return apperr.NotFound()
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, value); err != nil || compact.Len() == 0 || compact.Len() > maxPrefBytes || !checkPref(key, compact.String()) {
		return apperr.Field("value", "err.value")
	}
	return s.savePref(ctx, who, key, compact.String())
}

func (s *Service) savePref(ctx context.Context, who *core.Identity, key, value string) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		n, err := q.CountUserPrefs(ctx, db.CountUserPrefsParams{UserID: who.User.ID, ExceptKey: key})
		if err != nil {
			return err
		}
		if n >= maxPrefs {
			return apperr.Field("key", "err.tooMany", "n", maxPrefs)
		}
		return q.SetUserPref(ctx, db.SetUserPrefParams{UserID: who.User.ID, Key: key, Value: value, UpdatedAt: s.Now().UnixMilli()})
	})
}

// Notify is how the person wants to receive personal notifications.
type Notify struct {
	Email     bool   `json:"email"`
	Telegram  bool   `json:"telegram"`
	OnlyMine  bool   `json:"onlyMine"`
	Quiet     bool   `json:"quiet"`
	QuietFrom string `json:"quietFrom" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
	QuietTo   string `json:"quietTo" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
}

func defaultNotify() Notify {
	return Notify{Email: true, OnlyMine: true, QuietFrom: "23:00", QuietTo: "08:00"}
}

// NotifyPatch holds the fields to change; nil keeps the old value.
type NotifyPatch struct {
	Email     *bool   `json:"email,omitempty"`
	Telegram  *bool   `json:"telegram,omitempty"`
	OnlyMine  *bool   `json:"onlyMine,omitempty"`
	Quiet     *bool   `json:"quiet,omitempty"`
	QuietFrom *string `json:"quietFrom,omitempty"`
	QuietTo   *string `json:"quietTo,omitempty"`
}

// Notify reads the notification settings.
func (s *Service) Notify(ctx context.Context, who *core.Identity) (Notify, error) {
	n := defaultNotify()
	raw, err := s.Store.Read().GetUserPref(ctx, db.GetUserPrefParams{UserID: who.User.ID, Key: notifyKey})
	if meta.NotFound(err) {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	return n, json.Unmarshal([]byte(raw), &n)
}

// SetNotify changes the notification settings.
func (s *Service) SetNotify(ctx context.Context, who *core.Identity, in NotifyPatch) (Notify, error) {
	n, err := s.Notify(ctx, who)
	if err != nil {
		return n, err
	}
	patch, err := json.Marshal(in)
	if err != nil {
		return n, err
	}
	if err := json.Unmarshal(patch, &n); err != nil {
		return n, err
	}
	f := apperr.Fields{}
	if !reClock.MatchString(n.QuietFrom) {
		f.Add("quietFrom", "err.clock")
	}
	if !reClock.MatchString(n.QuietTo) {
		f.Add("quietTo", "err.clock")
	}
	if err := f.Err(); err != nil {
		return n, err
	}
	raw, err := json.Marshal(n)
	if err != nil {
		return n, err
	}
	return n, s.savePref(ctx, who, notifyKey, string(raw))
}
