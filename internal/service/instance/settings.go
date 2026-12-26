package instance

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/backup"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/objstore"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	daily  = "daily"
	weekly = "weekly"

	maxKeep = 365
)

var reTime = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// BackupSettings is when and where the hub makes backups.
type BackupSettings struct {
	Version  int64        `json:"version"`
	Enabled  bool         `json:"enabled"`
	Schedule string       `json:"schedule" enum:"daily,weekly" description:"Weekly means Sunday"`
	Time     string       `json:"time" description:"HH:MM"`
	Timezone string       `json:"timezone"`
	Keep     int64        `json:"keep" description:"How many backups to keep"`
	Contents string       `json:"contents" enum:"all,no_logs,settings"`
	Traces   bool         `json:"traces" description:"Whether backups with data have traces too"`
	Storage  Storage      `json:"storage"`
	LastTest *StorageTest `json:"lastTest" description:"Null after a change of the storage"`
	NextAt   *time.Time   `json:"nextAt" description:"Null when backups are off"`
}

// Storage is a bucket. The fields depend on the provider.
type Storage struct {
	Provider     string         `json:"provider" enum:"aws,r2,s3"`
	Region       string         `json:"region"`
	Bucket       string         `json:"bucket" description:"Empty until the storage is set"`
	Prefix       string         `json:"prefix"`
	StorageClass string         `json:"storageClass"`
	SSE          string         `json:"sse"`
	KMSKeyID     string         `json:"kmsKeyId"`
	Auth         string         `json:"auth"`
	AccountID    string         `json:"accountId"`
	Jurisdiction string         `json:"jurisdiction"`
	Preset       string         `json:"preset"`
	Endpoint     string         `json:"endpoint"`
	PathStyle    bool           `json:"pathStyle"`
	VerifyTLS    bool           `json:"verifyTls"`
	AccessKeyID  string         `json:"accessKeyId"`
	Secret       core.SecretSet `json:"secret"`
}

// StorageTest is the last check of the storage.
type StorageTest struct {
	OK    bool      `json:"ok"`
	At    time.Time `json:"at"`
	By    string    `json:"by"`
	Ms    int64     `json:"ms" description:"How long it took"`
	Error string    `json:"error,omitempty"`

	Problem *apperr.Msg `json:"-"`
}

// storedTest is the same in the database.
type storedTest struct {
	OK    bool        `json:"ok"`
	At    int64       `json:"at"`
	By    string      `json:"by"`
	Ms    int64       `json:"ms"`
	Error *apperr.Msg `json:"error,omitempty"`
}

// BackupPatch changes the settings; nil keeps the old value.
type BackupPatch struct {
	Enabled  *bool   `json:"enabled,omitempty"`
	Schedule *string `json:"schedule,omitempty" enum:"daily,weekly"`
	Time     *string `json:"time,omitempty" description:"HH:MM"`
	Timezone *string `json:"timezone,omitempty"`
	Keep     *int64  `json:"keep,omitempty" minimum:"1" maximum:"365"`
	Contents *string `json:"contents,omitempty" enum:"all,no_logs,settings"`
	Traces   *bool   `json:"traces,omitempty"`
	// The storage changes as a whole. Without a secret the stored one stays.
	Storage *objstore.StorageInput `json:"storage,omitempty" description:"Replaces the storage. Leave the secret out to keep the stored one"`
}

// targetOf reads the stored storage with its secret.
func (s *Service) targetOf(row db.BackupSetting) (objstore.Target, error) {
	t := objstore.Target{Provider: row.Provider}
	if err := json.Unmarshal([]byte(row.Config), &t); err != nil {
		return t, err
	}
	if row.Secret.IsZero() {
		return t, nil
	}
	var err error
	t.Secret, err = s.Keys.Open(crypto.AAD("backup_settings", "secret", "1"), row.Secret)
	return t, err
}

// StoredStorage is the storage from the settings, for the restore command.
func (s *Service) StoredStorage(ctx context.Context) (objstore.Target, error) {
	row, err := s.Store.Read().GetBackupSettings(ctx)
	if err != nil {
		return objstore.Target{}, err
	}
	return s.targetOf(row)
}

