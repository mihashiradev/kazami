package hosts

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/prometheus/model/labels"

	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/logs"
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
	maxClusterVolumes  = 1000
	maxClusterNotes    = 500
	maxNoteText        = 1000
	maxPerService      = 500
	maxClusterText     = 300
	// tellShort is how long a service has to lack containers to be an event.
	tellShort = time.Minute
	// tellFull is how long it has to be well again to be one.
	tellFull = 45 * time.Second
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
	eventNodePause   = "node_pause"
	eventNodeActive  = "node_active"
	eventAdded       = "service_added"
	eventRemoved     = "service_removed"
	eventShort       = "service_short"
	eventStuck       = "service_stuck"
	eventFull        = "service_full"
	eventUpdated     = "service_updated"
	eventRollback    = "service_rollback"
	eventLeader      = "leader"
)

// memberOf puts what a host tells about its cluster into its row, and tells the agent what the hub
// wants to know. A host without an answer about clusters keeps what is known: its agent has just started.
//
// A node of Kubernetes tells it always, also while clusters are turned off: the names of its services and
// metrics have the cluster in them, and they must not change with a switch. label is the name of its cluster.
func (s *Service) memberOf(ctx context.Context, q *db.Queries, org string, row *db.PutHostParams, old *db.Host, in *agentproto.Member) (conf *agentproto.ClusterConfig, label string, err error) {
	if old != nil {
		row.NodeID, row.NodeCluster, row.ClusterID, row.LeftClusterAt = old.NodeID, old.NodeCluster, old.ClusterID, old.LeftClusterAt
	}
	if in.GetKind() == agentproto.ClusterKubernetes && in.GetClusterId() != "" && in.GetNodeId() != "" {
		label, err = s.nodeOf(ctx, q, org, row, in)
		return nil, label, err
	}
	if in == nil && row.ClusterID != nil {
		c, err := q.GetCluster(ctx, db.GetClusterParams{OrgID: org, ID: *row.ClusterID})
		if err != nil && !meta.NotFound(err) {
			return nil, "", err
		}
		if c.Kind == agentproto.ClusterKubernetes {
			return nil, c.Name, nil
		}
	}
	if !s.Clusters.On() {
		return nil, "", nil
	}
	conf = &agentproto.ClusterConfig{On: true}
	if in == nil {
		return conf, "", nil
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
		return conf, "", nil
	}
	row.NodeCluster = clip(in.GetClusterId(), idMax)
	c, err := q.FindCluster(ctx, db.FindClusterParams{OrgID: org, Kind: in.GetKind(), Uid: row.NodeCluster})
	if err != nil && !meta.NotFound(err) {
		return nil, "", err
	}
	conf.Speak = err != nil || c.Speaker == row.ID || s.Now().Sub(time.UnixMilli(c.ReportedAt)) > speakerSilence
	return conf, "", nil
}

// nodeOf puts a node into its cluster of Kubernetes and makes the cluster if this is its first node.
func (s *Service) nodeOf(ctx context.Context, q *db.Queries, org string, row *db.PutHostParams, in *agentproto.Member) (label string, err error) {
	uid := clip(in.GetClusterId(), idMax)
	row.NodeID, row.NodeCluster = clip(in.GetNodeId(), maxText), uid
	c, err := q.FindCluster(ctx, db.FindClusterParams{OrgID: org, Kind: agentproto.ClusterKubernetes, Uid: uid})
	if meta.NotFound(err) {
		c, err = s.newCluster(ctx, q, db.Cluster{OrgID: org, Kind: agentproto.ClusterKubernetes, Uid: uid, ProjectID: row.ProjectID, Problem: clusterNoAgent, State: "{}"}, in.GetClusterName())
	}
	if errors.Is(err, errManyClusters) {
		row.ClusterID, row.LeftClusterAt = nil, nil
		return "", nil
	}
	if err != nil {
		return "", err
	}
	row.ClusterID, row.LeftClusterAt = &c.ID, nil
	return c.Name, nil
}

var errManyClusters = errors.New("too many clusters")

