// Package instance takes care of the hub itself: its state and its backups. It belongs to the
// owners of the first organization.
package instance

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/backup"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/platform/diskusage"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/version"
)

// Options of the service.
type Options struct {
	Dir  string // the data directory
	Disk func(dir string) (diskusage.Usage, error)
	// Open opens the storage of backups, tests replace it.
	Open func(ctx context.Context) (backup.Storage, error)
	// LogLevel is the level of the log of the hub, info by default.
	LogLevel *slog.LevelVar
	// NoUpdateCheck forbids asking about new versions.
	NoUpdateCheck bool
	// Releases and Version are the address of the latest release and the version of this hub, tests replace them.
	Releases, Version string
	// ChecksSwitched tells other parts that checks of addresses are on or off now.
	ChecksSwitched func(ctx context.Context, on bool, lang i18n.Lang) error
	// ClustersSwitched is the same for clusters.
	ClustersSwitched func(ctx context.Context, on bool, lang i18n.Lang) error
}

// Service works with the hub as a whole.
type Service struct {
	*core.Core
	o       Options
	started time.Time

	mu      sync.Mutex
	now     *running // the backup in progress
	updates Updates
}

// New makes the service.
func New(c *core.Core, o Options) *Service {
	s := &Service{Core: c, o: o, started: c.Now()}
	if s.o.Disk == nil {
		s.o.Disk = diskusage.Of
	}
	if s.o.Open == nil {
		s.o.Open = s.bucket
	}
	if s.o.LogLevel == nil {
		s.o.LogLevel = new(slog.LevelVar)
	}
	if s.o.Releases == "" {
		s.o.Releases = version.Releases
	}
	if s.o.Version == "" {
		s.o.Version = version.Version
	}
	if s.o.ChecksSwitched == nil {
		s.o.ChecksSwitched = func(context.Context, bool, i18n.Lang) error { return nil }
	}
	return s
}

// HubStatus is the state of the hub.
type HubStatus struct {
	Version   string    `json:"version"`
	StartedAt time.Time `json:"startedAt"`
	// Sizes in bytes.
	MetricsBytes  int64 `json:"metricsBytes" description:"Metrics of all organizations"`
	LogsBytes     int64 `json:"logsBytes" description:"Logs of all organizations"`
	TracesBytes   int64 `json:"tracesBytes" description:"Traces of all organizations"`
	SettingsBytes int64 `json:"settingsBytes" description:"The database with everything except metrics, logs and traces"`
	DiskFree      int64 `json:"diskFree" description:"Free space on the disk of the hub"`
	DiskTotal     int64 `json:"diskTotal"`

	LogLevel      string  `json:"logLevel" enum:"debug,info,warn,error"`
	Traces        bool    `json:"traces" description:"The hub takes traces"`
	Checks        bool    `json:"checks" description:"The hub and the agents check addresses"`
	Clusters      bool    `json:"clusters" description:"The hub shows clusters"`
	ChecksWorking int64   `json:"checksWorking" description:"Checks of all organizations that are not paused"`
	StatusPages   int64   `json:"statusPages" description:"Open status pages of all organizations"`
	Updates       Updates `json:"updates"`
}

// Status measures the hub.
func (s *Service) Status(ctx context.Context) (HubStatus, error) {
	out := HubStatus{Version: s.o.Version, StartedAt: s.started.UTC(), LogLevel: levelName(s.o.LogLevel.Level()), Traces: s.Traces.On(), Checks: s.Checks.On(), Clusters: s.Clusters.On(), Updates: s.Updates()}
	q := s.Store.Read()
	var err error
	if out.ChecksWorking, err = q.CountWorkingChecks(ctx); err != nil {
		return out, err
	}
	if out.StatusPages, err = q.CountOpenStatusPages(ctx); err != nil {
		return out, err
	}
	keys, err := s.Stores.Keys()
	if err != nil {
		return out, err
	}
	orgs := map[string]bool{}
	for _, k := range keys {
		if orgs[k.Org] {
			continue
		}
		orgs[k.Org] = true
		size, err := s.Stores.Size(manager.Key{Org: k.Org})
		if err != nil {
			return out, err
		}
		out.MetricsBytes += size.Metrics
		out.LogsBytes += size.Logs
		out.TracesBytes += size.Traces
	}
	files, err := filepath.Glob(filepath.Join(s.o.Dir, "meta.db*"))
	if err != nil {
		return out, err
	}
	for _, f := range files {
		if info, err := os.Stat(f); err == nil {
			out.SettingsBytes += info.Size()
		} else if !os.IsNotExist(err) {
			return out, err
		}
	}
	u, err := s.o.Disk(s.o.Dir)
	if err != nil {
		return out, err
	}
	out.DiskFree, out.DiskTotal = int64(u.Free), int64(u.Total) //nolint:gosec // no disk is that big
	return out, nil
}

// tmp is where snapshots are made: they are links to files of the data, so it is the same disk.
func (s *Service) tmp() string { return filepath.Join(s.o.Dir, "tmp") }

func removeLeftovers(dir string) error {
	list, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range list {
		if ok, _ := filepath.Match(tmpPrefix+"*", e.Name()); ok {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
