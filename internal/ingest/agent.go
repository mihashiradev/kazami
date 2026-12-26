package ingest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/internal/platform/realip"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// What agents are told to do.
const (
	metricsInterval = 15 * time.Second
	logLinesPerSec  = 2000
	// soonInterval is for reports while a person waits for the first reading of a target.
	soonInterval = 5 * time.Second
)

// ErrNotAgent means that the key was issued for another program.
var ErrNotAgent = errors.New("this key is not for agents; get one in Hosts → Add host")

// refusal returns the HTTP status of errors that a sender must not repeat as is, 0 for others.
func refusal(err error) int {
	switch {
	case errors.Is(err, ErrKey):
		return http.StatusUnauthorized
	case errors.Is(err, ErrNotAgent), errors.Is(err, hosts.ErrTooMany), errors.Is(err, hosts.ErrTaken):
		return http.StatusForbidden
	case errors.Is(err, hosts.ErrUnknown):
		return http.StatusConflict
	case errors.Is(err, hosts.ErrRemoved):
		return http.StatusGone
	case errors.Is(err, hosts.ErrReport):
		return http.StatusBadRequest
	}
	return 0
}

// fromHost returns the key as it works for the data of a host.
func (s *Service) fromHost(ctx context.Context, k *key, hostID string) (*key, error) {
	if !k.agent {
		return nil, ErrNotAgent
	}
	at := hostKey{k.org, hostID}
	s.mu.Lock()
	p := s.places[at]
	s.mu.Unlock()
	if p == nil || s.Now().After(p.until) {
		found, err := s.hosts.Find(ctx, k.org, hostID)
		if err != nil {
			return nil, err
		}
		p = s.remember(at, found)
	}
	if k.id != p.Key && k.project != "" && k.project != p.Project {
		return nil, hosts.ErrUnknown // the report decides whether this key may have the host
	}
	// The registry knows the project: a person may have moved the host away from the one of the key.
	one := &key{id: k.id, org: k.org, agent: true, host: p.Host, cluster: p.ClusterName, project: p.Project, store: manager.Key{Org: k.org, Store: manager.Unbound}}
	if p.Project != "" {
		one.store.Store = p.Store
	}
	return one, nil
}

func (s *Service) remember(at hostKey, found hosts.Place) *place {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := &place{Place: found, until: s.Now().Add(keyCache)}
	if old := s.places[at]; old != nil {
		p.sampled = old.sampled
	}
	s.places[at] = p
	return p
}

// sampled tells the registry that a host sends metrics.
func (s *Service) sampled(ctx context.Context, org, hostID string) {
	now := s.Now()
	s.mu.Lock()
	p := s.places[hostKey{org, hostID}]
	due := p != nil && now.Sub(p.sampled) >= touchEvery
	if due {
		p.sampled = now
	}
	s.mu.Unlock()
	if !due {
		return
	}
	if err := s.hosts.Sampled(ctx, org, hostID); err != nil {
		s.Log.ErrorContext(ctx, "the time of metrics is not saved", "error", err)
	}
}

// Report accepts the report of an agent and answers with its configuration.
func (s *Service) Report(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set(agentproto.HeaderBoot, s.boot)
	place, targets, checks, soon, warnings, err := s.report(w, r)
	switch status := refusal(err); {
	case status != 0:
		http.Error(w, err.Error(), status)
		return
	case errors.Is(err, errTooLarge):
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	case errors.Is(err, errUnreadable):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case err != nil:
		if ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "report failed", "error", err)
		}
		retryAfter(w, busyRetry)
		http.Error(w, "the hub could not save the report", http.StatusServiceUnavailable)
		return
	}
	interval := hosts.Interval
	if soon {
		interval = soonInterval
	}
	body, err := proto.Marshal(&agentproto.ReportResponse{
		Host: place.Host,
		Config: &agentproto.AgentConfig{
			MetricsIntervalS: uint32(metricsInterval / time.Second),
			ReportIntervalS:  uint32(interval / time.Second),
			Logs:             place.Logs.Config(logLinesPerSec),
			Scrapes:          targets,
			Checks:           checks,
			Cluster:          place.Cluster,
		},
		Warnings: warnings,
	})
	if err != nil {
		http.Error(w, "no answer", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", typeProto)
	_, _ = w.Write(body) // an error means that the agent is gone
}

// Actions tells an agent what to do with its containers. The question waits here until there is
// something to do. Only the key of the last report may ask: another one could steal orders.
func (s *Service) Actions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set(agentproto.HeaderBoot, s.boot)
	org, host, in, err := s.question(w, r)
	switch status := refusal(err); {
	case status != 0:
		http.Error(w, err.Error(), status)
		return
	case errors.Is(err, errTooLarge), errors.Is(err, errUnreadable):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case err != nil:
		if ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "a question about actions failed", "error", err)
		}
		retryAfter(w, busyRetry)
		http.Error(w, "the hub could not answer", http.StatusServiceUnavailable)
		return
	}
	out := &agentproto.ActionOrders{}
	if done := in.GetDone(); done != nil {
		s.hosts.Ordered(org, host, done)
	} else {
		out.Actions = s.hosts.Orders(ctx, org, host)
	}
	body, err := proto.Marshal(out)
	if err != nil {
		http.Error(w, "no answer", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", typeProto)
	_, _ = w.Write(body) // an error means that the agent is gone; the person will be told that it is silent
}

// Cluster accepts the state of a whole cluster from one of its managers.
func (s *Service) Cluster(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set(agentproto.HeaderBoot, s.boot)
	answer, err := s.cluster(w, r)
	switch status := refusal(err); {
	case status != 0:
		http.Error(w, err.Error(), status)
	case errors.Is(err, errTooLarge):
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
	case errors.Is(err, errUnreadable):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case err != nil:
		if ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "the state of a cluster is not saved", "error", err)
		}
		retryAfter(w, busyRetry)
		http.Error(w, "the hub could not save the state of the cluster", http.StatusServiceUnavailable)
	default:
		body, _ := proto.Marshal(answer) // it has only two numbers
		w.Header().Set("Content-Type", typeProto)
		_, _ = w.Write(body) //nolint:gosec // it is not a page
	}
}

