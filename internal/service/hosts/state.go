package hosts

import (
	"context"
	"errors"
	"time"

	"github.com/prometheus/prometheus/model/labels"

	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	checkEvery = 5 * time.Second
	// The metric host_up has the same interval as the metrics of agents.
	upEvery    = 15 * time.Second
	cleanEvery = time.Hour

	// MetricUp is written by the hub: a silent agent cannot say that it is silent.
	MetricUp = "host_up"
)

// Run decides who is online, writes host_up and forgets old events.
func (s *Service) Run(ctx context.Context) error {
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	var up, clean time.Time
	for {
		now := s.Now()
		write := now.Sub(up) >= upEvery
		if write {
			up = now
		}
		if err := s.Check(ctx, write); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "states of hosts are not updated", "error", err)
		}
		if now.Sub(clean) >= cleanEvery {
			clean = now
			if err := s.clean(ctx); err != nil && ctx.Err() == nil {
				s.Log.ErrorContext(ctx, "old events are not deleted", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

func (s *Service) clean(ctx context.Context) error {
	old := s.Now().Add(-history).UnixMilli()
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		return errors.Join(q.DeleteOldContainerEvents(ctx, old), q.DeleteOldContainers(ctx, &old), q.DeleteOldClusterEvents(ctx, old))
	})
}

// Check looks at all hosts once. With up it also writes host_up.
func (s *Service) Check(ctx context.Context, up bool) error {
	rows, err := s.Store.Read().ListAllHosts(ctx)
	if err != nil {
		return err
	}
	clusters, err := s.Store.Read().ListAllClusters(ctx)
	if err != nil {
		return err
	}
	names := map[[2]string]string{} // of clusters of Kubernetes: all metrics of their nodes have them
	for _, c := range clusters {
		if c.Kind == agentproto.ClusterKubernetes {
			names[[2]string{c.OrgID, c.ID}] = c.Name
		}
	}
	now := s.Now()
	series := map[manager.Key][]metrics.Series{}
	var errs []error
	for _, r := range rows {
		h := r.Host
		last := time.UnixMilli(h.LastReportAt)
		if h.Online && last.Before(s.started) {
			last = s.started // the hub was away itself, agents need time to come back
		}
		online := now.Sub(last) < silence
		if !online && s.gone(h) {
			errs = append(errs, s.archive(ctx, h))
			continue
		}
		if online != h.Online && !online { // it comes back only with a report
			errs = append(errs, s.Store.Tx(ctx, func(q *db.Queries) error {
				return q.SetHostOnline(ctx, db.SetHostOnlineParams{Online: false, StatusSince: h.LastReportAt, OrgID: h.OrgID, ID: h.ID})
			}))
			s.publish(live.Hosts, h.OrgID, h.ProjectID)
			s.publish(live.Containers, h.OrgID, h.ProjectID)
		}
		if up {
			k := manager.Key{Org: h.OrgID, Store: manager.Unbound}
			if r.StoreID != nil {
				k.Store = *r.StoreID
			}
			series[k] = append(series[k], upSeries(h, online && h.Online, names[[2]string{h.OrgID, textOf(h.ClusterID)}], now))
		}
	}
	for k, list := range series {
		if err := s.write(ctx, k, list); err != nil && !errors.Is(err, manager.ErrUnknown) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func upSeries(h db.Host, online bool, cluster string, now time.Time) metrics.Series {
	ls := []labels.Label{{Name: "__name__", Value: MetricUp}, {Name: metrics.HostLabel, Value: h.Name}}
	for name, v := range map[string]string{"os": h.Os, "arch": h.Arch, labelCluster: cluster} {
		if v != "" {
			ls = append(ls, labels.Label{Name: name, Value: v})
		}
	}
	if h.ProjectID != nil {
		ls = append(ls, labels.Label{Name: metrics.ProjectLabel, Value: *h.ProjectID})
	}
	v := 0.0
	if online {
		v = 1
	}
	return metrics.Series{Labels: labels.New(ls...), Points: []metrics.Point{{T: now.UnixMilli(), V: v}}}
}

func (s *Service) write(ctx context.Context, k manager.Key, list []metrics.Series) error {
	ref, err := s.Stores.Write(ctx, k)
	if err != nil {
		return err
	}
	defer ref.Release()
	_, err = ref.Append(ctx, list)
	return err
}

func (s *Service) publish(topic, org string, project *string) {
	e := live.Event{Topic: topic}
	if project != nil {
		e.Project = *project
	}
	s.bus.Publish(org, e)
}
