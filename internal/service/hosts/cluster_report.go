package hosts

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/prometheus/prometheus/model/labels"

	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	labelCluster = "cluster"

	maxClusters        = 50
	maxClusterNodes    = 500
	maxClusterServices = 2000
	maxPerService      = 500
	maxClusterText     = 300
	// tellShort is how long a service has to lack containers to be an event.
	tellShort = time.Minute
	// leaves is how long the silence of a host that has left its cluster alarms nobody.
	leaves = 24 * time.Hour
)

// Kinds of ClusterEvent.
const (
	eventNodeDown    = "node_down"
	eventNodeReady   = "node_ready"
	eventNodeAdded   = "node_added"
	eventNodeRemoved = "node_removed"
	eventNodeDrain   = "node_drain"
	eventNodeActive  = "node_active"
	eventAdded       = "service_added"
	eventRemoved     = "service_removed"
	eventShort       = "service_short"
	eventFull        = "service_full"
	eventUpdated     = "service_updated"
	eventRollback    = "service_rollback"
	eventLeader      = "leader"
)

// memberOf puts what a host tells about its cluster into its row, and tells the agent what the hub
// wants to know. A host without an answer about clusters keeps what is known: its agent has just started.
func (s *Service) memberOf(ctx context.Context, q *db.Queries, org string, row *db.PutHostParams, old *db.Host, in *agentproto.Member) (*agentproto.ClusterConfig, error) {
	if !s.Clusters.On() {
		return nil, nil
	}
	conf := &agentproto.ClusterConfig{On: true}
	if old != nil {
		row.NodeID, row.NodeCluster, row.ClusterID, row.LeftClusterAt = old.NodeID, old.NodeCluster, old.ClusterID, old.LeftClusterAt
	}
	if in == nil {
		return conf, nil
	}
	node := clip(in.GetNodeId(), idMax)
	if in.GetKind() != agentproto.ClusterSwarm {
		node = ""
	}
	if node == "" && row.ClusterID != nil && row.LeftClusterAt == nil {
		row.LeftClusterAt = new(s.Now().UnixMilli())
	}
	if node != row.NodeID && node != "" { // it is in another cluster now
		row.ClusterID, row.LeftClusterAt = nil, nil
	}
	row.NodeID, row.NodeCluster = node, ""
	if node == "" || in.GetClusterId() == "" {
		return conf, nil
	}
	row.NodeCluster = clip(in.GetClusterId(), idMax)
	c, err := q.FindCluster(ctx, db.FindClusterParams{OrgID: org, Kind: in.GetKind(), Uid: row.NodeCluster})
	if err != nil && !meta.NotFound(err) {
		return nil, err
	}
	conf.Speak = err != nil || c.Speaker == row.ID || s.Now().Sub(time.UnixMilli(c.ReportedAt)) > speakerSilence
	return conf, nil
}

func stateFrom(r *agentproto.ClusterReport) clusterState {
	st := clusterState{Nodes: []stateNode{}, Services: []stateService{}}
	text := func(v string) string { return clip(v, maxClusterText) }
	for _, n := range r.GetNodes()[:min(len(r.GetNodes()), maxClusterNodes)] {
		one := stateNode{
			ID: clip(n.GetId(), idMax), Name: cmp.Or(text(n.GetName()), clip(n.GetId(), 12)), Manager: n.GetManager(), Leader: n.GetLeader(), State: agentproto.NodeDown, Availability: agentproto.NodeActive,
			IP: clip(n.GetAddress(), maxTag), Version: clip(n.GetVersion(), maxTag), Cores: n.GetCores(), Memory: number(n.GetMemoryBytes()), Tasks: int(n.GetTasks()),
		}
		if n.GetState() == agentproto.NodeReady {
			one.State = agentproto.NodeReady
		}
		if a := n.GetAvailability(); a == agentproto.NodeDrain || a == agentproto.NodePause {
			one.Availability = a
		}
		st.Nodes = append(st.Nodes, one)
	}
	cut := func(list []string, n int) (out []string) {
		for _, v := range list[:min(len(list), maxPerService)] {
			out = append(out, clip(v, n))
		}
		return out
	}
	for _, v := range r.GetServices()[:min(len(r.GetServices()), maxClusterServices)] {
		one := stateService{
			ID: clip(v.GetId(), idMax), Stack: text(v.GetStack()), Name: text(v.GetName()), Mode: v.GetMode(), Image: text(v.GetImage()), Running: int(v.GetRunning()), Desired: int(v.GetDesired()),
			Update: clip(v.GetUpdate(), maxTag), Volumes: cut(v.GetVolumes(), maxClusterText), Nodes: cut(v.GetNodes(), idMax), Failures: int(v.GetFailures()),
			Reason: clip(v.GetTrouble().GetReason(), maxTag), Detail: text(v.GetTrouble().GetDetail()),
		}
		if one.Mode != "global" && one.Mode != "job" {
			one.Mode = "replicated"
		}
		if !slices.Contains(reasons, one.Reason) && one.Reason != "" {
			one.Reason = agentproto.TroubleOther
		}
		st.Services = append(st.Services, one)
	}
	return st
}

