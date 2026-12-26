package hosts

import (
	"context"
	"slices"
	"time"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// causeWindow is how old the last failure of a container may be to explain an alert of now.
const causeWindow = 20 * time.Minute

// Cause tells why something has failed by the labels of its alert: a container of a host, or a service of a
// cluster. nil means that nobody knows.
func (s *Service) Cause(ctx context.Context, org string, ls map[string]string) (*alerting.Cause, error) {
	q := s.Store.Read()
	var out alerting.Cause
	if ls["host"] != "" && ls["container"] != "" {
		h, err := q.GetHostByName(ctx, db.GetHostByNameParams{OrgID: org, Name: ls["host"]})
		if err != nil {
			if meta.NotFound(err) {
				err = nil
			}
			return nil, err
		}
		if out, err = s.causeOfBox(ctx, q, h, func(r db.Container) bool { return r.Name == ls["container"] }); err != nil {
			return nil, err
		}
	}
	if ls[labelCluster] != "" && ls["service"] != "" {
		more, err := s.causeInCluster(ctx, q, org, ls)
		if err != nil {
			return nil, err
		}
		if out.Reason == "" {
			more.Line, out = first(out.Line, more.Line), more
		}
		out.Line = first(out.Line, more.Line)
	}
	if out.Reason == "" && out.Line == "" {
		return nil, nil //nolint:nilnil // nobody knows
	}
	if out.Reason == "" {
		out.Reason = agentproto.TroubleOther
	}
	return &out, nil
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Service) causeInCluster(ctx context.Context, q *db.Queries, org string, ls map[string]string) (out alerting.Cause, err error) {
	all, err := q.ListClusters(ctx, org)
	if err != nil {
		return out, err
	}
	i := slices.IndexFunc(all, func(c db.Cluster) bool { return c.Name == ls[labelCluster] })
	if i < 0 {
		return out, nil
	}
	c := all[i]
	st, err := stateOfCluster(c.State)
	if err != nil {
		return out, err
	}
	for _, v := range st.Services {
		if v.Stack == ls["namespace"] && v.Name == ls["service"] && v.ill() && v.Reason != agentproto.TroubleStarting {
			out = alerting.CauseOf(v.Reason, v.Detail)
		}
	}
	hosts, err := q.ListClusterHosts(ctx, db.ListClusterHostsParams{OrgID: org, ClusterID: &c.ID})
	if err != nil {
		return out, err
	}
	for _, h := range hosts {
		if textOf(h.ClusterID) != c.ID {
			continue
		}
		box, err := s.causeOfBox(ctx, q, h, func(r db.Container) bool {
			return r.ComposeProject == ls["namespace"] && r.ComposeService == ls["service"]
		})
		if err != nil {
			return out, err
		}
		if box.Reason != "" && (out.Reason == "" || out.Reason == box.Reason) {
			box.Line = first(box.Line, out.Line)
			out = box
		}
		if out.Line != "" {
			break
		}
	}
	return out, nil
}

// causeOfBox finds the last failure of the containers of a host that fit.
func (s *Service) causeOfBox(ctx context.Context, q *db.Queries, h db.Host, fits func(db.Container) bool) (out alerting.Cause, err error) {
	rows, err := q.ListHostContainers(ctx, db.ListHostContainersParams{OrgID: h.OrgID, HostID: h.ID})
	if err != nil {
		return out, err
	}
	since := s.Now().Add(-causeWindow).UnixMilli()
	for _, r := range rows {
		if !fits(r) || r.RemovedAt != nil && *r.RemovedAt < since {
			continue
		}
		if r.State != "running" && !r.Stopped && (r.ExitCode != 0 || r.OomKilled) {
			if out = failure(r.ExitCode, r.OomKilled, r.LastLine); out.Line != "" {
				return out, nil
			}
		}
		// It works at this moment, but it has just failed: the events remember how.
		events, err := q.ListContainerEvents(ctx, db.ListContainerEventsParams{OrgID: h.OrgID, HostID: h.ID, Name: r.Name, Limit: 10})
		if err != nil {
			return out, err
		}
		for _, e := range events {
			if e.At < since || e.Kind != eventDie && e.Kind != eventOOM && e.Kind != eventRestart {
				continue
			}
			if e.ExitCode == 0 && e.Kind != eventOOM && e.Detail == "" {
				continue
			}
			found := failure(e.ExitCode, e.Kind == eventOOM, e.Detail)
			if out.Reason == "" || out.Line == "" && found.Line != "" {
				out = found
			}
		}
		if out.Line != "" {
			return out, nil
		}
	}
	return out, nil
}

func failure(code int64, oom bool, line string) alerting.Cause {
	if oom {
		return alerting.Cause{Reason: alerting.ReasonOOM, Line: line}
	}
	return alerting.Cause{Reason: agentproto.TroubleExit, Code: int(code), Line: line}
}
