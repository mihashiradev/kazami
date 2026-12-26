// Package live tells open pages that something has changed. An event says only what to read
// again, so a page that has missed some of them simply reads everything.
package live

import "sync"

// Topics.
const (
	Hosts      = "hosts"
	Containers = "containers"
	// Alerts are rules, alerts and silences.
	Alerts = "alerts"
	// Notifications are channels, routes and deliveries.
	Notifications = "notifications"
	// Sources are programs that send data and targets that the hub reads.
	Sources = "sources"
	// Dashboards are lists and contents of dashboards.
	Dashboards = "dashboards"
	// Checks are sites and other addresses, and status pages.
	Checks = "checks"
	// Clusters means that something is new in a cluster.
	Clusters = "clusters"
)

// Event is a change of something in a project.
type Event struct {
	Topic   string `json:"topic" enum:",hosts,containers,alerts,notifications,sources,dashboards,checks" description:"Empty means everything"`
	Project string `json:"project" description:"Empty if the thing belongs to no project"`
}

const waiting = 64

// Bus carries events to subscribers.
type Bus struct {
	mu     sync.Mutex
	subs   map[string]map[*Sub]struct{} // by organization
	closed bool
}

// Sub is a subscription to the events of an organization.
type Sub struct {
	// C gets events. It is closed when the hub stops.
	C chan Event
	// Missed gets a signal when events came too fast; the subscriber has to read everything.
	Missed chan struct{}
}

// New makes a bus.
func New() *Bus { return &Bus{subs: map[string]map[*Sub]struct{}{}} }

// Publish sends an event to everybody who listens. It never waits.
func (b *Bus) Publish(org string, e Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs[org] {
		select {
		case s.C <- e:
		default:
			select {
			case s.Missed <- struct{}{}:
			default:
			}
		}
	}
}

// Subscribe begins to listen until stop is called.
func (b *Bus) Subscribe(org string) (s *Sub, stop func()) {
	s = &Sub{C: make(chan Event, waiting), Missed: make(chan struct{}, 1)}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		close(s.C)
		return s, func() {}
	}
	if b.subs[org] == nil {
		b.subs[org] = map[*Sub]struct{}{}
	}
	b.subs[org][s] = struct{}{}
	return s, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subs[org], s)
		if len(b.subs[org]) == 0 {
			delete(b.subs, org)
		}
	}
}

// Close ends all subscriptions.
func (b *Bus) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for _, subs := range b.subs {
		for s := range subs {
			close(s.C)
		}
	}
	clear(b.subs)
}
