package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/backup"
	"github.com/mihashiradev/kazami/internal/config"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/objstore"
	"github.com/mihashiradev/kazami/internal/platform/datadir"
	"github.com/mihashiradev/kazami/internal/platform/diskusage"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/instance"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/vlog"
	"github.com/mihashiradev/kazami/internal/version"
)

const (
	s3Prefix = "s3://"
	// restoring is where the files of a backup wait until all of them are there.
	restoring = "restoring"

	envKeyID    = "AWS_ACCESS_KEY_ID"
	envSecret   = "AWS_SECRET_ACCESS_KEY" //nolint:gosec // the name of a variable
	envRegion   = "AWS_REGION"
	envEndpoint = "AWS_ENDPOINT_URL"
)

func newStores(dir string, store *meta.Store) (*manager.Manager, error) {
	log := slog.New(slog.DiscardHandler)
	if err := vlog.Setup(log, 0); err != nil {
		return nil, err
	}
	return manager.New(manager.Options{
		Dir: dir, Log: log, Now: time.Now, Retention: core.RetentionOf(store), ProjectSeries: projectSeries, OrgSeries: orgSeries,
	}), nil
}

// ——— backup ———

func backupTo() tool {
	var to, contents string
	var keep int
	var traces bool
	return tool{
		offline: true, long: true,
		flags: func(fs *flag.FlagSet) {
			fs.StringVar(&to, "to", "", "directory for the backup, for example on another disk; the next one adds only what is new")
			fs.StringVar(&contents, "contents", backup.All, "what to copy: "+strings.Join(backup.Contents, ", "))
			fs.BoolVar(&traces, "traces", false, "copy traces too, they take much space")
			fs.IntVar(&keep, "keep", 0, "how many backups of this hub to leave in the directory, 0 leaves all")
		},
		run: func(ctx context.Context, cfg config.Config, store *meta.Store, keys *crypto.Keys, out io.Writer) (err error) {
			if to == "" {
				return errors.New("--to is required")
			}
			if !slices.Contains(backup.Contents, contents) {
				return fmt.Errorf("--contents must be one of: %s", strings.Join(backup.Contents, ", "))
			}
			if keep < 0 {
				return errors.New("--keep must not be negative")
			}
			if err := store.BindKey(ctx, keys); err != nil {
				return err
			}
			stores, err := newStores(cfg.DataDir, store)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, stores.Close(context.WithoutCancel(ctx))) }()
			hub, err := store.Read().GetInstance(ctx)
			if err != nil {
				return err
			}
			list, err := instance.StoresOf(ctx, store.Read(), stores)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(to, 0o700); err != nil {
				return err
			}
			res, err := backup.Job{
				To: backup.Dir(to), Keys: keys, Log: slog.New(slog.NewTextHandler(out, nil)), Hub: hub.Uid, Version: version.Version, Now: time.Now(),
				Contents: contents, Traces: traces, Keep: keep, Tmp: filepath.Join(cfg.DataDir, "tmp", "backup-"+id.New()), Meta: store.Snapshot, Stores: list,
				Snapshot: func(ctx context.Context, s backup.Store, dir string) error {
					return stores.Snapshot(ctx, manager.Key{Org: s.Org, Store: s.Store}, dir, manager.Parts{Logs: contents == backup.All, Traces: traces})
				},
			}.Run(ctx)
			if err != nil {
				return err
			}
			if len(res.Skipped) > 0 {
				return fmt.Errorf("the backup %s is ready, but these projects cannot be opened and are not in it: %s", res.Name, strings.Join(res.Skipped, ", "))
			}
			_, err = fmt.Fprintf(out, "Backup %s is ready: %s of data, %s of new files.\nIt opens only with the current %s, keep a copy of the key somewhere else.\n",
				res.Name, size(res.Bytes), size(res.Uploaded), config.EnvSecretKey)
			return err
		},
	}
}

