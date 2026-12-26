package instance

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/backup"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/meter"
	"github.com/mihashiradev/kazami/internal/objstore"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/version"
)

const (
	stateRunning = "running"
	stateOK      = "ok"
	stateFailed  = "failed"

	tmpPrefix   = "backup-"
	lookEvery   = 30 * time.Second
	retryAfter  = 15 * time.Minute
	attempts    = 2
	historySize = 20
	keepHistory = 400 * 24 * time.Hour
	// lateAfter is how much a backup may be late before the hub worries.
	lateAfter = 2 * time.Hour
)

// Backup is a backup in the history.
type Backup struct {
	ID         string     `json:"id"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	Manual     bool       `json:"manual" description:"Started by a person, not by the schedule"`
	Attempt    int64      `json:"attempt" description:"2 when the first one failed"`
	Contents   string     `json:"contents" enum:"all,no_logs,settings"`
	State      string     `json:"state" enum:"running,ok,failed"`
	Error      string     `json:"error,omitempty" description:"Why it failed, or what is missing in a finished backup"`
	Name       string     `json:"name" description:"For the restore command"`
	Bytes      int64      `json:"bytes" description:"Size of the data"`
	Uploaded   int64      `json:"uploaded" description:"What had to be sent: files that are in the storage already are not sent again"`

	Progress *backup.Progress `json:"progress,omitempty" description:"Only while it is running"`
	Problem  *apperr.Msg      `json:"-"`
}

type running struct {
	id       string
	progress backup.Progress
}

func (s *Service) backupOf(r db.Backup) (Backup, error) {
	b := Backup{
		ID: r.ID, StartedAt: core.Millis(r.StartedAt), FinishedAt: core.MillisPtr(r.FinishedAt), Manual: r.StartedBy != nil, Attempt: r.Attempt,
		Contents: r.Contents, State: r.State, Name: r.Name, Bytes: r.Bytes, Uploaded: r.Uploaded,
	}
	if r.Error != nil {
		b.Problem = &apperr.Msg{}
		if err := json.Unmarshal([]byte(*r.Error), b.Problem); err != nil {
			return b, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now != nil && s.now.id == r.ID {
		p := s.now.progress
		b.Progress = &p
	}
	return b, nil
}

// Backups lists the last backups, the newest first.
func (s *Service) Backups(ctx context.Context) ([]Backup, error) {
	rows, err := s.Store.Read().ListBackups(ctx, historySize)
	if err != nil {
		return nil, err
	}
	out := make([]Backup, 0, len(rows))
	for _, r := range rows {
		b, err := s.backupOf(r)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// moment is the time of the schedule on a day.
func moment(row db.BackupSetting, day time.Time) time.Time {
	at, err := time.Parse("15:04", row.Time)
	if err != nil {
		at = time.Date(0, 1, 1, 3, 0, 0, 0, time.UTC) // the API does not let it through
	}
	return time.Date(day.Year(), day.Month(), day.Day(), at.Hour(), at.Minute(), 0, 0, day.Location())
}

func zone(row db.BackupSetting) *time.Location {
	loc, err := time.LoadLocation(row.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// after is the first scheduled time after now.
func after(row db.BackupSetting, now time.Time) time.Time {
	for day := now.In(zone(row)); ; day = moment(row, day.AddDate(0, 0, 1)) {
		if at := moment(row, day); at.After(now) && (row.Schedule != weekly || at.Weekday() == time.Sunday) {
			return at
		}
	}
}

// before is the last scheduled time that is not after now.
func before(row db.BackupSetting, now time.Time) time.Time {
	for day := now.In(zone(row)); ; day = moment(row, day.AddDate(0, 0, -1)) {
		if at := moment(row, day); !at.After(now) && (row.Schedule != weekly || at.Weekday() == time.Sunday) {
			return at
		}
	}
}

// next decides whether it is time for a backup, and which attempt it is. A backup that was missed
// while the hub was off is made as soon as it is on again.
func next(row db.BackupSetting, last *db.Backup, now time.Time) (attempt int64, ok bool) {
	if !row.Enabled || last != nil && last.State == stateRunning {
		return 0, false
	}
	due := before(row, now).UnixMilli()
	if due > row.UpdatedAt && (last == nil || due > last.StartedAt) {
		return 1, true
	}
	if last != nil && last.State == stateFailed && last.StartedBy == nil && last.Attempt < attempts && last.FinishedAt != nil &&
		now.UnixMilli()-*last.FinishedAt >= retryAfter.Milliseconds() {
		return last.Attempt + 1, true
	}
	return 0, false
}

// Run makes backups by the schedule until ctx is done.
func (s *Service) Run(ctx context.Context) error {
	if err := removeLeftovers(s.tmp()); err != nil {
		s.Log.WarnContext(ctx, "files of an interrupted backup are not deleted", "error", err)
	}
	stopped, err := json.Marshal(apperr.M("backup.fail.stopped"))
	if err != nil {
		return err
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.StopBackups(ctx, db.StopBackupsParams{FinishedAt: core.Ptr(s.Now().UnixMilli()), Error: core.Ptr(string(stopped))})
	}); err != nil {
		return err
	}
	if last, err := s.Store.Read().LastBackup(ctx, stateOK); err == nil && last.FinishedAt != nil {
		meter.Backup(time.UnixMilli(*last.FinishedAt))
	}
	for {
		if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "the schedule of backups does not work", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(lookEvery):
		}
	}
}

// Tick makes a backup if it is time.
func (s *Service) Tick(ctx context.Context) error {
	q := s.Store.Read()
	row, err := q.GetBackupSettings(ctx)
	if meta.NotFound(err) {
		return nil // the hub is not set up
	}
	if err != nil {
		return err
	}
	list, err := q.ListBackups(ctx, 1)
	if err != nil {
		return err
	}
	var last *db.Backup
	if len(list) > 0 {
		last = &list[0]
	}
	attempt, ok := next(row, last, s.Now())
	if !ok {
		return nil
	}
	b := db.AddBackupParams{ID: id.New(), StartedAt: s.Now().UnixMilli(), Attempt: attempt, Contents: row.Contents}
	if !s.begin(b.ID) {
		return nil
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error { return q.AddBackup(ctx, b) }); err != nil {
		s.end()
		return err
	}
	problem := s.make(ctx, b, row)
	if problem != nil && attempt == attempts && ctx.Err() == nil {
		s.tellOwners(ctx, *problem)
	}
	return nil
}

// Start makes a backup at once, in the background.
func (s *Service) Start(ctx context.Context, who *core.Identity, m *core.Membership) (Backup, error) {
	row, err := s.Store.Read().GetBackupSettings(ctx)
	if err != nil {
		return Backup{}, err
	}
	t, err := s.targetOf(row)
	if err != nil {
		return Backup{}, err
	}
	f := apperr.Fields{}
	if t.Validate(f); len(f) > 0 {
		return Backup{}, errNoStorage()
	}
	b := db.AddBackupParams{ID: id.New(), StartedAt: s.Now().UnixMilli(), StartedBy: &who.User.ID, Attempt: 1, Contents: row.Contents}
	if !s.begin(b.ID) {
		return Backup{}, apperr.New(http.StatusConflict, "backup_running", "settings.data.alreadyRunning")
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return errors.Join(q.AddBackup(ctx, b), s.note(ctx, q, who, m, audit.Entry{Action: audit.BackupNow}))
	}); err != nil {
		s.end()
		return Backup{}, err
	}
	out, err := s.backupOf(db.Backup{ID: b.ID, StartedAt: b.StartedAt, StartedBy: b.StartedBy, Attempt: 1, Contents: b.Contents, State: stateRunning})
	s.Go("backup", func(ctx context.Context) error { s.make(ctx, b, row); return nil })
	return out, err
}

func (s *Service) begin(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now != nil {
		return false
	}
	s.now = &running{id: id}
	return true
}

func (s *Service) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = nil
}

// make does the work and writes the result down. It returns the reason of a failure.
func (s *Service) make(ctx context.Context, b db.AddBackupParams, row db.BackupSetting) *apperr.Msg {
	defer s.end()
	log := s.Log.With("backup", b.ID)
	log.InfoContext(ctx, "backup has started", "contents", b.Contents, "attempt", b.Attempt)
	started := time.Now()
	res, err := s.copy(ctx, b, row)

	done := db.FinishBackupParams{ID: b.ID, FinishedAt: core.Ptr(s.Now().UnixMilli()), State: stateOK, Name: res.Name, Bytes: res.Bytes, Uploaded: res.Uploaded}
	var problem *apperr.Msg
	switch {
	case ctx.Err() != nil:
		problem = core.Ptr(apperr.M("backup.fail.stopped"))
	case err != nil:
		problem = reason(err)
	case len(res.Skipped) > 0:
		done.Error = text(apperr.M("backup.skipped", "n", len(res.Skipped), "projects", names(res.Skipped)))
	}
	if problem != nil {
		log.ErrorContext(ctx, "backup has failed", "error", err)
		done.State, done.Error = stateFailed, text(*problem)
	} else {
		meter.Backup(s.Now())
		log.InfoContext(ctx, "backup is ready", "name", res.Name, "bytes", res.Bytes, "uploaded", res.Uploaded, "took", time.Since(started).Round(time.Millisecond).String())
	}
	// The hub may be stopping, the result must be written anyway.
	ctx = context.WithoutCancel(ctx)
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return errors.Join(q.FinishBackup(ctx, done), q.DeleteOldBackups(ctx, s.Now().Add(-keepHistory).UnixMilli()))
	}); err != nil {
		log.ErrorContext(ctx, "the result of the backup is not saved", "error", err)
	}
	return problem
}

func text(m apperr.Msg) *string {
	raw, _ := json.Marshal(m) // texts and numbers always encode
	return core.Ptr(string(raw))
}

func names(list []string) string {
	const shown = 3
	out := ""
	for i, name := range list {
		if i == shown {
			return out + ", …"
		}
		if i > 0 {
			out += ", "
		}
		out += name
	}
	return out
}

// StoresOf lists the stores that a backup has to contain.
func StoresOf(ctx context.Context, q *db.Queries, stores *manager.Manager) ([]backup.Store, error) {
	keys, err := stores.Keys()
	if err != nil {
		return nil, err
	}
	have := map[manager.Key]bool{}
	for _, k := range keys {
		have[k] = true
	}
	projects, err := q.ListAllStores(ctx)
	if err != nil {
		return nil, err
	}
	orgs, err := q.ListOrgSlugs(ctx)
	if err != nil {
		return nil, err
	}
	var out []backup.Store
	for _, p := range projects {
		if have[manager.Key{Org: p.OrgID, Store: p.StoreID}] {
			out = append(out, backup.Store{Org: p.OrgID, OrgSlug: p.Slug, Store: p.StoreID, Project: p.ProjectID, Name: p.Name})
		}
	}
	for _, o := range orgs {
		if have[manager.Key{Org: o.ID, Store: manager.Unbound}] {
			out = append(out, backup.Store{Org: o.ID, OrgSlug: o.Slug, Store: manager.Unbound})
		}
	}
	return out, nil
}

func (s *Service) copy(ctx context.Context, b db.AddBackupParams, row db.BackupSetting) (backup.Result, error) {
	hub, err := s.Store.Read().GetInstance(ctx)
	if err != nil {
		return backup.Result{}, err
	}
	stores, err := StoresOf(ctx, s.Store.Read(), s.Stores)
	if err != nil {
		return backup.Result{}, err
	}
	to, err := s.o.Open(ctx)
	if err != nil {
		return backup.Result{}, &remoteError{err}
	}
	return backup.Job{
		To: remote{to}, Keys: s.Keys, Log: s.Log, Hub: hub.Uid, Version: version.Version, Now: time.UnixMilli(b.StartedAt), Contents: b.Contents, Traces: row.Traces, Keep: int(row.Keep),
		Tmp: filepath.Join(s.tmp(), tmpPrefix+b.ID), Meta: s.Store.Snapshot, Stores: stores,
		Snapshot: func(ctx context.Context, one backup.Store, dir string) error {
			return s.Stores.Snapshot(ctx, manager.Key{Org: one.Org, Store: one.Store}, dir, manager.Parts{Logs: b.Contents == backup.All, Traces: row.Traces})
		},
		Progress: func(p backup.Progress) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.now != nil && s.now.id == b.ID {
				s.now.progress = p
			}
		},
	}.Run(ctx)
}

// bucket opens the storage from the settings.
func (s *Service) bucket(ctx context.Context) (backup.Storage, error) {
	row, err := s.Store.Read().GetBackupSettings(ctx)
	if err != nil {
		return nil, err
	}
	t, err := s.targetOf(row)
	if err != nil {
		return nil, err
	}
	return t.Open(s.Net)
}

// remote marks the errors of the storage: they are explained to people, the others are not.
type remote struct{ to backup.Storage }

type remoteError struct{ err error }

func (e *remoteError) Error() string { return "storage: " + e.err.Error() }
func (e *remoteError) Unwrap() error { return e.err }

func mark(err error) error {
	if err == nil {
		return nil
	}
	return &remoteError{err}
}

func (r remote) List(ctx context.Context, prefix string, fn func(string, int64) error) error {
	return mark(r.to.List(ctx, prefix, fn))
}

func (r remote) Dirs(ctx context.Context, prefix string) ([]string, error) {
	out, err := r.to.Dirs(ctx, prefix)
	return out, mark(err)
}

func (r remote) Put(ctx context.Context, name string, body io.Reader, size int64) error {
	return mark(r.to.Put(ctx, name, body, size))
}

func (r remote) Get(ctx context.Context, name string) (io.ReadCloser, error) {
	out, err := r.to.Get(ctx, name)
	return out, mark(err)
}

func (r remote) Delete(ctx context.Context, name string) error { return mark(r.to.Delete(ctx, name)) }

func reason(err error) *apperr.Msg {
	var r *remoteError
	if errors.As(err, &r) {
		return objstore.Reason(r.err)
	}
	return core.Ptr(apperr.M("backup.fail.local"))
}

// tellOwners sends a letter about a failure, if there is mail.
func (s *Service) tellOwners(ctx context.Context, problem apperr.Msg) {
	q := s.Store.Read()
	first, err := q.FirstOrg(ctx)
	if err != nil {
		s.Log.ErrorContext(ctx, "owners of the hub are not told about the backup", "error", err)
		return
	}
	server, on, err := s.MailServer(ctx, first)
	if err == nil && !on {
		return // the alert is still there
	}
	owners, err2 := q.ListOwnersOf(ctx, first)
	if err := errors.Join(err, err2); err != nil {
		s.Log.ErrorContext(ctx, "owners of the hub are not told about the backup", "error", err)
		return
	}
	for _, o := range owners {
		letter := mail.BackupFailed(o.Email, i18n.Lang(o.Lang), s.PublicURL.Host, problem, s.Link("/settings/data"))
		if err := mail.Send(ctx, s.Net, server, letter); err != nil {
			s.Log.WarnContext(ctx, "the letter about the backup is not sent", "error", err)
		}
	}
}

// Late tells whether the hub has no fresh backup although it should, for the built-in alert.
func Late(ctx context.Context, q *db.Queries, now time.Time) (bool, error) {
	row, err := q.GetBackupSettings(ctx)
	if meta.NotFound(err) || err == nil && !row.Enabled {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var done int64
	good, err := q.LastBackup(ctx, stateOK)
	switch {
	case err == nil:
		done = good.StartedAt
	case !meta.NotFound(err):
		return false, err
	}
	// An attempt after a long pause of the hub is late, but it has the right to finish.
	list, err := q.ListBackups(ctx, 1)
	if err != nil {
		return false, err
	}
	if len(list) > 0 && now.Sub(time.UnixMilli(list[0].StartedAt)) < lateAfter {
		if b := list[0]; b.State == stateRunning || b.State == stateFailed && b.StartedBy == nil && b.Attempt < attempts {
			return false, nil
		}
	}
	// A change of the settings starts the count again: the time may be another one now.
	due := before(row, now.Add(-lateAfter)).UnixMilli()
	if due > done && due > row.UpdatedAt {
		return true, nil
	}
	last, err := q.LastBackup(ctx, stateFailed)
	if meta.NotFound(err) {
		return false, nil
	}
	return err == nil && last.StartedAt > done && last.StartedAt > row.UpdatedAt && (last.StartedBy != nil || last.Attempt >= attempts), err
}