// newCluster adds a cluster with a free name.
func (s *Service) newCluster(ctx context.Context, q *db.Queries, c db.Cluster, name string) (db.Cluster, error) {
	all, err := q.ListClusters(ctx, c.OrgID)
	if err != nil {
		return c, err
	}
	if len(all) >= maxClusters {
		return c, errManyClusters
	}
	now := s.Now().UnixMilli()
	name = clip(strings.Join(strings.Fields(name), " "), clusterNameMax-4) // there may be a number after it
	c.ID, c.Name, c.CreatedAt, c.ReportedAt = id.New(), freeClusterName(all, cmp.Or(name, c.Kind)), now, now
	return c, q.CreateCluster(ctx, db.CreateClusterParams(c))
}

func stateFrom(r *agentproto.ClusterReport) clusterState {
	st := clusterState{Nodes: []stateNode{}, Services: []stateService{}}
	text := func(v string) string { return clip(v, maxClusterText) }
	for _, n := range r.GetNodes()[:min(len(r.GetNodes()), maxClusterNodes)] {
		one := stateNode{
			ID: clip(n.GetId(), maxText), Name: cmp.Or(text(n.GetName()), clip(n.GetId(), 12)), Manager: n.GetManager(), Leader: n.GetLeader(), State: agentproto.NodeDown, Availability: agentproto.NodeActive,
			IP: clip(n.GetAddress(), maxTag), Version: clip(n.GetVersion(), maxTag), Cores: n.GetCores(), Memory: number(n.GetMemoryBytes()), Tasks: int(n.GetTasks()),
		}
		if one.Pressure = slices.Clone(n.GetPressure()); len(one.Pressure) > 0 {
			one.Pressure = slices.DeleteFunc(one.Pressure, func(p string) bool { return !slices.Contains(pressures, p) })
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
			ID: clip(v.GetId(), maxClusterText), Kind: clip(v.GetKind(), maxTag), Stack: text(v.GetStack()), Name: text(v.GetName()), Mode: v.GetMode(), Image: text(v.GetImage()), Running: int(v.GetRunning()), Desired: int(v.GetDesired()),
			Update: clip(v.GetUpdate(), maxTag), Volumes: cut(v.GetVolumes(), maxClusterText), Nodes: cut(v.GetNodes(), maxText), Failures: int(v.GetFailures()),
			Reason: clip(v.GetTrouble().GetReason(), maxTag), Detail: text(v.GetTrouble().GetDetail()),
		}
		if !slices.Contains(modes, one.Mode) {
			one.Mode = agentproto.ModeReplicated
		}
		if j := v.GetJob(); j != nil {
			one.Job = &stateJob{clip(j.GetSchedule(), maxTag), j.GetSuspended(), j.GetStartedAtMs(), j.GetSucceededAtMs(), j.GetFailed()}
		}
		if !slices.Contains(reasons, one.Reason) && one.Reason != "" {
			one.Reason = agentproto.TroubleOther
		}
		st.Services = append(st.Services, one)
	}
	for _, v := range r.GetVolumes()[:min(len(r.GetVolumes()), maxClusterVolumes)] {
		one := stateVolume{Stack: text(v.GetStack()), Name: text(v.GetName()), State: v.GetState(), Capacity: number(v.GetCapacityBytes()), Class: text(v.GetClass()), Services: cut(v.GetServices(), maxClusterText)}
		if one.State != agentproto.VolumeBound && one.State != agentproto.VolumeLost {
			one.State = agentproto.VolumePending
		}
		st.Volumes = append(st.Volumes, one)
	}
	st.Denied = cut(r.GetDenied()[:min(len(r.GetDenied()), maxTags)], maxTag)
	return st
}