var reasons = []string{
	agentproto.TroubleNoPlace, agentproto.TroubleImage, agentproto.TroubleExit, agentproto.TroubleStart, agentproto.TroubleHealth, agentproto.TroubleNode, agentproto.TroubleStarting, agentproto.TroubleOther,
}

// happened compares two states of a cluster. It also carries over since when services lack containers.
func happened(old, now *clusterState, at int64) (out []db.AddClusterEventParams) {
	add := func(kind, subject, detail string) {
		out = append(out, db.AddClusterEventParams{At: at, Kind: kind, Subject: subject, Detail: detail})
	}
	nodes := map[string]stateNode{}
	leader := ""
	for _, n := range old.Nodes {
		nodes[n.ID] = n
		if n.Leader {
			leader = n.ID
		}
	}
	for _, n := range now.Nodes {
		was, known := nodes[n.ID]
		delete(nodes, n.ID)
		switch {
		case !known:
			add(eventNodeAdded, n.Name, "")
		case was.State != n.State && n.State == agentproto.NodeReady:
			add(eventNodeReady, n.Name, "")
		case was.State != n.State:
			add(eventNodeDown, n.Name, "")
		}
		if known && was.Availability != n.Availability {
			if n.Availability == agentproto.NodeDrain {
				add(eventNodeDrain, n.Name, "")
			} else if was.Availability == agentproto.NodeDrain {
				add(eventNodeActive, n.Name, "")
			}
		}
		if n.Leader && leader != "" && leader != n.ID {
			add(eventLeader, n.Name, "")
		}
	}
	for _, n := range nodes {
		add(eventNodeRemoved, n.Name, "")
	}
	services := map[string]stateService{}
	for _, v := range old.Services {
		services[v.ID] = v
	}
	for i := range now.Services {
		v := &now.Services[i]
		was, known := services[v.ID]
		delete(services, v.ID)
		if v.short() {
			v.Since = at
			if known && was.Since > 0 {
				v.Since, v.Told = was.Since, was.Told
			}
			if !v.Told && at-v.Since >= tellShort.Milliseconds() {
				v.Told = true
				add(eventShort, v.full(), v.Reason)
			}
		} else if known && was.Told && v.Desired > 0 {
			add(eventFull, v.full(), "")
		}
		switch {
		case !known:
			add(eventAdded, v.full(), v.Image)
		case v.Update == "rollback" && was.Update != "rollback":
			add(eventRollback, v.full(), v.Image)
		case was.Image != v.Image:
			add(eventUpdated, v.full(), v.Image)
		}
	}
	for _, v := range services {
		add(eventRemoved, v.full(), "")
	}
	return out
}

