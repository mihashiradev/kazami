package instance

import (
	"context"

	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// Modules are parts of the hub that somebody may not need.
type Modules struct {
	Traces *bool `json:"traces,omitempty" description:"Take traces of all organizations"`
}

// SetModules turns parts of the hub on and off. Traces that are stored already live out their term.
func (s *Service) SetModules(ctx context.Context, who *core.Identity, m *core.Membership, in Modules) error {
	diff, traces := map[string]audit.Change{}, s.Traces.On()
	set(diff, "traces", &traces, in.Traces)
	if len(diff) == 0 {
		return nil
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := q.SetTraces(ctx, db.SetTracesParams{Traces: traces, UpdatedAt: s.Now().UnixMilli()}); err != nil {
			return err
		}
		return s.note(ctx, q, who, m, audit.Entry{Action: audit.ModulesChanged, Diff: diff})
	}); err != nil {
		return err
	}
	s.Traces.Set(traces)
	return nil
}

// DeleteTraces deletes the traces of all organizations now.
func (s *Service) DeleteTraces(ctx context.Context, who *core.Identity, m *core.Membership) error {
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return s.note(ctx, q, who, m, audit.Entry{Action: audit.TracesDeleted})
	}); err != nil {
		return err
	}
	return s.Stores.DropTraces(ctx)
}