func (s *Service) cluster(w http.ResponseWriter, r *http.Request) (*agentproto.ClusterResponse, error) {
	ctx := r.Context()
	k, err := s.authenticate(ctx, secret(r.Header.Get("Authorization")), realip.Of(r, s.trusted))
	if err != nil {
		return nil, err
	}
	if !k.agent {
		return nil, ErrNotAgent
	}
	release, err := s.slot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	raw, err := readBody(w, r)
	if err != nil {
		return nil, err
	}
	var in agentproto.ClusterReport
	if len(raw) > maxReport || errors.Is(checkProto(raw, clusterShape, minParts), errTooLarge) {
		return nil, errTooLarge
	}
	if proto.Unmarshal(raw, &in) != nil {
		return nil, errUnreadable
	}
	told, err := s.hosts.ReportCluster(ctx, hosts.Sender{Org: k.org, KeyID: k.id, Project: k.project, CreatedAt: k.created}, r.Header.Get(agentproto.HeaderHost), &in)
	if err != nil {
		return nil, err
	}
	if len(told.Notes) > 0 {
		// The name of the batch is what the agent repeats if the hub could not answer.
		last := told.Notes[len(told.Notes)-1]
		batch := LogBatch{ID: fmt.Sprintf("notes-%s-%d-%d", told.ID, last.Time.UnixMilli(), len(told.Notes)), Replay: true, Rows: told.Notes}
		at := &key{id: k.id, org: k.org, agent: true, project: told.Project, store: told.Store}
		if _, err := s.writeLogs(ctx, "cluster", at, batch, 0); err != nil {
			return nil, err
		}
		if err := s.hosts.Noted(ctx, k.org, told.ID, last.Time); err != nil {
			return nil, err
		}
	}
	return &agentproto.ClusterResponse{On: told.On, NotesAtMs: told.NotesAt}, nil
}

func (s *Service) question(w http.ResponseWriter, r *http.Request) (org, host string, in *agentproto.ActionPoll, err error) {
	ctx := r.Context()
	k, err := s.authenticate(ctx, secret(r.Header.Get("Authorization")), realip.Of(r, s.trusted))
	if err != nil {
		return "", "", nil, err
	}
	if !k.agent {
		return "", "", nil, ErrNotAgent
	}
	host = r.Header.Get(agentproto.HeaderHost)
	place, err := s.hosts.Find(ctx, k.org, host)
	if err == nil && place.Key != k.id {
		err = hosts.ErrUnknown
	}
	if err != nil {
		return "", "", nil, err
	}
	raw, err := readBody(w, r)
	if err != nil {
		return "", "", nil, err
	}
	in = &agentproto.ActionPoll{}
	if len(raw) > maxQuestion || proto.Unmarshal(raw, in) != nil {
		return "", "", nil, errUnreadable
	}
	return k.org, host, in, nil
}

func (s *Service) report(w http.ResponseWriter, r *http.Request) (place hosts.Place, targets []*agentproto.ScrapeTarget, checks []*agentproto.CheckTarget, soon bool, warnings []string, err error) {
	ctx := r.Context()
	k, err := s.authenticate(ctx, secret(r.Header.Get("Authorization")), realip.Of(r, s.trusted))
	if err != nil {
		return place, nil, nil, false, nil, err
	}
	if !k.agent {
		return place, nil, nil, false, nil, ErrNotAgent
	}
	release, err := s.slot(ctx)
	if err != nil {
		return place, nil, nil, false, nil, err
	}
	defer release()
	raw, err := readBody(w, r)
	if errors.Is(err, errTooLarge) {
		return place, nil, nil, false, nil, err
	}
	var in agentproto.Report
	if len(raw) > maxReport || errors.Is(checkProto(raw, reportShape, minParts), errTooLarge) {
		return place, nil, nil, false, nil, errTooLarge
	}
	if err != nil || proto.Unmarshal(raw, &in) != nil {
		return place, nil, nil, false, nil, errUnreadable
	}
	place, warnings, err = s.hosts.Report(ctx, hosts.Sender{Org: k.org, KeyID: k.id, Project: k.project, CreatedAt: k.created}, &in)
	if err != nil {
		return place, nil, nil, false, nil, err
	}
	s.remember(hostKey{k.org, in.GetHostId()}, place)
	if s.checks != nil {
		if checks, err = s.checks.Report(ctx, k.org, &in); err != nil {
			return place, nil, nil, false, nil, err
		}
	}
	targets, soon, more, err := s.hostTargets(ctx, k, place, &in)
	return place, targets, checks, soon || place.Logs.New(&in), append(warnings, more...), err
}