func size(n int64) string {
	const step = 1024
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, i := float64(n), 0
	for ; v >= step && i < len(units)-1; i++ {
		v /= step
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// ——— restore ———

// restore holds the flags of the command.
type restore struct {
	from, name, hub, project string
	list, verify             bool
	endpoint, region         string
	keyID, secretFile        string
	hostStyle, insecure      bool

	cfg    config.Config
	keys   *crypto.Keys
	getenv func(string) string
	out    io.Writer
}

func (r *restore) flags(fs *flag.FlagSet) {
	fs.StringVar(&r.from, "from", "", "a directory with backups or s3://bucket/prefix; by default the storage from the settings of this hub")
	fs.StringVar(&r.name, "backup", "", "name of the backup, for example 20261222T030000Z; by default the newest one")
	fs.StringVar(&r.hub, "hub", "", "which hub to restore, if there are backups of several ones")
	fs.StringVar(&r.project, "project", "", "restore only the metrics and logs of one project of this hub: organization/project")
	fs.BoolVar(&r.list, "list", false, "show the backups and stop")
	fs.BoolVar(&r.verify, "verify-only", false, "read the whole backup and check it without writing anything")
	fs.StringVar(&r.endpoint, "endpoint", "", "address of an S3-compatible storage, "+envEndpoint+" by default; empty means Amazon S3")
	fs.StringVar(&r.region, "region", "", "region of the bucket, "+envRegion+" by default")
	fs.StringVar(&r.keyID, "access-key-id", "", "access key, "+envKeyID+" by default; without a key an IAM role of the server is used")
	fs.StringVar(&r.secretFile, "secret-file", "", "file with the secret of the access key, "+envSecret+" by default")
	fs.BoolVar(&r.hostStyle, "virtual-host", false, "the storage wants the bucket in the host name, not in the path")
	fs.BoolVar(&r.insecure, "insecure", false, "do not check the certificate of the storage")
}

func runRestore(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	r := &restore{getenv: getenv, out: stdout}
	var err error
	if r.cfg, err = config.Load("restore", args, getenv, stderr, r.flags); errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err == nil {
		r.keys, err = crypto.Derive(r.cfg.SecretKey.Bytes())
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kazami-hub: %v\n", err)
		return exitUsage
	}
	ctx, stop := interruptible()
	defer stop()
	if err := r.run(ctx); err != nil {
		_, _ = fmt.Fprintf(stderr, "kazami-hub: %v\n", err)
		return exitError
	}
	return exitOK
}

func (r *restore) say(format string, args ...any) { _, _ = fmt.Fprintf(r.out, format+"\n", args...) }

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// storage opens the place with backups.
func (r *restore) storage(ctx context.Context) (backup.Storage, error) {
	switch {
	case r.from == "":
		return r.stored(ctx)
	case !strings.HasPrefix(r.from, s3Prefix):
		if info, err := os.Stat(r.from); err != nil {
			return nil, err
		} else if !info.IsDir() {
			return nil, fmt.Errorf("%s is not a directory", r.from)
		}
		return backup.Dir(r.from), nil
	}
	bucket, prefix, _ := strings.Cut(strings.TrimPrefix(r.from, s3Prefix), "/")
	t := objstore.Target{
		Provider: objstore.S3, Bucket: bucket, Prefix: prefix, Endpoint: or(r.endpoint, r.getenv(envEndpoint)), Region: or(or(r.region, r.getenv(envRegion)), "us-east-1"),
		PathStyle: !r.hostStyle, VerifyTLS: !r.insecure, AccessKeyID: or(r.keyID, r.getenv(envKeyID)), Secret: r.getenv(envSecret),
	}
	if r.secretFile != "" {
		raw, err := os.ReadFile(r.secretFile)
		if err != nil {
			return nil, err
		}
		t.Secret = strings.TrimSpace(string(raw))
	}
	if t.Endpoint == "" {
		t.Provider, t.Auth = objstore.AWS, "keys"
		if t.AccessKeyID == "" {
			t.Auth = "role"
		}
	}
	return r.open(t)
}

func (r *restore) open(t objstore.Target) (backup.Storage, error) {
	f := apperr.Fields{}
	t.Validate(f)
	var bad []string
	for _, name := range slices.Sorted(maps.Keys(f)) {
		bad = append(bad, name+": "+i18n.T(i18n.EN, f[name]))
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("the storage is not described completely:\n  %s", strings.Join(bad, "\n  "))
	}
	n := newCore(r.cfg, nil, r.keys, nil).Net
	if u, err := url.Parse(t.Endpoint); err == nil && (u.Hostname() == "localhost" || strings.HasPrefix(u.Hostname(), "127.")) {
		n.AllowLoopback = true // the person at the console may do what the web form may not
	}
	b, err := t.Open(n)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// stored takes the storage from the settings of the hub that is already here.
func (r *restore) stored(ctx context.Context) (_ backup.Storage, err error) {
	path := filepath.Join(r.cfg.DataDir, "meta.db")
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("there is no hub in %s, so say where the backups are with --from", r.cfg.DataDir)
	}
	store, err := meta.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, store.Close(ctx)) }()
	if err := store.BindKey(ctx, r.keys); err != nil {
		return nil, err
	}
	t, err := instance.New(newCore(r.cfg, store, r.keys, slog.New(slog.DiscardHandler)), instance.Options{Dir: r.cfg.DataDir}).StoredStorage(ctx)
	if err != nil {
		return nil, err
	}
	return r.open(t)
}