func (s *Service) settingsOf(row db.BackupSetting) (BackupSettings, error) {
	t := objstore.Target{}
	if err := json.Unmarshal([]byte(row.Config), &t); err != nil {
		return BackupSettings{}, err
	}
	out := BackupSettings{
		Version: row.Version, Enabled: row.Enabled, Schedule: row.Schedule, Time: row.Time, Timezone: row.Timezone, Keep: row.Keep, Contents: row.Contents, Traces: row.Traces,
		Storage: Storage{
			Provider: row.Provider, Region: t.Region, Bucket: t.Bucket, Prefix: t.Prefix, StorageClass: t.StorageClass, SSE: t.SSE, KMSKeyID: t.KMSKeyID,
			Auth: t.Auth, AccountID: t.AccountID, Jurisdiction: t.Jurisdiction, Preset: t.Preset, Endpoint: t.Endpoint, PathStyle: t.PathStyle,
			VerifyTLS: t.VerifyTLS, AccessKeyID: t.AccessKeyID, Secret: core.SecretSet{Last4: row.SecretLast4, SetAt: core.MillisPtr(row.SecretSetAt)},
		},
	}
	if row.LastTest != nil {
		var last storedTest
		if err := json.Unmarshal([]byte(*row.LastTest), &last); err != nil {
			return out, err
		}
		out.LastTest = &StorageTest{OK: last.OK, At: core.Millis(last.At), By: last.By, Ms: last.Ms, Problem: last.Error}
	}
	if row.Enabled {
		next := after(row, s.Now()).UTC()
		out.NextAt = &next
	}
	return out, nil
}

// BackupSettings reads the settings.
func (s *Service) BackupSettings(ctx context.Context) (BackupSettings, error) {
	row, err := s.Store.Read().GetBackupSettings(ctx)
	if err != nil {
		return BackupSettings{}, err
	}
	return s.settingsOf(row)
}

func (in *BackupPatch) check() error {
	f := apperr.Fields{}
	if in.Schedule != nil && *in.Schedule != daily && *in.Schedule != weekly {
		f.Add("schedule", "err.value")
	}
	if in.Time != nil && !reTime.MatchString(*in.Time) {
		f.Add("time", "err.value")
	}
	if in.Timezone != nil && !valid.Timezone(*in.Timezone) {
		f.Add("timezone", "err.value")
	}
	if in.Keep != nil && (*in.Keep < 1 || *in.Keep > maxKeep) {
		f.Add("keep", "err.range", "min", 1, "max", maxKeep)
	}
	if in.Contents != nil && !slices.Contains(backup.Contents, *in.Contents) {
		f.Add("contents", "err.value")
	}
	return f.Err()
}

func set[T comparable](diff map[string]audit.Change, name string, field, next *T) {
	if next == nil || *next == *field {
		return
	}
	diff[name] = audit.Change{From: *field, To: *next}
	*field = *next
}

func fieldsOf(raw string) (map[string]any, error) {
	out := map[string]any{}
	err := json.Unmarshal([]byte(raw), &out)
	return out, err
}

// draft completes a storage from the form with the stored secret and validates it.
func (s *Service) draft(row db.BackupSetting, in objstore.StorageInput, prefix string) (objstore.Target, error) {
	t := in.Target()
	if t.Secret == "" && t.Provider == row.Provider {
		old, err := s.targetOf(row)
		if err != nil {
			return t, err
		}
		t.Secret = old.Secret
	}
	f, out := apperr.Fields{}, apperr.Fields{}
	t.Validate(f)
	for name, m := range f {
		out[prefix+name] = m
	}
	return t, out.Err()
}

// SetBackupSettings changes the settings.
func (s *Service) SetBackupSettings(ctx context.Context, who *core.Identity, m *core.Membership, version int64, in BackupPatch) (out BackupSettings, err error) {
	if err := in.check(); err != nil {
		return out, err
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetBackupSettings(ctx)
		if err != nil {
			return err
		}
		if version != 0 && version != row.Version {
			return apperr.Stale()
		}
		diff, newSecret := map[string]audit.Change{}, false
		set(diff, "enabled", &row.Enabled, in.Enabled)
		set(diff, "schedule", &row.Schedule, in.Schedule)
		set(diff, "time", &row.Time, in.Time)
		set(diff, "timezone", &row.Timezone, in.Timezone)
		set(diff, "keep", &row.Keep, in.Keep)
		set(diff, "contents", &row.Contents, in.Contents)
		set(diff, "traces", &row.Traces, in.Traces)
		if in.Storage != nil {
			t, err := s.draft(row, *in.Storage, "storage.")
			if err != nil {
				return err
			}
			if newSecret, err = s.putTarget(&row, t, in.Storage.Secret, diff); err != nil {
				return err
			}
		}
		if row.Enabled {
			t, err := s.targetOf(row)
			if err != nil {
				return err
			}
			f := apperr.Fields{}
			if t.Validate(f); len(f) > 0 {
				return errNoStorage()
			}
		}
		if len(diff) == 0 && !newSecret {
			out, err = s.settingsOf(row)
			return err
		}
		if err := q.UpdateBackupSettings(ctx, db.UpdateBackupSettingsParams{
			Enabled: row.Enabled, Schedule: row.Schedule, Time: row.Time, Timezone: row.Timezone, Keep: row.Keep, Contents: row.Contents, Traces: row.Traces,
			Provider: row.Provider, Config: row.Config, Secret: row.Secret, SecretLast4: row.SecretLast4, SecretSetAt: row.SecretSetAt,
			LastTest: row.LastTest, UpdatedAt: s.Now().UnixMilli(),
		}); err != nil {
			return err
		}
		row.Version++
		if out, err = s.settingsOf(row); err != nil {
			return err
		}
		if newSecret {
			if err := s.note(ctx, q, who, m, audit.Entry{Action: audit.StorageSecret}); err != nil {
				return err
			}
		}
		if len(diff) == 0 {
			return nil
		}
		return s.note(ctx, q, who, m, audit.Entry{Action: audit.BackupsChanged, Diff: diff})
	})
	return out, err
}

