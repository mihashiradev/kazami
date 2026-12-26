package hosts

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	clusterNameMax = 60
	// speakerSilence is how long the host that tells about a cluster may be silent before another
	// manager is asked. It reports every 15 seconds.
	speakerSilence = time.Minute
	// clusterSilence is when what is known about a cluster is too old to be shown as the present.
	clusterSilence = 3 * time.Minute
	maxEventList   = 100
)

// States of a cluster besides ok, partial, down and silent of services.
const clusterNoLeader = agentproto.ClusterNoLeader

// Cluster is machines that work together: Docker Swarm.
type Cluster struct {
	ID         string           `json:"id"`
	Name       string           `json:"name" description:"The label cluster of its metrics"`
	Kind       string           `json:"kind" enum:"swarm"`
	Version    string           `json:"version"`
	Project    *string          `json:"project" description:"The project of the host that tells about the cluster"`
	State      string           `json:"state" enum:"ok,partial,down,silent" description:"partial: something does not work as it should; down: it cannot be managed now; silent: no fresh data"`
	Problem    string           `json:"problem" enum:",no_leader" description:"no_leader: most of the managers are away; nodes and services are as they were before"`
	Speaker    string           `json:"speaker" description:"The host whose agent tells about the cluster, empty if the caller may not see it"`
	ReportedAt time.Time        `json:"reportedAt"`
	Nodes      []ClusterNode    `json:"nodes"`
	Services   []ClusterService `json:"services"`
}

// ClusterNode is a machine of a cluster.
type ClusterNode struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Host         string  `json:"host" description:"The host with an agent on this machine, empty if there is none or the caller may not see it"`
	Role         string  `json:"role" enum:"manager,worker"`
	Leader       bool    `json:"leader"`
	State        string  `json:"state" enum:"ready,down"`
	Availability string  `json:"availability" enum:"active,pause,drain" description:"drain: containers were moved away for maintenance"`
	IP           string  `json:"ip"`
	Version      string  `json:"version"`
	Cores        float64 `json:"cores"`
	MemoryBytes  int64   `json:"memoryBytes"`
	Tasks        int     `json:"tasks" description:"Containers of the cluster that work there"`
}

// ClusterService is a service as its cluster sees it.
type ClusterService struct {
	ID       string          `json:"id" description:"Id of the service in /services"`
	Name     string          `json:"name"`
	Stack    string          `json:"stack"`
	Mode     string          `json:"mode" enum:"replicated,global,job"`
	Image    string          `json:"image"`
	Running  int             `json:"running"`
	Desired  int             `json:"desired" description:"How many containers have to work"`
	Updating bool            `json:"updating"`
	Volumes  []string        `json:"volumes"`
	Nodes    []string        `json:"nodes" description:"Names of the machines where it works"`
	Trouble  *ClusterTrouble `json:"trouble" description:"Why containers are missing, null if they are not"`
	Failures int             `json:"failures" description:"Containers that ended with an error in the last 10 minutes"`
}

// ClusterTrouble is why a service has too few containers.
type ClusterTrouble struct {
	Reason string     `json:"reason" enum:"no_place,image,exit,start,health,node,starting,other"`
	Detail string     `json:"detail" description:"In the words of the cluster"`
	Count  int        `json:"count" description:"How many containers are missing"`
	Since  *time.Time `json:"since"`
}

// Clusters are clusters that the caller may see.
type Clusters struct {
	Items []Cluster `json:"items"`
	Lost  []string  `json:"lost" description:"Hosts that belong to a cluster nobody tells about: there is no agent on its managers"`
}

// clusterState is what is kept about a cluster.
type clusterState struct {
	Nodes    []stateNode    `json:"nodes"`
	Services []stateService `json:"services"`
}

type stateNode struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Manager      bool    `json:"manager,omitempty"`
	Leader       bool    `json:"leader,omitempty"`
	State        string  `json:"state"`
	Availability string  `json:"availability"`
	IP           string  `json:"ip,omitempty"`
	Version      string  `json:"version,omitempty"`
	Cores        float64 `json:"cores,omitempty"`
	Memory       int64   `json:"memory,omitempty"`
	Tasks        int     `json:"tasks,omitempty"`
}

