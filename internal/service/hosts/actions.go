package hosts

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// People start and stop containers through the agent of the host. The agent asks the hub by itself
// and holds the question open, so an order reaches it at once. Orders live only in memory: after a
// restart of the hub nobody waits for them, and an old order must not come true later.

const (
	// takeLimit is how long an order waits for the agent. After that it is taken back.
	takeLimit = 10 * time.Second
	// doneLimit is how long a person waits for the end. Proxies give up after a minute.
	doneLimit = 45 * time.Second
	maxReason = 300
)

// Why nobody can start or stop a container from the hub now.
const (
	BlockedRight   = "right"   // the caller may not
	BlockedOffline = "offline" // the host is silent, or the container is gone
	BlockedAgent   = "agent"   // the permission was not given on the machine
	BlockedSwarm   = "swarm"   // Swarm would only make another one
	// BlockedKubernetes is the same for a pod.
	BlockedKubernetes = "kubernetes"
	BlockedLabel      = "label" // the owner of the container forbids it
)

type order struct {
	*agentproto.Action
	taken chan struct{} // closed when the agent has got it
	done  chan string   // the error of the agent, empty after a success
}

// line is what waits for the agent of one host.
type line struct {
	waiting []*order
	taken   map[string]*order
	// wake is closed when there is something new. A new question of the agent closes it as well: the
	// old connection may be dead, and an order must not go there.
	wake chan struct{}
	turn int
}

type orders struct {
	mu     sync.Mutex
	hosts  map[spot]*line // by organization and host
	closed chan struct{}
	once   sync.Once
}

func newOrders() *orders { return &orders{hosts: map[spot]*line{}, closed: make(chan struct{})} }

// at returns the line of a host. The caller holds the lock.
func (o *orders) at(key spot) *line {
	l := o.hosts[key]
	if l == nil {
		l = &line{taken: map[string]*order{}, wake: make(chan struct{})}
		o.hosts[key] = l
	}
	return l
}

func (l *line) call() {
	close(l.wake)
	l.wake = make(chan struct{})
}

// put gives an order to a host, unless there is one for the same container.
func (o *orders) put(key spot, one *order) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	l := o.at(key)
	same := func(x *order) bool { return x.GetContainerId() == one.GetContainerId() }
	if slices.ContainsFunc(l.waiting, same) {
		return false
	}
	for _, x := range l.taken {
		if same(x) {
			return false
		}
	}
	l.waiting = append(l.waiting, one)
	l.call()
	return true
}

// drop takes an order back. It returns false if the agent has it already.
func (o *orders) drop(key spot, one *order) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	l := o.at(key)
	n := len(l.waiting)
	l.waiting = slices.DeleteFunc(l.waiting, func(x *order) bool { return x == one })
	return len(l.waiting) < n
}

// forget is called when nobody waits for an order any more.
func (o *orders) forget(key spot, one *order) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.at(key).taken, one.GetId())
}

// CloseActions lets go the agents that wait for orders. Without it the hub could not stop quickly.
func (s *Service) CloseActions() { s.orders.once.Do(func() { close(s.orders.closed) }) }

// Orders waits until there is something to do on a host, but not longer than agentproto.ActionWait.
func (s *Service) Orders(ctx context.Context, org, hostID string) []*agentproto.Action {
	o, key := s.orders, spot{org, hostID}
	limit := time.NewTimer(agentproto.ActionWait)
	defer limit.Stop()
	o.mu.Lock()
	l := o.at(key)
	l.turn++
	turn := l.turn
	l.call()
	for {
		if len(l.waiting) > 0 && ctx.Err() == nil {
			out := make([]*agentproto.Action, 0, len(l.waiting))
			for _, one := range l.waiting {
				l.taken[one.GetId()] = one
				close(one.taken)
				out = append(out, one.Action)
			}
			l.waiting = nil
			o.mu.Unlock()
			return out
		}
		wake := l.wake
		o.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil
		case <-limit.C:
			return nil
		case <-o.closed:
			return nil
		case <-wake:
		}
		o.mu.Lock()
		if l.turn != turn {
			o.mu.Unlock()
			return nil
		}
	}
}

