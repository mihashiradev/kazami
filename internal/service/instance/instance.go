// Package instance takes care of the hub itself: its state and its backups. It belongs to the
// owners of the first organization.
package instance

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/backup"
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
}

// Service works with the hub as a whole.
type Service struct {
	*core.Core
	o       Options
	started time.Time

	mu  sync.Mutex
	now *running // the backup in progress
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
	return s
}

// HubStatus is the state of the hub.
type HubStatus struct {
	Version   string    `json:"version"`
	StartedAt time.Time `json:"startedAt"`
	// Sizes in bytes.
	MetricsBytes  int64 `json:"metricsBytes" description:"Metrics of all organizations"`
	LogsBytes     int64 `json:"logsBytes" description:"Logs of all organizations"`
	SettingsBytes int64 `json:"settingsBytes" description:"The database with everything except metrics and logs"`
	DiskFree      int64 `json:"diskFree" description:"Free space on the disk of the hub"`
	DiskTotal     int64 `json:"diskTotal"`
}

// Status measures the hub.
func (s *Service) Status(_ context.Context) (HubStatus, error) {
	out := HubStatus{Version: version.Version, StartedAt: s.started.UTC()}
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
		m, l, err := s.Stores.Size(manager.Key{Org: k.Org})
		if err != nil {
			return out, err
		}
		out.MetricsBytes += m
		out.LogsBytes += l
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
