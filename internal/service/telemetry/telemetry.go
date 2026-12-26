// Package telemetry answers questions about metrics, logs and traces: queries, the catalog and the volume
// of data.
package telemetry

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"slices"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/logmeter"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/internal/store/traces"
)

// Service reads metrics, logs and traces.
type Service struct {
	*core.Core
	engine *metrics.Engine
	flight *flight
	logs   *logs.Engine
	traces *traces.Engine
	// Meter makes metrics of new lines by the rules of log_metrics.
	Meter *logmeter.Meter
}

// New makes the service. memory is the limit of the hub in bytes, 0 if there is none.
func New(c *core.Core, engine *logs.Engine, memory int64) *Service {
	return &Service{Core: c, engine: metrics.NewEngine(c.Log, max(4, runtime.GOMAXPROCS(0)), memory), flight: newFlight(c.Now), logs: engine, traces: traces.NewEngine(), Meter: logmeter.New()}
}

// place is a store that the caller may read.
type place struct {
	project string // empty for the data without a project
	name    string
	key     manager.Key
}

// places lists the stores that the caller may read. Data without a project is visible only to
// those who may read the telemetry of the whole organization.
func (s *Service) places(ctx context.Context, m *core.Membership) ([]place, error) {
	rows, err := s.Store.Read().ListProjects(ctx, db.ListProjectsParams{OrgID: m.Org.ID, AllProjects: 1})
	if err != nil {
		return nil, err
	}
	var out []place
	for _, p := range rows {
		if m.InProject(p.ID).Allow(authz.Telemetry, authz.Read) {
			out = append(out, place{p.ID, p.Name, manager.Key{Org: m.Org.ID, Store: p.StoreID}})
		}
	}
	if m.Perms.Allow(authz.Telemetry, authz.Read) {
		return append(out, place{key: manager.Key{Org: m.Org.ID, Store: manager.Unbound}}), nil
	}
	if len(out) == 0 {
		return nil, apperr.Forbidden(string(authz.Telemetry) + ":" + authz.Read.String())
	}
	return out, nil
}

// opened is a set of stores in use.
type opened struct {
	refs    []*manager.Ref
	sources []metrics.Source
	broken  []string // names of projects whose stores cannot be opened
}

func (o *opened) release() {
	for _, r := range o.refs {
		r.Release()
	}
}

// open opens the stores for a query. One broken store does not hide the others.
func (s *Service) open(ctx context.Context, places []place) (*opened, error) {
	refs, errs := make([]*manager.Ref, len(places)), make([]error, len(places))
	var wg sync.WaitGroup
	for i, p := range places {
		wg.Go(func() { refs[i], errs[i] = s.Stores.Read(ctx, p.key) })
	}
	wg.Wait()
	out := &opened{}
	var failed error
	for i, p := range places {
		switch err := errs[i]; {
		case err == nil:
			out.refs = append(out.refs, refs[i])
			out.sources = append(out.sources, metrics.Source{Project: p.project, Store: refs[i].Store})
		case errors.Is(err, manager.ErrNoData), errors.Is(err, manager.ErrUnknown):
		case errors.Is(err, manager.ErrBroken):
			out.broken = append(out.broken, p.name)
		default:
			failed = err
		}
	}
	if failed != nil {
		out.release()
		return nil, failed
	}
	return out, nil
}

// needed leaves the places that a query can touch.
func needed(places []place, touches func(project string) bool) []place {
	return slices.DeleteFunc(slices.Clone(places), func(p place) bool { return !touches(p.project) })
}

// queryError turns errors of the engine into texts for people.
func queryError(query string, err error) error {
	var bad *metrics.ParseError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &bad):
		e := apperr.New(http.StatusBadRequest, "bad_query", "err.query", "text", bad.Text)
		at := len(utf16.Encode([]rune(query[:min(max(bad.Pos, 0), len(query))]))) // as a browser counts
		e.Position = &at
		return e
	case errors.Is(err, metrics.ErrTimeout):
		return apperr.New(http.StatusUnprocessableEntity, "query_timeout", "err.queryTimeout")
	case errors.Is(err, metrics.ErrTooManySamples):
		return apperr.New(http.StatusUnprocessableEntity, "query_too_heavy", "err.queryHeavy")
	case errors.Is(err, metrics.ErrTooManyQueries), errors.Is(err, manager.ErrBusy):
		e := apperr.New(http.StatusTooManyRequests, "busy", "err.queryBusy")
		e.RetryAfter = 5 * time.Second
		return e
	}
	return err
}