var (
	modes     = []string{agentproto.ModeReplicated, agentproto.ModeGlobal, agentproto.ModeJob, agentproto.ModeCron}
	pressures = []string{agentproto.PressureMemory, agentproto.PressureDisk, agentproto.PressurePIDs}
)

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
			switch n.Availability {
			case agentproto.NodeDrain:
				add(eventNodeDrain, n.Name, "")
			case agentproto.NodePause:
				add(eventNodePause, n.Name, "")
			default:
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
		switch {
		case v.ill():
			v.Since = at
			if known && was.Since > 0 {
				v.Since, v.Told = was.Since, was.Told
			}
			if !v.Told && at-v.Since >= tellShort.Milliseconds() {
				v.Told = true
				kind := eventShort
				if v.stuck() {
					kind = eventStuck
				}
				add(kind, v.full(), v.Reason)
			}
		case known && was.Told && v.Desired > 0:
			if v.Well = cmp.Or(was.Well, at); at-v.Well >= tellFull.Milliseconds() {
				v.Well = 0
				add(eventFull, v.full(), "")
			} else {
				v.Since, v.Told = was.Since, true
			}
		}
		switch {
		case v.Mode == agentproto.ModeJob: // they come and go
		case !known:
			add(eventAdded, v.full(), v.Image)
		case v.Update == "rollback" && was.Update != "rollback":
			add(eventRollback, v.full(), v.Image)
		case was.Image != v.Image:
			add(eventUpdated, v.full(), v.Image)
		}
	}
	for _, v := range services {
		if v.Mode != agentproto.ModeJob {
			add(eventRemoved, v.full(), "")
		}
	}
	return out
}

// Told is what the hub answers to the agent that tells about a cluster.
type Told struct {
	On bool
	// NotesAt is the time of the newest warning that the hub had before this report.
	NotesAt int64
	// Notes are its new warnings as lines of a log. Whoever writes them tells it with Noted.
	Notes   []logs.Row
	ID      string // of the cluster
	Project string // empty if there is none
	Store   manager.Key
}