// ReportCluster takes the state of a cluster from one of its managers. The hub listens to one of them,
// others are silent as soon as they learn it.
func (s *Service) ReportCluster(ctx context.Context, from Sender, hostID string, r *agentproto.ClusterReport) error {
	if !s.Clusters.On() {
		return nil
	}
	if r.GetKind() != agentproto.ClusterSwarm || r.GetId() == "" {
		return ErrReport
	}
	now := s.Now()
	var c db.Cluster
	var st clusterState
	var store *string
	hosts := map[string]string{} // names by nodes
	taken := false
	var renamed []db.Host
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		taken, renamed = false, nil
		h, err := q.GetHost(ctx, db.GetHostParams{OrgID: from.Org, ID: hostID})
		if meta.NotFound(err) || err == nil && (h.Host.RemovedAt != nil || textOf(h.Host.IngestKeyID) != from.KeyID || h.Host.NodeCluster != clip(r.GetId(), idMax)) {
			return ErrUnknown // the report of the host decides
		}
		if err != nil {
			return err
		}
		store = h.StoreID
		c, err = q.FindCluster(ctx, db.FindClusterParams{OrgID: from.Org, Kind: r.GetKind(), Uid: h.Host.NodeCluster})
		fresh := meta.NotFound(err)
		if err != nil && !fresh {
			return err
		}
		if !fresh && c.Speaker != hostID && now.Sub(time.UnixMilli(c.ReportedAt)) <= speakerSilence {
			return nil
		}
		taken = true
		var old clusterState
		if !fresh {
			if old, err = stateOfCluster(c.State); err != nil {
				return err
			}
		}
		st = stateFrom(r)
		problem := ""
		if r.GetProblem() != "" {
			problem, st = clusterNoLeader, old // what works is not known now, but it was not stopped
		}
		if fresh && problem != "" {
			taken = false
			return nil
		}
		var events []db.AddClusterEventParams
		if problem == "" {
			events = happened(&old, &st, now.UnixMilli())
		}
		raw, err := json.Marshal(st)
		if err != nil {
			return err
		}
		if fresh {
			all, err := q.ListClusters(ctx, from.Org)
			if err != nil {
				return err
			}
			if len(all) >= maxClusters {
				taken = false
				return nil
			}
			c = db.Cluster{OrgID: from.Org, ID: id.New(), Kind: r.GetKind(), Uid: h.Host.NodeCluster, Name: freeClusterName(all, r.GetKind()), CreatedAt: now.UnixMilli()}
			events = nil // everything is new
		}
		c.ProjectID, c.Speaker, c.Version, c.Problem, c.State, c.ReportedAt = h.Host.ProjectID, hostID, cmp.Or(clip(r.GetVersion(), maxTag), c.Version), problem, string(raw), now.UnixMilli()
		if fresh {
			err = q.CreateCluster(ctx, db.CreateClusterParams(c))
		} else {
			err = q.PutClusterState(ctx, db.PutClusterStateParams{ProjectID: c.ProjectID, Speaker: c.Speaker, Version: c.Version, Problem: c.Problem, State: c.State, ReportedAt: c.ReportedAt, OrgID: c.OrgID, ID: c.ID})
		}
		if err != nil {
			return err
		}
		for _, e := range events {
			e.OrgID, e.ClusterID = c.OrgID, c.ID
			if err := q.AddClusterEvent(ctx, e); err != nil {
				return err
			}
		}
		if problem == "" {
			renamed, err = s.join(ctx, q, c, st, hosts)
		}
		return err
	}); err != nil || !taken {
		return err
	}
	k := manager.Key{Org: c.OrgID, Store: manager.Unbound}
	if store != nil {
		k.Store = *store
	}
	if c.Problem == "" {
		if err := s.write(ctx, k, clusterSeries(c, st, hosts, now)); err != nil && !errors.Is(err, manager.ErrUnknown) {
			return err
		}
	}
	for _, h := range renamed {
		s.publish(live.Hosts, c.OrgID, h.ProjectID)
	}
	s.publish(live.Clusters, c.OrgID, c.ProjectID)
	return nil
}

func freeClusterName(all []db.Cluster, base string) string {
	for n := 1; ; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s-%d", base, n)
		}
		if !slices.ContainsFunc(all, func(c db.Cluster) bool { return c.Name == name }) {
			return name
		}
	}
}