// Ordered takes the answer of an agent about an order.
func (s *Service) Ordered(org, hostID string, done *agentproto.ActionResult) {
	o := s.orders
	o.mu.Lock()
	defer o.mu.Unlock()
	l := o.at(spot{org, hostID})
	if one := l.taken[done.GetId()]; one != nil {
		delete(l.taken, done.GetId())
		one.done <- clip(done.GetError(), maxReason)
	}
}

// blockedOf tells why the caller cannot start or stop a container, empty if they can.
func blockedOf(m *core.Membership, h db.Host, r db.Container) string {
	perms := m.Perms
	if h.ProjectID != nil {
		perms = m.InProject(*h.ProjectID)
	}
	switch {
	case !perms.Allow(authz.Containers, authz.Write):
		return BlockedRight
	case blind(h) || r.RemovedAt != nil:
		return BlockedOffline
	case r.Pod != "":
		return BlockedKubernetes
	case !h.Actions:
		return BlockedAgent
	case r.Swarm:
		return BlockedSwarm
	case r.Locked:
		return BlockedLabel
	}
	return ""
}

var actionsInLog = map[string]string{
	agentproto.ActionStart: audit.StartContainer, agentproto.ActionStop: audit.StopContainer, agentproto.ActionRestart: audit.RestartContainer,
}

// Act starts, stops or restarts a container and waits for the end. The log gets a record before the
// agent hears of it, and another one if it did not work.
func (s *Service) Act(ctx context.Context, who *core.Identity, m *core.Membership, host, name, kind string) error {
	action, ok := actionsInLog[kind]
	if !ok {
		return apperr.Field("action", "err.value")
	}
	h, r, err := s.container(ctx, m, host, name)
	if err != nil {
		return err
	}
	switch why := blockedOf(m, h, r); why {
	case "":
	case BlockedRight:
		return apperr.Forbidden(string(authz.Containers) + ":" + authz.Write.String())
	default:
		return apperr.New(http.StatusConflict, "actions_"+why, "err.actions."+why)
	}
	key := spot{h.OrgID, h.ID}
	one := &order{Action: &agentproto.Action{Id: id.New(), ContainerId: r.DockerID, Kind: kind}, taken: make(chan struct{}), done: make(chan string, 1)}
	if err := s.recordAction(ctx, who, h, name, action, nil); err != nil {
		return err
	}
	failed := func(code string, kv ...any) error {
		e := apperr.New(http.StatusConflict, "actions_"+code, "err.actions."+code, kv...)
		params := map[string]any{"action": kind, "reason": code}
		if len(kv) == 2 {
			params["detail"] = kv[1]
		}
		// The person may have closed the page, but the log must know.
		if err := s.recordAction(context.WithoutCancel(ctx), who, h, name, audit.ContainerActionFailed, params); err != nil {
			return err
		}
		return e
	}
	if !s.orders.put(key, one) {
		return failed("busy")
	}
	defer s.orders.forget(key, one)
	take := time.NewTimer(takeLimit)
	defer take.Stop()
	select {
	case <-one.taken:
	case <-take.C:
		if s.orders.drop(key, one) {
			return failed("silent")
		}
	}
	// From here on the action goes its way, whether the page is open or not.
	end := time.NewTimer(doneLimit)
	defer end.Stop()
	select {
	case why := <-one.done:
		if why != "" {
			return failed("failed", "reason", why)
		}
		return nil
	case <-end.C:
		return failed("slow")
	}
}

func (s *Service) recordAction(ctx context.Context, who *core.Identity, h db.Host, name, action string, params map[string]any) error {
	if params == nil {
		params = map[string]any{}
	}
	params["host"] = h.Name
	if h.ProjectID != nil {
		params["project"] = *h.ProjectID
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		return audit.Record(ctx, q, s.Now(), audit.Entry{
			OrgID: h.OrgID, Actor: who.Actor(), Action: action, TargetKind: "container", TargetID: h.ID + "/" + name, TargetName: name, Params: params,
		})
	})
}
