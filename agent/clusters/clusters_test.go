package clusters

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func node(id, name, role, state string, leader bool) docker.Node {
	n := docker.Node{ID: id}
	n.Spec.Role, n.Spec.Availability, n.Status.State, n.Status.Addr = role, "active", state, "10.0.0."+id
	n.Description.Hostname, n.Description.Engine.EngineVersion = name, "28.3.2"
	n.Description.Resources.NanoCPUs, n.Description.Resources.MemoryBytes = 4e9, 8<<30
	if role == "manager" {
		n.ManagerStatus = &struct {
			Leader       bool
			Reachability string
			Addr         string
		}{leader, "reachable", "192.168.0." + id + ":2377"}
	}
	return n
}

func swarmService(id, name, stack string, replicas uint64) docker.SwarmService {
	s := docker.SwarmService{ID: id}
	s.Spec.Name, s.Spec.TaskTemplate.ContainerSpec.Image = name, "app/"+name+":1@sha256:abc"
	if stack != "" {
		s.Spec.Name, s.Spec.Labels = stack+"_"+name, map[string]string{labelStack: stack}
	}
	s.Spec.Mode.Replicated = &struct{ Replicas *uint64 }{&replicas}
	return s
}

func at(service, nodeID, desired, state, err string, ago time.Duration) docker.Task {
	t := docker.Task{ID: service + nodeID + state + ago.String(), ServiceID: service, NodeID: nodeID, DesiredState: desired}
	t.Status.State, t.Status.Err, t.Status.Timestamp = state, err, now.Add(-ago)
	return t
}

var now = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func report(nodes []docker.Node, services []docker.SwarmService, tasks ...docker.Task) *agentproto.ClusterReport {
	b := newBuilder(now, nodes, services)
	for _, t := range tasks {
		b.task(t)
	}
	return b.report()
}

func TestSwarmReport(t *testing.T) {
	leader := node("1", "web-1", "manager", "ready", true)
	leader.Status.Addr = "0.0.0.0"
	global := docker.SwarmService{ID: "g"}
	global.Spec.Name, global.Spec.Mode.Global = "agent", &struct{}{}
	global.ServiceStatus = &struct{ RunningTasks, DesiredTasks uint64 }{2, 2}
	db := swarmService("d", "db", "shop", 1)
	db.Spec.TaskTemplate.ContainerSpec.Mounts = []struct{ Type, Source string }{{"volume", "shop_db"}, {"bind", "/etc"}, {"volume", ""}}
	db.UpdateStatus = &struct{ State string }{"rollback_completed"}

	r := report(
		[]docker.Node{node("2", "web-2", "worker", "down", false), leader},
		[]docker.SwarmService{swarmService("a", "api", "shop", 3), db, global, swarmService("z", "off", "", 0)},
		at("a", "1", "running", "running", "", time.Hour), at("a", "1", "running", "running", "", time.Hour),
		at("a", "2", "shutdown", "running", "", time.Hour), // its node is gone, and Swarm has made another one
		at("a", "", "running", "pending", "no suitable node (insufficient resources on 2 nodes)", time.Minute),
		at("d", "1", "running", "running", "", time.Hour), at("d", "1", "shutdown", "failed", "task: non-zero exit (1)", 5*time.Minute), at("d", "1", "shutdown", "rejected", "No such image: x", 5*time.Minute), at("d", "1", "shutdown", "failed", "task: non-zero exit (1)", 50*time.Minute),
		at("g", "1", "running", "running", "", time.Hour), at("g", "1", "running", "running", "", time.Hour), at("unknown", "1", "running", "running", "", 0),
	)
	require.Equal(t, "28.3.2", r.GetVersion())
	require.Len(t, r.GetNodes(), 2)
	first, second := r.GetNodes()[0], r.GetNodes()[1]
	require.Equal(t, []any{"web-1", true, true, "ready", "active", "192.168.0.1", 4.0, uint64(8 << 30), uint32(5)},
		[]any{first.GetName(), first.GetManager(), first.GetLeader(), first.GetState(), first.GetAvailability(), first.GetAddress(), first.GetCores(), first.GetMemoryBytes(), first.GetTasks()})
	require.Equal(t, []any{"web-2", false, "down", uint32(0)}, []any{second.GetName(), second.GetManager(), second.GetState(), second.GetTasks()})

	by := map[string]*agentproto.ClusterService{}
	for _, s := range r.GetServices() {
		by[s.GetStack()+"/"+s.GetName()] = s
	}
	api := by["shop/api"]
	require.Equal(t, []any{"app/api:1", "replicated", uint32(2), uint32(3), []string{"1"}}, []any{api.GetImage(), api.GetMode(), api.GetRunning(), api.GetDesired(), api.GetNodes()})
	require.Equal(t, []any{agentproto.TroubleNoPlace, "insufficient resources on 2 nodes", uint32(1)}, []any{api.GetTrouble().GetReason(), api.GetTrouble().GetDetail(), api.GetTrouble().GetCount()})
	require.Equal(t, []any{[]string{"shop_db"}, "rollback", uint32(1)}, []any{by["shop/db"].GetVolumes(), by["shop/db"].GetUpdate(), by["shop/db"].GetFailures()})
	require.Nil(t, by["shop/db"].GetTrouble(), "it works again")
	require.Equal(t, []any{"global", uint32(2), uint32(2)}, []any{by["/agent"].GetMode(), by["/agent"].GetRunning(), by["/agent"].GetDesired()})
	require.Nil(t, by["/off"].GetTrouble(), "nobody wants it to work")
}

