package instance

import (
	"context"
	"errors"

	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// Modules are parts of the hub that somebody may not need.
type Modules struct {
	Traces   *bool `json:"traces,omitempty" description:"Take traces of all organizations"`
	Checks   *bool `json:"checks,omitempty" description:"Check sites and other addresses of all organizations"`
	Clusters *bool `json:"clusters,omitempty" description:"Show clusters such as Docker Swarm in all organizations"`
}

// SetModules turns parts of the hub on and off. Traces that are stored already live out their term.
// Checks keep their settings and history, but what was known about the addresses is not known any more.
func (s *Service) SetModules(ctx context.Context, who *core.Identity, m *core.Membership, in Modules) error {
	diff, traces, checks, clusters := map[string]audit.Change{}, s.Traces.On(), s.Checks.On(), s.Clusters.On()
	set(diff, "traces", &traces, in.Traces)
	set(diff, "checks", &checks, in.Checks)
	set(diff, "clusters", &clusters, in.Clusters)
	if len(diff) == 0 {
		return nil
	}
	_, switched := diff["checks"]
	_, regrouped := diff["clusters"]
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		now := s.Now().UnixMilli()
		if err := q.SetModules(ctx, db.SetModulesParams{Traces: traces, Checks: checks, Clusters: clusters, UpdatedAt: now}); err != nil {
			return err
		}
		if switched && !checks {
			if err := errors.Join(q.EndAllIncidents(ctx, &now), q.ForgetCheckResults(ctx)); err != nil {
				return err
			}
		}
		if regrouped && !clusters {
			if err := q.ForgetClusters(ctx); err != nil {
				return err
			}
		}
		return s.note(ctx, q, who, m, audit.Entry{Action: audit.ModulesChanged, Diff: diff})
	}); err != nil {
		return err
	}
	s.Traces.Set(traces)
	s.Checks.Set(checks)
	s.Clusters.Set(clusters)
	var errs []error
	if switched {
		errs = append(errs, s.o.ChecksSwitched(ctx, checks, who.Lang))
	}
	if regrouped {
		errs = append(errs, s.o.ClustersSwitched(ctx, clusters, who.Lang))
	}
	return errors.Join(errs...)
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