func (r *restore) run(ctx context.Context) error {
	from, err := r.storage(ctx)
	if err != nil {
		return err
	}
	if r.list {
		return r.show(ctx, from)
	}
	m, err := backup.Pick(ctx, from, r.keys, r.hub, r.name)
	if errors.Is(err, backup.ErrSeveral) {
		return fmt.Errorf("%w: see them with --list and pass --hub", err)
	}
	if err != nil {
		return err
	}
	r.say("Backup of %s made by kazami-hub %s: %d files, %s.", m.CreatedAt.Format(time.RFC3339), m.Version, len(m.Files), size(m.Bytes()))
	if len(m.Skipped) > 0 {
		r.say("These projects could not be read then and are not in it: %s", strings.Join(m.Skipped, ", "))
	}
	src := backup.Source{From: from, Keys: r.keys, Manifest: m}
	switch {
	case r.verify:
		src.Progress = r.progress(m.Bytes())
		if err := src.Fetch(ctx, "", func(backup.File) bool { return true }); err != nil {
			return err
		}
		r.say("The backup is complete and not damaged.")
		return nil
	case r.project != "":
		return r.one(ctx, src)
	}
	return r.all(ctx, src)
}

func (r *restore) show(ctx context.Context, from backup.Storage) error {
	list, err := backup.List(ctx, from, r.hub)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return backup.ErrNone
	}
	r.say("%-18s %-18s %s", "BACKUP", "HUB", "KEY")
	for _, f := range list {
		note := ""
		if f.Key != r.keys.ID().String() {
			note = "  another " + config.EnvSecretKey + " is needed"
		}
		r.say("%-18s %-18s %s%s", f.Name, f.Hub, f.Key, note)
	}
	return nil
}

// progress prints every tenth part.
func (r *restore) progress(total int64) func(int64) {
	said := make(chan int64, 1)
	said <- 0
	return func(n int64) {
		last := <-said
		if part := n * 10 / max(total, 1); part > last && part < 10 {
			r.say("  %d %%", part*10)
			last = part
		}
		said <- last
	}
}

// room checks the space before the first byte is written.
func (r *restore) room(dir string, need int64) error {
	u, err := diskusage.Of(dir)
	if err != nil {
		return err
	}
	if free := int64(min(u.Free, 1<<62)); free < need {
		return fmt.Errorf("the backup needs %s, but only %s is free in %s", size(need), size(free), dir)
	}
	return nil
}

