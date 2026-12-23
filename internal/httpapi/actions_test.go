package httpapi

import (
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func (h *hub) ask(key, host string, in *agentproto.ActionPoll) result {
	raw, err := proto.Marshal(in)
	require.NoError(h.t, err)
	z, err := zstd.NewWriter(nil)
	require.NoError(h.t, err)
	return h.request(agentproto.PathActions, key, "application/x-protobuf", z.EncodeAll(raw, nil), "Content-Encoding", "zstd", agentproto.HeaderHost, host)
}

// obey takes one order as an agent does and answers it. The result is the order.
func (h *hub) obey(key, host, failure string) <-chan *agentproto.Action {
	out := make(chan *agentproto.Action, 1)
	go func() {
		defer close(out)
		res := h.ask(key, host, &agentproto.ActionPoll{})
		orders := &agentproto.ActionOrders{}
		if res.code != 200 || proto.Unmarshal([]byte(res.text), orders) != nil || len(orders.GetActions()) != 1 {
			return
		}
		one := orders.GetActions()[0]
		h.ask(key, host, &agentproto.ActionPoll{Done: &agentproto.ActionResult{Id: one.GetId(), Error: failure}})
		out <- one
	}()
	return out
}

// logged returns the records about containers, the newest first.
func logged(b *client) (out []m) {
	for _, one := range b.ok("GET", "/orgs/acme/audit", nil).at("items").([]any) {
		if e := one.(m); e["targetKind"] == "container" {
			out = append(out, e)
		}
	}
	return out
}

func boxes(actions bool) *agentproto.Report {
	return &agentproto.Report{
		HostId: "h1", Hostname: "web", Facts: &agentproto.HostFacts{DockerVersion: "29.1"}, Agent: &agentproto.AgentInfo{Version: "1.1.0", Actions: actions},
		Containers: []*agentproto.Container{
			{Id: "c1", Name: "api", State: "running"},
			{Id: "c2", Name: "db", State: "running", Locked: true},
			{Id: "c3", Name: "shop_api.1", State: "running", Swarm: true, ComposeProject: "shop", ComposeService: "api"},
		},
	}
}

const actPath = "/orgs/acme/hosts/web/containers/"

func TestActions(t *testing.T) {
	h, b := ready(t)
	_, key := newAgentKey(b, "web", nil)
	h.reported(key, boxes(true))
	blocked := map[string]any{}
	for _, one := range b.ok("GET", "/orgs/acme/containers", nil).at("items").([]any) {
		blocked[one.(m)["name"].(string)] = one.(m)["blocked"]
	}
	require.Equal(t, map[string]any{"api": "", "db": "label", "shop_api.1": "swarm"}, blocked)
	require.Equal(t, true, hostList(b)["web"]["actions"])

	for _, kind := range []string{"restart", "stop", "start"} {
		order := h.obey(key, "h1", "")
		require.Equal(t, 204, b.do("POST", actPath+"api/actions", m{"action": kind}).code)
		one := <-order
		require.Equal(t, "c1", one.GetContainerId())
		require.Equal(t, kind, one.GetKind())
	}
	log := logged(b)
	require.Len(t, log, 3)
	require.Equal(t, "startContainer", log[0]["action"])
	require.Equal(t, "restartContainer", log[2]["action"])

	// A failure is told with its reason, and the log has it too.
	order := h.obey(key, "h1", "port is already allocated")
	res := b.do("POST", actPath+"api/actions", m{"action": "start"})
	res.fails(409, "actions_failed")
	require.Contains(t, res.text, "port is already allocated")
	<-order
	log = logged(b)
	require.Len(t, log, 5)
	require.Equal(t, "containerActionFailed", log[0]["action"])
	require.Equal(t, "startContainer", log[1]["action"])

	b.do("POST", actPath+"db/actions", m{"action": "stop"}).fails(409, "actions_label")
	b.do("POST", actPath+"shop_api.1/actions", m{"action": "restart"}).fails(409, "actions_swarm")
	b.do("POST", actPath+"nope/actions", m{"action": "stop"}).fails(404, "container_not_found")
	for _, kind := range []string{"", "kill", "exec", "remove"} {
		b.do("POST", actPath+"api/actions", m{"action": kind}).fails(422, "validation_failed")
	}
	require.Len(t, logged(b), 5, "nothing was done")

	h.wait(2 * time.Minute)
	h.check()
	b.do("POST", actPath+"api/actions", m{"action": "stop"}).fails(409, "actions_offline")
}

// The hub cannot give itself the right: it is given only on the machine.
func TestNoActionsWithoutTheAgent(t *testing.T) {
	h, b := ready(t)
	_, key := newAgentKey(b, "web", nil)
	h.reported(key, boxes(false))
	require.Equal(t, "agent", b.ok("GET", actPath+"api", nil).at("blocked"))
	order := h.obey(key, "h1", "")
	for _, kind := range []string{"start", "stop", "restart"} {
		b.do("POST", actPath+"api/actions", m{"action": kind}).fails(409, "actions_agent")
	}
	h.deps.Hosts.CloseActions()
	require.Nil(t, <-order, "no order has left the hub")
	require.Empty(t, logged(b))
}

func TestWhoMayAct(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "web", shop)
	h.reported(key, boxes(true))

	// Another key must not take orders, even one of the same organization.
	_, other := newAgentKey(b, "other", nil)
	require.Equal(t, 409, h.ask(other, "h1", &agentproto.ActionPoll{}).code)
	require.Equal(t, 401, h.ask("kz_ing_wrong", "h1", &agentproto.ActionPoll{}).code)
	require.Equal(t, 409, h.ask(key, "h2", &agentproto.ActionPoll{}).code)

	// A token of the owner with all rights still may not.
	robot := h.client()
	robot.bearer = b.ok("POST", "/orgs/acme/api-tokens", m{"name": "ci", "scope": "admin", "days": 30}).at("token").(string)
	require.Equal(t, "right", robot.ok("GET", actPath+"api", nil).at("blocked"))
	require.Equal(t, 403, robot.do("POST", actPath+"api/actions", m{"action": "stop"}).code)
	require.Empty(t, logged(b))

	// The right is apart from the right to change hosts.
	editor := invite(h, b, "editor@example.com", "editor")
	require.Equal(t, "right", editor.ok("GET", actPath+"api", nil).at("blocked"))
	editor.do("POST", actPath+"api/actions", m{"action": "stop"}).fails(403, "forbidden")
	require.Empty(t, logged(b))
	night := invite(h, b, "night@example.com", newRole(b, "Night shift", m{"hosts": "read", "containers": "write"}))
	order := h.obey(key, "h1", "")
	require.Equal(t, 204, night.do("POST", actPath+"api/actions", m{"action": "restart"}).code)
	require.NotNil(t, <-order)
	require.Len(t, logged(b), 1)
}

