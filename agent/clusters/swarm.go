package clusters

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	labelStack  = "com.docker.stack.namespace"
	recent      = 10 * time.Minute // failures that count
	remembered  = time.Hour        // failures that still explain why something is missing
	maxNodes    = 500
	maxServices = 2000
	maxVolumes  = 20
	maxDetail   = 300

	running  = "running"
	pending  = "pending"
	failed   = "failed"
	rejected = "rejected"
	noPlace  = "no suitable node"
)

type service struct {
	*agentproto.ClusterService
	global  bool
	counted bool // the engine has told how many are needed
	wanted  uint32
	waits   string // why there is no place
	last    docker.Task
}

type builder struct {
	now      time.Time
	nodes    map[string]*agentproto.ClusterNode
	services map[string]*service
	version  string
}

func newBuilder(now time.Time, nodes []docker.Node, services []docker.SwarmService) *builder {
	b := &builder{now: now, nodes: map[string]*agentproto.ClusterNode{}, services: map[string]*service{}}
	for _, n := range nodes[:min(len(nodes), maxNodes)] {
		one := &agentproto.ClusterNode{
			Id: n.ID, Name: n.Description.Hostname, Manager: n.Spec.Role == "manager", State: agentproto.NodeDown, Availability: n.Spec.Availability, Address: n.Status.Addr,
			Version: n.Description.Engine.EngineVersion, Cores: float64(n.Description.Resources.NanoCPUs) / 1e9, MemoryBytes: uint64(max(0, n.Description.Resources.MemoryBytes)),
		}
		if n.Status.State == agentproto.NodeReady {
			one.State = agentproto.NodeReady
		}
		if m := n.ManagerStatus; m != nil {
			one.Leader = m.Leader
			if one.Address == "" || one.Address == "0.0.0.0" { // the leader sees itself so
				one.Address, _, _ = strings.Cut(m.Addr, ":")
			}
		}
		if one.GetLeader() || b.version == "" {
			b.version = one.GetVersion()
		}
		b.nodes[n.ID] = one
	}
	for _, s := range services[:min(len(services), maxServices)] {
		stack := s.Spec.Labels[labelStack]
		image, _, _ := strings.Cut(s.Spec.TaskTemplate.ContainerSpec.Image, "@")
		one := &service{ClusterService: &agentproto.ClusterService{Id: s.ID, Stack: stack, Name: strings.TrimPrefix(s.Spec.Name, stack+"_"), Image: image, Mode: "replicated"}}
		switch mode := s.Spec.Mode; {
		case mode.Replicated != nil:
			one.counted = true
			if mode.Replicated.Replicas != nil {
				one.Desired = uint32(min(*mode.Replicated.Replicas, 1<<20))
			}
		case mode.Global != nil:
			one.Mode, one.global = "global", true
			if s.ServiceStatus != nil {
				one.counted, one.Desired = true, uint32(min(s.ServiceStatus.DesiredTasks, 1<<20))
			}
		default:
			one.Mode = "job"
		}
		if u := s.UpdateStatus; u != nil {
			switch {
			case u.State == "updating":
				one.Update = "updating"
			case strings.HasPrefix(u.State, "rollback"):
				one.Update = "rollback"
			case u.State == "paused":
				one.Update = "paused"
			}
		}
		for _, m := range s.Spec.TaskTemplate.ContainerSpec.Mounts {
			if m.Type == "volume" && m.Source != "" && len(one.GetVolumes()) < maxVolumes {
				one.Volumes = append(one.Volumes, m.Source)
			}
		}
		b.services[s.ID] = one
	}
	return b
}

func (b *builder) task(t docker.Task) {
	s := b.services[t.ServiceID]
	if s == nil {
		return
	}
	wanted := t.DesiredState == running
	if wanted {
		s.wanted++
	}
	age := b.now.Sub(t.Status.Timestamp)
	switch state := t.Status.State; {
	case state == running && wanted:
		s.Running++
		if n := b.nodes[t.NodeID]; n != nil {
			n.Tasks++
			if !slices.Contains(s.GetNodes(), t.NodeID) {
				s.Nodes = append(s.Nodes, t.NodeID)
			}
		}
	case state == pending && wanted && strings.Contains(t.Status.Err, noPlace):
		s.waits = t.Status.Err
	case state == failed || state == rejected:
		if state == failed && age < recent { // a rejected one has not even started
			s.Failures++
		}
		if age < remembered && t.Status.Timestamp.After(s.last.Status.Timestamp) {
			s.last = t
		}
	}
}

func (b *builder) report() *agentproto.ClusterReport {
	out := &agentproto.ClusterReport{Version: b.version}
	for _, n := range b.nodes {
		out.Nodes = append(out.Nodes, n)
	}
	for _, s := range b.services {
		switch {
		case s.GetMode() == "job": // it ends by itself, so nothing is missing
			s.Desired = s.GetRunning()
		case !s.counted:
			s.Desired = s.wanted
		}
		if s.GetRunning() < s.GetDesired() {
			s.Trouble = s.why()
			s.Trouble.Count = s.GetDesired() - s.GetRunning()
		}
		slices.Sort(s.GetNodes())
		out.Services = append(out.Services, s.ClusterService)
	}
	slices.SortFunc(out.GetNodes(), func(a, b *agentproto.ClusterNode) int {
		return cmp.Or(cmp.Compare(a.GetName(), b.GetName()), cmp.Compare(a.GetId(), b.GetId()))
	})
	slices.SortFunc(out.GetServices(), func(a, b *agentproto.ClusterService) int {
		return cmp.Or(cmp.Compare(a.GetStack(), b.GetStack()), cmp.Compare(a.GetName(), b.GetName()), cmp.Compare(a.GetId(), b.GetId()))
	})
	return out
}

// why explains what stops a service. Swarm writes the reason only in words.
func (s *service) why() *agentproto.ClusterTrouble {
	if s.waits != "" {
		_, detail, _ := strings.Cut(s.waits, "(")
		return &agentproto.ClusterTrouble{Reason: agentproto.TroubleNoPlace, Detail: wire.Clip(strings.TrimSuffix(detail, ")"), maxDetail)}
	}
	if s.last.ID == "" {
		return &agentproto.ClusterTrouble{Reason: agentproto.TroubleStarting}
	}
	text := s.last.Status.Err
	has := func(words ...string) bool {
		low := strings.ToLower(text)
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(low, w) })
	}
	out := &agentproto.ClusterTrouble{Reason: agentproto.TroubleOther, Detail: wire.Clip(text, maxDetail)}
	switch {
	case has("no such image", "pull access denied", "manifest unknown", "manifest for", "failed to resolve reference", "not found: manifest", "no matching manifest", "toomanyrequests", "unsupported platform"):
		out.Reason = agentproto.TroubleImage
	case has("unhealthy container"):
		out.Reason, out.Detail = agentproto.TroubleHealth, ""
	case has("non-zero exit"):
		out.Reason = agentproto.TroubleExit
		if box := s.last.Status.ContainerStatus; box != nil && box.ExitCode != 0 {
			out.Detail = "exit " + strconv.Itoa(box.ExitCode)
		}
	case has("starting container failed", "invalid mount", "bind source path", "oci runtime", "runc", "failed to create", "network", "port is already allocated"):
		out.Reason = agentproto.TroubleStart
	}
	return out
}