type stateService struct {
	ID       string   `json:"id"`
	Stack    string   `json:"stack,omitempty"`
	Name     string   `json:"name"`
	Mode     string   `json:"mode"`
	Image    string   `json:"image"`
	Running  int      `json:"running"`
	Desired  int      `json:"desired"`
	Update   string   `json:"update,omitempty"`
	Volumes  []string `json:"volumes,omitempty"`
	Nodes    []string `json:"nodes,omitempty"` // ids
	Reason   string   `json:"reason,omitempty"`
	Detail   string   `json:"detail,omitempty"`
	Failures int      `json:"failures,omitempty"`
	// Since is when it began to lack containers, 0 if it does not.
	Since int64 `json:"since,omitempty"`
	// Told means that the event about it is written: a moment of an update is not worth it.
	Told bool `json:"told,omitempty"`
}

func (s stateService) short() bool { return s.Running < s.Desired }
func (s stateService) full() string {
	if s.Stack == "" {
		return s.Name
	}
	return s.Stack + "_" + s.Name
}

// group is the name of the service in the registry of containers.
func (s stateService) group() string { return agentproto.GroupOf(s.Name, s.Stack, s.Name) }

func stateOfCluster(raw string) (st clusterState, err error) {
	return st, json.Unmarshal([]byte(raw), &st)
}

func (s *Service) stale(c db.Cluster) bool {
	return s.Now().Sub(time.UnixMilli(c.ReportedAt)) > clusterSilence
}

// visibleClusters lists the clusters that the caller may see, with their states.
func (s *Service) visibleClusters(ctx context.Context, m *core.Membership) (rows []db.Cluster, states []clusterState, err error) {
	if !s.Clusters.On() {
		return nil, nil, nil
	}
	all, err := s.Store.Read().ListClusters(ctx, m.Org.ID)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range all {
		if !may(m, c.ProjectID, authz.Read) {
			continue
		}
		st, err := stateOfCluster(c.State)
		if err != nil {
			return nil, nil, err
		}
		rows, states = append(rows, c), append(states, st)
	}
	return rows, states, nil
}

// ClusterList returns the clusters that the caller may see.
func (s *Service) ClusterList(ctx context.Context, m *core.Membership) (Clusters, error) {
	out := Clusters{Items: []Cluster{}, Lost: []string{}}
	if !s.Clusters.On() {
		return out, clustersOff()
	}
	list, f, err := s.programs(ctx, m)
	if err != nil {
		return out, err
	}
	rows, states, err := s.visibleClusters(ctx, m)
	if err != nil {
		return out, err
	}
	for i, c := range rows {
		out.Items = append(out.Items, s.clusterOf(c, states[i], f, list))
	}
	for _, h := range f.hosts {
		if h.NodeID != "" && h.NodeCluster == "" && h.ClusterID == nil {
			out.Lost = append(out.Lost, h.Name)
		}
	}
	slices.Sort(out.Lost)
	return out, nil
}