func TestReasons(t *testing.T) {
	for text, want := range map[string]string{
		"":                          agentproto.TroubleStarting,
		"No such image: shop/api:9": agentproto.TroubleImage,
		"manifest for shop/api:9 not found: manifest unknown":                         agentproto.TroubleImage,
		"pull access denied for x, repository does not exist":                         agentproto.TroubleImage,
		"task: non-zero exit (1)":                                                     agentproto.TroubleExit,
		"task: non-zero exit (137): dockerexec: unhealthy container":                  agentproto.TroubleHealth,
		"invalid mount config for type \"bind\": bind source path does not exist: /x": agentproto.TroubleStart,
		"starting container failed: driver failed programming external connectivity":  agentproto.TroubleStart,
		"something new": agentproto.TroubleOther,
	} {
		var tasks []docker.Task
		if text != "" {
			failed := at("a", "1", "shutdown", "failed", text, 2*time.Minute)
			failed.Status.ContainerStatus = &struct{ ExitCode int }{3}
			tasks = []docker.Task{at("a", "1", "shutdown", "rejected", "an older reason", 9*time.Minute), failed, at("a", "1", "running", "starting", "", 0)}
		}
		r := report(nil, []docker.SwarmService{swarmService("a", "api", "", 1)}, tasks...)
		require.Equal(t, want, r.GetServices()[0].GetTrouble().GetReason(), text)
		if want == agentproto.TroubleExit {
			require.Equal(t, "exit 3", r.GetServices()[0].GetTrouble().GetDetail())
		}
	}
	old := report(nil, []docker.SwarmService{swarmService("a", "api", "", 1)}, at("a", "1", "shutdown", "failed", "task: non-zero exit (1)", 2*time.Hour))
	require.Equal(t, agentproto.TroubleStarting, old.GetServices()[0].GetTrouble().GetReason(), "an old failure explains nothing")
}

func TestEngineWithoutCounts(t *testing.T) {
	s := docker.SwarmService{ID: "g"}
	s.Spec.Mode.Global = &struct{}{}
	job := docker.SwarmService{ID: "j"}
	job.Spec.Name, job.Spec.Mode.ReplicatedJob = "job", &struct{}{}
	r := report(nil, []docker.SwarmService{s, job}, at("g", "1", "running", "running", "", 0), at("g", "2", "running", "preparing", "", 0), at("j", "1", "complete", "complete", "", 0))
	require.Equal(t, []uint32{1, 2}, []uint32{r.GetServices()[0].GetRunning(), r.GetServices()[0].GetDesired()})
	require.Equal(t, []any{"job", uint32(0), (*agentproto.ClusterTrouble)(nil)}, []any{r.GetServices()[1].GetMode(), r.GetServices()[1].GetDesired(), r.GetServices()[1].GetTrouble()})
}

type fake struct {
	mu    sync.Mutex
	info  docker.Swarm
	err   error
	calls []string
}

func (f *fake) did(what string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, what)
	return f.err
}

func (f *fake) asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.calls...)
}

func (f *fake) Swarm(context.Context) (docker.Swarm, error) {
	_ = f.did("info")
	return f.info, nil
}
func (f *fake) Nodes(context.Context) ([]docker.Node, error) { return nil, f.did("nodes") }
func (f *fake) Services(context.Context) ([]docker.SwarmService, error) {
	return nil, f.did("services")
}
func (f *fake) Tasks(context.Context, func(docker.Task)) error { return f.did("tasks") }

func TestOnlyWhenAsked(t *testing.T) {
	f := &fake{info: docker.Swarm{NodeID: "n1", LocalNodeState: "active", ControlAvailable: true, Cluster: &struct{ ID string }{"c1"}}}
	sent, changed := make(chan *agentproto.ClusterReport, 9), make(chan struct{}, 9)
	c := New(Options{Engine: f, Log: slog.New(slog.DiscardHandler), Changed: func() { changed <- struct{}{} }, Send: func(_ context.Context, r *agentproto.ClusterReport) error {
		sent <- r
		return nil
	}})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()

	c.Apply(nil) // the hub is old or clusters are off
	time.Sleep(50 * time.Millisecond)
	require.Empty(t, f.asked(), "nothing is asked until the hub wants it")
	require.Nil(t, c.Member())

	c.Apply(&agentproto.ClusterConfig{On: true})
	<-changed
	require.Equal(t, "c1", c.Member().GetClusterId())
	require.Equal(t, []string{"info"}, f.asked(), "another manager tells about the cluster")

	c.Apply(&agentproto.ClusterConfig{On: true, Speak: true})
	r := <-sent
	require.Equal(t, []string{"swarm", "c1", ""}, []string{r.GetKind(), r.GetId(), r.GetProblem()})

	f.mu.Lock()
	f.err = errors.New("docker answered 500: rpc error: The swarm does not have a leader")
	f.mu.Unlock()
	c.Apply(&agentproto.ClusterConfig{On: true})
	c.Apply(&agentproto.ClusterConfig{On: true, Speak: true})
	require.Equal(t, agentproto.ClusterNoLeader, (<-sent).GetProblem())

	c.Apply(&agentproto.ClusterConfig{})
	require.Nil(t, c.Member(), "clusters were turned off")
	cancel()
	require.NoError(t, <-done)
}