// ReportCluster takes the state of a cluster. In Swarm one of the managers tells it: the hub listens to one of
// them, others are silent as soon as they learn it. In Kubernetes it is an agent that belongs to no host.
func (s *Service) ReportCluster(ctx context.Context, from Sender, hostID string, r *agentproto.ClusterReport) (Told, error) {
	kube := r.GetKind() == agentproto.ClusterKubernetes
	if !kube && r.GetKind() != agentproto.ClusterSwarm || r.GetId() == "" {
		return Told{}, ErrReport
	}
	if !s.Clusters.On() {
		return Told{}, nil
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
		clear(hosts)
		uid := clip(r.GetId(), idMax)
		var project *string
		var err error
		if kube {
			project, store, err = projectOf(ctx, q, from, r.GetProjectHint())
			hostID = ""
		} else {
			project, store, err = speakerOf(ctx, q, from, hostID, uid)
		}
		if err != nil {
			return err
		}
		c, err = q.FindCluster(ctx, db.FindClusterParams{OrgID: from.Org, Kind: r.GetKind(), Uid: uid})
		fresh := meta.NotFound(err)
		if err != nil && !fresh {
			return err
		}
		live := !fresh && c.Problem != clusterNoAgent && now.Sub(time.UnixMilli(c.ReportedAt)) <= speakerSilence
		switch {
		case live && kube && from.Project != "" && textOf(c.ProjectID) != from.Project:
			return ErrTaken
		case live && c.Speaker != hostID:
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
		if fresh {
			c, err = s.newCluster(ctx, q, db.Cluster{OrgID: from.Org, Kind: r.GetKind(), Uid: uid, ProjectID: project, State: "{}"}, r.GetName())
			if errors.Is(err, errManyClusters) {
				taken = false
				return nil
			}
			if err != nil {
				return err
			}
		}
		var events []db.AddClusterEventParams
		if problem == "" {
			events = happened(&old, &st, now.UnixMilli())
			if len(old.Nodes) == 0 {
				events = nil // everything is new
			}
		}
		raw, err := json.Marshal(st)
		if err != nil {
			return err
		}
		c.ProjectID, c.Speaker, c.Version, c.Problem, c.State, c.ReportedAt = project, hostID, cmp.Or(clip(r.GetVersion(), maxTag), c.Version), problem, string(raw), now.UnixMilli()
		if err := q.PutClusterState(ctx, db.PutClusterStateParams{ProjectID: c.ProjectID, Speaker: c.Speaker, Version: c.Version, Problem: c.Problem, State: c.State, ReportedAt: c.ReportedAt, NotesAt: c.NotesAt, OrgID: c.OrgID, ID: c.ID}); err != nil {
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
		return Told{On: true}, err
	}
	k := manager.Key{Org: c.OrgID, Store: manager.Unbound}
	if store != nil {
		k.Store = *store
	}
	if c.Problem == "" {
		if err := s.write(ctx, k, clusterSeries(c, st, hosts, now)); err != nil && !errors.Is(err, manager.ErrUnknown) {
			return Told{}, err
		}
	}
	for _, h := range renamed {
		s.publish(live.Hosts, c.OrgID, h.ProjectID)
	}
	s.publish(live.Clusters, c.OrgID, c.ProjectID)
	return Told{On: true, NotesAt: c.NotesAt, Notes: linesOf(c, r.GetNotes()), ID: c.ID, Project: textOf(c.ProjectID), Store: k}, nil
}

// speakerOf checks that a host may tell about a cluster of Swarm, and returns its project with the store.
func speakerOf(ctx context.Context, q *db.Queries, from Sender, hostID, uid string) (project, store *string, err error) {
	h, err := q.GetHost(ctx, db.GetHostParams{OrgID: from.Org, ID: hostID})
	if meta.NotFound(err) || err == nil && (h.Host.RemovedAt != nil || textOf(h.Host.IngestKeyID) != from.KeyID || h.Host.NodeCluster != uid) {
		return nil, nil, ErrUnknown // the report of the host decides
	}
	return h.Host.ProjectID, h.StoreID, err
}

// projectOf finds where the data of a key goes, if it belongs to no host.
func projectOf(ctx context.Context, q *db.Queries, from Sender, hint string) (project, store *string, err error) {
	want := cmp.Or(from.Project, clip(hint, nameMax))
	if want == "" {
		return nil, nil, nil
	}
	p, err := q.GetProject(ctx, db.GetProjectParams{OrgID: from.Org, ID: want})
	if meta.NotFound(err) {
		return nil, nil, nil
	}
	return &p.ID, &p.StoreID, err
}

// linesOf makes lines of a log of the warnings of a cluster.
func linesOf(c db.Cluster, notes []*agentproto.ClusterNote) (out []logs.Row) {
	for i, n := range notes[:min(len(notes), maxClusterNotes)] {
		text := clip(n.GetReason(), maxTag) + ": " + clip(n.GetMessage(), maxNoteText)
		row := logs.Row{Source: logs.Source{Type: logs.Cluster, Name: c.Name}, Number: i, Time: time.UnixMilli(n.GetAtMs()), Level: "warn", Message: text}
		count := ""
		if n.GetCount() > 1 {
			count = strconv.Itoa(int(n.GetCount()))
		}
		for _, a := range []logs.Attr{
			{Name: "namespace", Value: n.GetStack()}, {Name: "service", Value: n.GetService()}, {Name: "pod", Value: n.GetPod()}, {Name: "object", Value: n.GetObject()},
			{Name: "node", Value: n.GetNode()}, {Name: "reason", Value: n.GetReason()}, {Name: "count", Value: count},
		} {
			if a.Value = clip(a.Value, maxClusterText); a.Value != "" {
				row.Shared = append(row.Shared, a)
			}
		}
		out = append(out, row)
	}
	return out
}

// Noted remembers which warnings of a cluster are among the logs.
func (s *Service) Noted(ctx context.Context, org, id string, at time.Time) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.SetClusterNotes(ctx, db.SetClusterNotesParams{NotesAt: at.UnixMilli(), OrgID: org, ID: id})
	})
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
		// Nodes of two clusters of Kubernetes may have the same names. A worker of Swarm does not know its cluster.
		mine, inside := textOf(h.ClusterID) == c.ID, nodes[h.NodeID] && (h.NodeCluster == "" || h.NodeCluster == c.Uid)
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
		who := []string{"namespace", v.Stack, metrics.ServiceLabel, v.Name}
		if v.Mode == agentproto.ModeJob || v.Mode == agentproto.ModeCron {
			if v.Job != nil {
				add("job_failed", flag(v.Job.Failed && !v.Job.Suspended), who...)
			}
			continue
		}
		add("service_replicas_desired", float64(v.Desired), who...)
		add("service_replicas_running", float64(v.Running), who...)
		add("service_failures", float64(v.Failures), who...)
		for name, reason := range map[string]string{"service_waiting": agentproto.TroubleNoPlace, "service_image_errors": agentproto.TroubleImage} {
			n := 0
			if v.short() && v.Reason == reason {
				n = v.Desired - v.Running
			}
			add(name, float64(n), who...)
		}
		add("service_update_stuck", flag(v.stuck()), who...)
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