func (s *Service) clusterOf(c db.Cluster, st clusterState, f *fleet, list []*Program) Cluster {
	out := Cluster{
		ID: c.ID, Name: c.Name, Kind: c.Kind, Version: c.Version, Project: c.ProjectID, Problem: c.Problem, ReportedAt: core.Millis(c.ReportedAt),
		State: StateOK, Nodes: []ClusterNode{}, Services: []ClusterService{}, Speaker: f.hosts[c.Speaker].Name,
	}
	hosts := map[string]string{}
	for _, h := range f.hosts {
		if h.NodeID != "" && textOf(h.ClusterID) == c.ID {
			hosts[h.NodeID] = h.Name
		}
	}
	names := map[string]string{}
	for _, n := range st.Nodes {
		names[n.ID] = n.Name
		one := ClusterNode{
			ID: n.ID, Name: n.Name, Host: hosts[n.ID], Role: "worker", Leader: n.Leader, State: n.State, Availability: n.Availability, IP: n.IP, Version: n.Version, Cores: n.Cores,
			MemoryBytes: n.Memory, Tasks: n.Tasks,
		}
		if n.Manager {
			one.Role = "manager"
		}
		if n.State != agentproto.NodeReady {
			out.State = StatePartial
		}
		out.Nodes = append(out.Nodes, one)
	}
	for _, v := range st.Services {
		one := ClusterService{
			ID: sharedID(c.ProjectID, v.group()), Name: v.Name, Stack: v.Stack, Mode: v.Mode, Image: v.Image, Running: v.Running, Desired: v.Desired, Updating: v.Update == "updating",
			Volumes: filled(v.Volumes), Nodes: []string{}, Failures: v.Failures,
		}
		if p := ofCluster(list, c.ID, v.group()); p != nil {
			one.ID = p.ID
		}
		for _, id := range v.Nodes {
			if names[id] != "" {
				one.Nodes = append(one.Nodes, names[id])
			}
		}
		if v.short() {
			out.State = StatePartial
			one.Trouble = &ClusterTrouble{Reason: cmp.Or(v.Reason, agentproto.TroubleStarting), Detail: v.Detail, Count: v.Desired - v.Running, Since: core.MillisPtr(&v.Since)}
		}
		out.Services = append(out.Services, one)
	}
	if c.Problem == clusterNoLeader {
		out.State = StateDown
	}
	if s.stale(c) {
		out.State = StateSilent
	}
	return out
}

func ofCluster(list []*Program, cluster, group string) *Program {
	i := slices.IndexFunc(list, func(p *Program) bool { return p.cluster == cluster && p.group == group })
	if i < 0 {
		return nil
	}
	return list[i]
}

// fromClusters tells services how many containers they need, and adds those that have none at all: no
// host can see them.
func (s *Service) fromClusters(ctx context.Context, m *core.Membership, f *fleet, list []*Program) ([]*Program, error) {
	rows, states, err := s.visibleClusters(ctx, m)
	if err != nil || len(rows) == 0 {
		return list, err
	}
	for i, c := range rows {
		for _, p := range list {
			if p.Swarm && p.cluster == "" && textOf(f.hosts[p.host].ClusterID) == c.ID {
				p.cluster = c.ID
			}
		}
		if s.stale(c) {
			continue
		}
		for _, v := range states[i].Services {
			p := ofCluster(list, c.ID, v.group())
			if p == nil {
				if v.Desired == 0 {
					continue // nobody wants it to work, and nobody has seen it
				}
				p = &Program{
					ID: sharedID(c.ProjectID, v.group()), Name: v.Name, Stack: v.Stack, Project: c.ProjectID, Origin: originContainer, Swarm: true, Images: []string{v.Image},
					group: v.group(), cluster: c.ID, keys: []string{sharedID(c.ProjectID, v.group())},
				}
				p.recognize(f)
				list = append(list, p)
			}
			if v.Desired == 0 {
				continue
			}
			p.Running, p.Total = min(v.Running, v.Desired), v.Desired
			switch {
			case v.Running == 0:
				p.State = StateDown
			case v.short() || p.State == StateDown:
				p.State = StatePartial
			}
		}
	}
	return list, nil
}

func clustersOff() error {
	return apperr.New(http.StatusConflict, "clusters_off", "clusters.err.off")
}

func (s *Service) cluster(ctx context.Context, q *db.Queries, m *core.Membership, id string, need authz.Level) (db.Cluster, error) {
	if !s.Clusters.On() {
		return db.Cluster{}, clustersOff()
	}
	c, err := q.GetCluster(ctx, db.GetClusterParams{OrgID: m.Org.ID, ID: id})
	if meta.NotFound(err) || err == nil && !may(m, c.ProjectID, authz.Read) {
		return c, apperr.NotFound()
	}
	if err == nil && !may(m, c.ProjectID, need) {
		err = forbidden(need)
	}
	return c, err
}