// putTarget stores a storage. A secret that was typed again is a change even if it is the same.
func (s *Service) putTarget(row *db.BackupSetting, t objstore.Target, typed string, diff map[string]audit.Change) (newSecret bool, err error) {
	raw, err := json.Marshal(t)
	if err != nil {
		return false, err
	}
	was, err := fieldsOf(row.Config)
	if err != nil {
		return false, err
	}
	is, err := fieldsOf(string(raw))
	if err != nil {
		return false, err
	}
	changed := typed != ""
	set(diff, "storage.provider", &row.Provider, &t.Provider)
	for name := range maps.Keys(union(was, is)) {
		if was[name] != is[name] {
			diff["storage."+name] = audit.Change{From: was[name], To: is[name]}
			changed = true
		}
	}
	row.Config = string(raw)
	switch {
	case t.Secret == "": // a role instead of keys
		row.Secret, row.SecretLast4, row.SecretSetAt = crypto.Secret{}, "", nil
	case typed != "":
		row.Secret, row.SecretLast4 = s.Keys.Seal(crypto.AAD("backup_settings", "secret", "1"), t.Secret), crypto.Last4(t.Secret)
		row.SecretSetAt = core.Ptr(s.Now().UnixMilli())
	}
	if changed {
		row.LastTest = nil
	}
	return typed != "" && t.Secret != "", nil
}

func union(a, b map[string]any) map[string]any {
	out := maps.Clone(a)
	maps.Copy(out, b)
	return out
}

func errNoStorage() error {
	return apperr.New(http.StatusConflict, "storage_incomplete", "settings.data.noStorage")
}

func (s *Service) note(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, e audit.Entry) error {
	e.OrgID, e.Actor = m.Org.ID, who.Actor()
	return audit.Record(ctx, q, s.Now(), e)
}

// TestStorage tries a storage from the form. The result is remembered if this is what is stored.
func (s *Service) TestStorage(ctx context.Context, who *core.Identity, m *core.Membership, in objstore.StorageInput) (check.Result, error) {
	row, err := s.Store.Read().GetBackupSettings(ctx)
	if err != nil {
		return check.Result{}, err
	}
	t, err := s.draft(row, in, "")
	if err != nil {
		return check.Result{}, err
	}
	stored, err := s.targetOf(row)
	if err != nil {
		return check.Result{}, err
	}
	r := t.Check(ctx, s.Net)
	last := storedTest{OK: r.OK(), At: s.Now().UnixMilli(), By: who.Actor().Name, Error: r.Err}
	for _, step := range r.Steps {
		last.Ms += step.Ms
	}
	raw, err := json.Marshal(last)
	if err != nil {
		return check.Result{}, err
	}
	return r, s.Store.Tx(ctx, func(q *db.Queries) error {
		now, err := q.GetBackupSettings(ctx)
		if err != nil {
			return err
		}
		if now.Version == row.Version && t == stored {
			if err := q.SetBackupTest(ctx, core.Ptr(string(raw))); err != nil {
				return err
			}
		}
		e := audit.Entry{Action: audit.StorageTested, TargetKind: "storage", TargetName: t.Bucket}
		if !r.OK() {
			e.Action = audit.StorageFailed
		}
		return s.note(ctx, q, who, m, e)
	})
}