func TestSilentAgent(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for 10 seconds")
	}
	t.Parallel()
	h, b := ready(t)
	_, key := newAgentKey(b, "web", nil)
	h.reported(key, boxes(true))
	b.do("POST", actPath+"api/actions", m{"action": "stop"}).fails(409, "actions_silent")
	log := logged(b)
	require.Len(t, log, 2)

	// The order is not there when the agent comes back.
	order := h.obey(key, "h1", "")
	time.Sleep(200 * time.Millisecond)
	h.deps.Hosts.CloseActions()
	require.Nil(t, <-order)
}

func TestCrashesOfSwarm(t *testing.T) {
	h, b := ready(t)
	_, key := newAgentKey(b, "web", nil)
	say := func(id string, crashes uint32) {
		h.reported(key, &agentproto.Report{
			HostId: "h1", Hostname: "web", Facts: &agentproto.HostFacts{DockerVersion: "29.1"},
			Containers: []*agentproto.Container{{Id: id, Name: "shop_job.1", Image: "job:1", State: "running", Swarm: true, RestartCount: crashes, ComposeProject: "shop", ComposeService: "job"}},
		})
		h.wait(5 * time.Second)
	}
	for n, id := range []string{"t0", "t1", "t2", "t3"} {
		say(id, uint32(n))
	}
	one := b.ok("GET", actPath+"shop_job.1", nil)
	require.Equal(t, "restarting", one.at("state"))
	require.Equal(t, 3.0, one.at("restarts"))
	say("t4", 3) // a new version of the service, and the agent has not counted a crash
	events := b.ok("GET", actPath+"shop_job.1/events", nil).at("items").([]any)
	require.Equal(t, "create", events[0].(m)["kind"])
	require.Equal(t, "restart", events[1].(m)["kind"])
}