// join links hosts to the nodes of a cluster. Who is not among the nodes any more has left it.
func (s *Service) join(ctx context.Context, q *db.Queries, c db.Cluster, st clusterState, names map[string]string) (changed []db.Host, err error) {
	rows, err := q.ListClusterHosts(ctx, db.ListClusterHostsParams{OrgID: c.OrgID, ClusterID: &c.ID})
	if err != nil {
		return nil, err
	}
	nodes := map[string]bool{}
	for _, n := range st.Nodes {
		nodes[n.ID] = true
	}
	for _, h := range rows {
		mine, inside := textOf(h.ClusterID) == c.ID, nodes[h.NodeID]
		if inside {
			names[h.NodeID] = h.Name
		}
		switch {
		case inside && (!mine || h.LeftClusterAt != nil):
			err = q.SetHostCluster(ctx, db.SetHostClusterParams{ClusterID: &c.ID, OrgID: c.OrgID, ID: h.ID})
		case !inside && mine && h.LeftClusterAt == nil:
			err = q.SetHostCluster(ctx, db.SetHostClusterParams{ClusterID: &c.ID, LeftClusterAt: new(s.Now().UnixMilli()), OrgID: c.OrgID, ID: h.ID})
		default:
			continue
		}
		if err != nil {
			return nil, err
		}
		changed = append(changed, h)
	}
	return changed, nil
}

// clusterSeries are the metrics of a cluster. Names of its containers are not there: there would be a
// new one after every update.
func clusterSeries(c db.Cluster, st clusterState, hosts map[string]string, now time.Time) (out []metrics.Series) {
	add := func(name string, v float64, pairs ...string) {
		ls := []labels.Label{{Name: "__name__", Value: "cluster_" + name}, {Name: labelCluster, Value: c.Name}}
		if c.ProjectID != nil {
			ls = append(ls, labels.Label{Name: metrics.ProjectLabel, Value: *c.ProjectID})
		}
		for i := 1; i < len(pairs); i += 2 {
			if pairs[i] != "" {
				ls = append(ls, labels.Label{Name: pairs[i-1], Value: pairs[i]})
			}
		}
		out = append(out, metrics.Series{Labels: labels.New(ls...), Points: []metrics.Point{{T: now.UnixMilli(), V: v}}})
	}
	flag := func(on bool) float64 {
		if on {
			return 1
		}
		return 0
	}
	for _, n := range st.Nodes {
		add("node_ready", flag(n.State == agentproto.NodeReady), "node", n.Name, metrics.HostLabel, hosts[n.ID])
	}
	for _, v := range st.Services {
		if v.Mode == "job" {
			continue
		}
		who := []string{"namespace", v.Stack, metrics.ServiceLabel, v.Name}
		add("service_replicas_desired", float64(v.Desired), who...)
		add("service_replicas_running", float64(v.Running), who...)
		add("service_failures", float64(v.Failures), who...)
		waiting := 0
		if v.short() && v.Reason == agentproto.TroubleNoPlace {
			waiting = v.Desired - v.Running
		}
		add("service_waiting", float64(waiting), who...)
	}
	return out
}

// gone reports whether a silent host was taken out of its cluster: this is not a trouble.
func (s *Service) gone(h db.Host) bool {
	return s.Clusters.On() && h.LeftClusterAt != nil && s.Now().Sub(time.UnixMilli(*h.LeftClusterAt)) < leaves
}

// archive takes such a host off the list. Its agent may bring it back with the same key.
func (s *Service) archive(ctx context.Context, h db.Host) error {
	now := s.Now().UnixMilli()
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.ArchiveHost(ctx, db.ArchiveHostParams{RemovedAt: &now, OrgID: h.OrgID, ID: h.ID})
	}); err != nil {
		return err
	}
	s.EndSeries(ctx, h.OrgID, h.ProjectID, metrics.HostLabel, h.Name)
	for _, topic := range []string{live.Hosts, live.Containers, live.Clusters} {
		s.publish(topic, h.OrgID, h.ProjectID)
	}
	return nil
}