// ClusterEvent is something that has happened to a cluster.
type ClusterEvent struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind" enum:"node_down,node_ready,node_added,node_removed,node_drain,node_active,service_added,service_removed,service_short,service_full,service_updated,service_rollback,leader"`
	Subject string    `json:"subject" description:"Name of the machine or of the service"`
	Detail  string    `json:"detail" description:"A reason or an image"`
}

// ClusterEvents lists what has happened to a cluster in the last 30 days, the newest first.
func (s *Service) ClusterEvents(ctx context.Context, m *core.Membership, id string) ([]ClusterEvent, error) {
	q := s.Store.Read()
	if _, err := s.cluster(ctx, q, m, id, authz.Read); err != nil {
		return nil, err
	}
	rows, err := q.ListClusterEvents(ctx, db.ListClusterEventsParams{OrgID: m.Org.ID, ClusterID: id, Limit: maxEventList})
	out := make([]ClusterEvent, 0, len(rows))
	for _, r := range rows {
		out = append(out, ClusterEvent{core.Millis(r.At), r.Kind, r.Subject, r.Detail})
	}
	return out, err
}

// RenameCluster changes the name of a cluster. Its metrics go on under the new one.
func (s *Service) RenameCluster(ctx context.Context, who *core.Identity, m *core.Membership, id, name string) error {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > clusterNameMax || !utf8.ValidString(name) {
		return apperr.Field("name", "err.name", "n", clusterNameMax)
	}
	var c db.Cluster
	if err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		if c, err = s.cluster(ctx, q, m, id, authz.Write); err != nil || c.Name == name {
			return err
		}
		all, err := q.ListClusters(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(all, func(o db.Cluster) bool { return o.ID != id && strings.EqualFold(o.Name, name) }) {
			return apperr.Field("name", "clusters.err.name")
		}
		if err := q.RenameCluster(ctx, db.RenameClusterParams{Name: name, OrgID: m.Org.ID, ID: id}); err != nil {
			return err
		}
		return s.recordCluster(ctx, q, who, c, audit.RenameCluster, map[string]audit.Change{"name": {From: c.Name, To: name}})
	}); err != nil {
		return err
	}
	if c.Name != name {
		s.EndSeries(ctx, m.Org.ID, c.ProjectID, labelCluster, c.Name)
	}
	s.publish(live.Clusters, m.Org.ID, c.ProjectID)
	return nil
}

// ForgetCluster takes a cluster off the list. If an agent tells about it again, it comes back.
func (s *Service) ForgetCluster(ctx context.Context, who *core.Identity, m *core.Membership, id string) error {
	var c db.Cluster
	if err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		if c, err = s.cluster(ctx, q, m, id, authz.Write); err != nil {
			return err
		}
		members, err := q.ListClusterHosts(ctx, db.ListClusterHostsParams{OrgID: m.Org.ID, ClusterID: &id})
		if err != nil {
			return err
		}
		for _, h := range members {
			if textOf(h.ClusterID) == id {
				if err := q.SetHostCluster(ctx, db.SetHostClusterParams{OrgID: m.Org.ID, ID: h.ID}); err != nil {
					return err
				}
			}
		}
		if err := q.DeleteCluster(ctx, db.DeleteClusterParams{OrgID: m.Org.ID, ID: id}); err != nil {
			return err
		}
		return s.recordCluster(ctx, q, who, c, audit.RemoveCluster, nil)
	}); err != nil {
		return err
	}
	s.EndSeries(ctx, m.Org.ID, c.ProjectID, labelCluster, c.Name)
	s.publish(live.Clusters, m.Org.ID, c.ProjectID)
	return nil
}

func (s *Service) recordCluster(ctx context.Context, q *db.Queries, who *core.Identity, c db.Cluster, action string, diff map[string]audit.Change) error {
	params := map[string]any{}
	if c.ProjectID != nil {
		params["project"] = *c.ProjectID
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: c.OrgID, Actor: who.Actor(), Action: action, TargetKind: "cluster", TargetID: c.ID, TargetName: c.Name, Params: params, Diff: diff})
}