// all restores a whole hub on a clean machine.
func (r *restore) all(ctx context.Context, src backup.Source) (err error) {
	dir, err := datadir.Open(r.cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	for _, name := range []string{"meta.db", "data"} {
		if _, err := os.Lstat(filepath.Join(dir.Path(), name)); err == nil {
			return fmt.Errorf("there is a hub in %s already: a whole backup goes only to an empty directory, move %s away or pass --project", dir.Path(), name)
		}
	}
	if err := r.room(dir.Path(), src.Manifest.Bytes()); err != nil {
		return err
	}
	tmp := filepath.Join(dir.Path(), restoring)
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
	// The database goes first: if it does not fit this hub, there is no need to wait for the rest.
	if err := src.Fetch(ctx, tmp, backup.File.Meta); err != nil {
		return err
	}
	if err := r.adopt(ctx, filepath.Join(tmp, "meta.db")); err != nil {
		return err
	}
	src.Progress = r.progress(src.Manifest.Bytes())
	if err := src.Fetch(ctx, tmp, func(f backup.File) bool { return !f.Meta() }); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(tmp, "data"), filepath.Join(dir.Path(), "data")); err != nil && !os.IsNotExist(err) {
		return err
	}
	// The hub exists from this moment.
	if err := os.Rename(filepath.Join(tmp, "meta.db"), dir.MetaDB()); err != nil {
		return err
	}
	r.say("The hub is restored to %s. Start it with the same %s; everyone has to sign in again.", dir.Path(), config.EnvSecretKey)
	r.say("If the old hub still works, stop it: both would send alerts and read the same sources.")
	return nil
}

// adopt checks the database and makes it a new hub. The old one may still be alive, and two hubs
// must not delete each other's backups.
func (r *restore) adopt(ctx context.Context, path string) (err error) {
	store, err := meta.Open(ctx, path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close(ctx)) }()
	if err := store.BindKey(ctx, r.keys); err != nil {
		return err
	}
	return store.Tx(ctx, func(q *db.Queries) error { return q.SetInstanceUID(ctx, crypto.NewHubID()) })
}

// one puts back the metrics and logs of a project of a hub that works, for example after somebody
// has set a retention that is too short.
func (r *restore) one(ctx context.Context, src backup.Source) error {
	orgSlug, project, ok := strings.Cut(r.project, "/")
	if !ok {
		return errors.New("--project must look like organization/project")
	}
	var from *backup.Store
	for i, s := range src.Manifest.Stores {
		if s.OrgSlug == orgSlug && (s.Project == project || s.Project == "" && project == manager.Unbound) {
			from = &src.Manifest.Stores[i]
		}
	}
	if from == nil {
		var have []string
		for _, s := range src.Manifest.Stores {
			have = append(have, s.OrgSlug+"/"+or(s.Project, manager.Unbound))
		}
		return fmt.Errorf("the backup has no data of %s; it has: %s", r.project, or(strings.Join(have, ", "), "only settings"))
	}
	return withStore(r.cfg, r.out, tool{offline: true, long: true, run: func(_ context.Context, cfg config.Config, store *meta.Store, keys *crypto.Keys, _ io.Writer) (err error) {
		if err := store.BindKey(ctx, keys); err != nil {
			return err
		}
		org, err := store.Read().GetOrgBySlug(ctx, orgSlug)
		if meta.NotFound(err) {
			return fmt.Errorf("this hub has no organization %s", orgSlug)
		}
		if err != nil {
			return err
		}
		key := manager.Key{Org: org.ID, Store: manager.Unbound}
		if from.Project != "" {
			p, err := store.Read().GetProject(ctx, db.GetProjectParams{OrgID: org.ID, ID: project})
			if meta.NotFound(err) {
				return fmt.Errorf("this hub has no project %s, create it first", r.project)
			}
			if err != nil {
				return err
			}
			key.Store = p.StoreID
		}
		stores, err := newStores(cfg.DataDir, store)
		if err != nil {
			return err
		}
		var need int64
		for _, f := range src.Manifest.Files {
			if f.Of(*from) {
				need += f.Size
			}
		}
		if err := r.room(cfg.DataDir, need); err != nil {
			return err
		}
		tmp := filepath.Join(cfg.DataDir, restoring)
		if err := os.RemoveAll(tmp); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
		src.Progress = r.progress(need)
		if err := src.Fetch(ctx, tmp, func(f backup.File) bool { return f.Of(*from) }); err != nil {
			return err
		}
		dir := filepath.Join(tmp, filepath.FromSlash(from.Dir()))
		if _, err := os.Stat(dir); err != nil {
			return fmt.Errorf("the backup has no files of %s", r.project)
		}
		if err := stores.Replace(key, dir); err != nil {
			return err
		}
		r.say("The data of %s is as it was at %s. What was there before is in the trash directory of the hub for a day.", r.project, src.Manifest.CreatedAt.Format(time.RFC3339))
		return nil
	}})
}
