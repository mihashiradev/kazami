package ingest

import (
	"context"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

const (
	maxDescribed = 10_000 // metrics per project
	maxHelp      = 500
	// Two programs may describe one metric differently; it is not worth a write every time.
	describeEvery = time.Hour
)

type known struct {
	meta Meta
	at   time.Time
}

// describe saves types and descriptions of metrics when they change.
func (s *Service) describe(ctx context.Context, store manager.Key, list []Meta) error {
	if len(list) == 0 {
		return nil
	}
	s.mu.Lock()
	have := s.known[store]
	s.mu.Unlock()
	if have == nil {
		rows, err := s.Store.Read().ListMetricMetadata(ctx, db.ListMetricMetadataParams{OrgID: store.Org, StoreID: store.Store})
		if err != nil {
			return err
		}
		have = make(map[string]known, len(rows))
		for _, r := range rows {
			have[r.Name] = known{Meta{r.Name, r.Type, r.Unit, r.Help}, time.UnixMilli(r.UpdatedAt)}
		}
	}
	now := s.Now()
	var fresh []Meta
	s.mu.Lock()
	if s.known[store] == nil {
		s.known[store] = have
	}
	have = s.known[store]
	for _, m := range list {
		m.Help = clip(m.Help, maxHelp)
		m.Unit = clip(m.Unit, 32)
		old, ok := have[m.Name]
		if m.Name == "" || len(m.Name) > maxLabelName || ok && (old.meta == m || now.Sub(old.at) < describeEvery) || !ok && len(have) >= maxDescribed {
			continue
		}
		have[m.Name] = known{m, now}
		fresh = append(fresh, m)
	}
	s.mu.Unlock()
	if len(fresh) == 0 {
		return nil
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		for _, m := range fresh {
			if err := q.SetMetricMetadata(ctx, db.SetMetricMetadataParams{
				OrgID: store.Org, StoreID: store.Store, Name: m.Name, Type: m.Type, Unit: m.Unit, Help: m.Help, UpdatedAt: now.UnixMilli(),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// clip shortens a text and drops broken characters.
func clip(s string, limit int) string {
	if len(s) > limit {
		s = s[:limit]
	}
	return strings.ToValidUTF8(s, "")
}
