package hosts

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/programs"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	maxContainers = 2000 // of a host

	// A container is in a restart loop after so many restarts in this time.
	loopRestarts = 3
	loopWindow   = 10 * time.Minute
	// restartsWindow is for the number that people see.
	restartsWindow = time.Hour
	// failedStays is how long a container that failed and was removed is still in the lists.
	failedStays = 24 * time.Hour
	// history is how long events and removed containers are kept.
	history   = 30 * 24 * time.Hour
	maxEvents = 200
)

// States of a container.
const (
	StateOK         = "ok"
	StateUnhealthy  = "unhealthy"
	StateRestarting = "restarting"
	StateExited     = "exited"
	StateStopped    = "stopped"
	StateSilent     = "silent"
)

// Kinds of events.
const (
	eventCreate  = "create"
	eventStart   = "start"
	eventDie     = "die"
	eventStop    = "stop"
	eventRestart = "restart"
	eventOOM     = "oom"
	eventHealth  = "health"
	eventRemove  = "remove"
)

// Container is a container of a host.
type Container struct {
	Host    string  `json:"host"`
	Project *string `json:"project"`
	Name    string  `json:"name"`
	State   string  `json:"state" enum:"ok,unhealthy,restarting,exited,stopped,silent" description:"silent means that the host or its Docker does not answer"`
	Status  string  `json:"status" enum:"created,running,paused,restarting,removing,exited,dead" description:"As Docker calls it"`
	Health  string  `json:"health" enum:",starting,healthy,unhealthy" description:"Empty if there is no check"`

	ExitCode  int64  `json:"exitCode"`
	OOMKilled bool   `json:"oomKilled"`
	LastLine  string `json:"lastLine" description:"What a failed container wrote last"`

	Restarts      int64      `json:"restarts" description:"In the last hour"`
	RestartPolicy string     `json:"restartPolicy"`
	ID            string     `json:"id"`
	Image         string     `json:"image"`
	ImageID       string     `json:"imageId"`
	Compose       string     `json:"compose" description:"Project of Compose, stack of Swarm or namespace of Kubernetes"`
	Service       string     `json:"service" description:"Service inside of the project or stack"`
	Swarm         bool       `json:"swarm" description:"A task of a Swarm service"`
	Pod           string     `json:"pod" description:"The pod of Kubernetes that it is in now, empty outside of Kubernetes. The name of the container is that of its place: names of pods are random"`
	ServiceID     string     `json:"serviceId" description:"Id of its service in the list of services"`
	Blocked       string     `json:"blocked" enum:",right,offline,agent,swarm,kubernetes,label" description:"Why the caller cannot start or stop it: no right, no connection, the agent has no permission, Swarm or Kubernetes decides itself, or the label kazami.actions=false. Empty if they can"`
	Ports         []Port     `json:"ports"`
	Networks      []string   `json:"networks"`
	StartedAt     *time.Time `json:"startedAt"`
	FinishedAt    *time.Time `json:"finishedAt"`
	RemovedAt     *time.Time `json:"removedAt" description:"It is not on the host any more"`

	Metrics ContainerMetrics `json:"metrics"`
}

// ContainerMetrics are the present values; null means that there is no fresh one.
type ContainerMetrics struct {
	CPU         *float64 `json:"cpu" description:"Percent, 100 is one whole processor"`
	Memory      *float64 `json:"memory" description:"Bytes"`
	MemoryLimit *float64 `json:"memoryLimit" description:"Bytes, the memory of the host if there is no limit"`
}

// Port is a port of a container.
type Port struct {
	Container uint32 `json:"container"`
	Host      uint32 `json:"host" description:"0 if it is not published"`
	HostIP    string `json:"hostIp"`
	Protocol  string `json:"protocol"`
}

// Event is something that has happened to a container.
type Event struct {
	At       time.Time `json:"at"`
	Kind     string    `json:"kind" enum:"create,start,die,stop,restart,oom,health,remove"`
	Times    int64     `json:"times" description:"How many times in a row"`
	ExitCode int64     `json:"exitCode"`
	Detail   string    `json:"detail" description:"The state of health, the image or the last line of a failed container"`
}

// place of a container.
type spot struct{ host, name string }

// failed reports whether a container ended by itself with an error.
func failed(c db.Container) bool {
	return (c.State == "exited" || c.State == "dead") && (c.ExitCode != 0 || c.OomKilled) && !c.Stopped
}

// stateOf sums up what is known about a container.
func stateOf(c db.Container, recentRestarts int64) string {
	switch {
	case failed(c):
		return StateExited
	case c.State == "restarting", c.State == "running" && recentRestarts >= loopRestarts:
		return StateRestarting
	case c.State != "running":
		return StateStopped
	case c.Health == "unhealthy":
		return StateUnhealthy
	}
	return StateOK
}

func millisOrNil(ms int64) *int64 {
	if ms <= 0 {
		return nil
	}
	return &ms
}

func equal(a, b *int64) bool { return a == b || a != nil && b != nil && *a == *b }

// rowOf turns a container from a report into a row.
func rowOf(org, host string, c *agentproto.Container) (db.Container, error) {
	ports := []Port{}
	for _, p := range c.GetPorts()[:min(len(c.GetPorts()), 100)] {
		ports = append(ports, Port{p.GetContainer(), p.GetHost(), clip(p.GetHostIp(), maxTag), clip(p.GetProtocol(), 10)})
	}
	slices.SortFunc(ports, func(a, b Port) int {
		return cmp.Or(cmp.Compare(a.Container, b.Container), cmp.Compare(a.Host, b.Host), cmp.Compare(a.HostIP, b.HostIP), cmp.Compare(a.Protocol, b.Protocol))
	})
	raw, err := json.Marshal(ports)
	return db.Container{
		OrgID: org, HostID: host, Name: clip(c.GetName(), maxText), DockerID: clip(c.GetId(), maxTag*2), Image: clip(c.GetImage(), 2*maxText), ImageID: clip(c.GetImageId(), maxTag*2),
		ComposeProject: clip(c.GetComposeProject(), maxText), ComposeService: clip(c.GetComposeService(), maxText), State: clip(c.GetState(), 20), Health: clip(c.GetHealth(), 20),
		ExitCode: int64(c.GetExitCode()), OomKilled: c.GetOomKilled(), Stopped: c.GetStopped(), LastLine: clip(c.GetLastLine(), maxDetail),
		RestartCount: int64(c.GetRestartCount()), RestartPolicy: clip(c.GetRestartPolicy(), 30), Ports: string(raw), Networks: clipAll(c.GetNetworks(), 20, maxText),
		MemoryLimit: number(c.GetMemoryLimitBytes()), StartedAt: millisOrNil(c.GetStartedAtMs()), FinishedAt: millisOrNil(c.GetFinishedAtMs()),
		Swarm: c.GetSwarm(), Locked: c.GetLocked(), Type: knownType(c.GetType()), Pod: clip(c.GetPod(), 2*maxText),
	}, err
}

// knownType drops a type that the hub does not know.
func knownType(name string) string {
	if name == typeNone || programs.Find(name) != nil {
		return name
	}
	return ""
}

func same(a, b db.Container) bool {
	if !equal(a.StartedAt, b.StartedAt) || !equal(a.FinishedAt, b.FinishedAt) || !equal(a.RemovedAt, b.RemovedAt) {
		return false
	}
	a.StartedAt, a.FinishedAt, a.RemovedAt = b.StartedAt, b.FinishedAt, b.RemovedAt
	return a == b
}

// changes finds out what has happened to a container between two reports.
func changes(old *db.Container, now db.Container) (out []db.AddContainerEventParams) {
	add := func(kind string, times int64, detail string) {
		out = append(out, db.AddContainerEventParams{Kind: kind, Times: times, ExitCode: now.ExitCode, Detail: detail})
	}
	ended := func(before *int64) bool { return now.FinishedAt != nil && !equal(before, now.FinishedAt) }
	die := func() {
		switch {
		case now.OomKilled:
			add(eventOOM, 1, now.LastLine)
		case now.Stopped || now.ExitCode == 0:
			add(eventStop, 1, "")
		default:
			add(eventDie, 1, now.LastLine)
		}
	}
	if old == nil || old.RemovedAt != nil || old.DockerID != now.DockerID {
		// Swarm makes a new container instead of a restart. The agent counts those that failed.
		if now.Swarm && old != nil && old.RemovedAt == nil && now.RestartCount > old.RestartCount {
			add(eventRestart, now.RestartCount-old.RestartCount, old.LastLine)
			if now.State != "running" && now.FinishedAt != nil {
				die()
			}
			return out
		}
		add(eventCreate, 1, now.Image)
		if now.RestartCount > 0 && !now.Swarm {
			add(eventRestart, now.RestartCount, "")
		}
		if now.State != "running" && now.FinishedAt != nil {
			die()
		}
		return out
	}
	restarts := now.RestartCount - old.RestartCount
	switch {
	case restarts > 0:
		if ended(old.FinishedAt) && now.OomKilled {
			add(eventOOM, 1, now.LastLine)
		}
		add(eventRestart, restarts, now.LastLine)
		if now.State == "exited" || now.State == "dead" { // Docker has given up
			die()
		}
	case now.State != "running" && ended(old.FinishedAt):
		die()
	case now.State == "running" && !equal(old.StartedAt, now.StartedAt):
		add(eventStart, 1, "")
	}
	if now.State == "running" && now.Health != old.Health && (now.Health == "unhealthy" || now.Health == "healthy" && old.Health == "unhealthy") {
		add(eventHealth, 1, now.Health)
	}
	return out
}

// sync writes the containers of a report and tells whether anything has changed. known means that
// the hub has seen the Docker of this host before.
func (s *Service) sync(ctx context.Context, q *db.Queries, org, host string, known bool, list []*agentproto.Container) (changed bool, err error) {
	rows, err := q.ListHostContainers(ctx, db.ListHostContainersParams{OrgID: org, HostID: host})
	if err != nil {
		return false, err
	}
	at := s.Now().UnixMilli()
	have := make(map[string]db.Container, len(rows))
	for _, r := range rows {
		have[r.Name] = r
	}
	known = known || len(have) > 0
	record := func(name string, events []db.AddContainerEventParams) error {
		for _, e := range events {
			e.OrgID, e.HostID, e.Name, e.At = org, host, name, at
			if err := q.AddContainerEvent(ctx, e); err != nil {
				return err
			}
		}
		return nil
	}
	seen := map[string]bool{}
	for _, c := range list {
		now, err := rowOf(org, host, c)
		if err != nil {
			return false, err
		}
		if now.Name == "" || seen[now.Name] {
			continue
		}
		seen[now.Name] = true
		now.FirstSeenAt = at
		var old *db.Container
		if r, ok := have[now.Name]; ok {
			old, now.FirstSeenAt = &r, r.FirstSeenAt
			if !now.Stopped && r.Stopped && r.DockerID == now.DockerID && equal(r.FinishedAt, now.FinishedAt) {
				now.Stopped = now.State != "running" // the agent was restarted and has forgotten it
			}
			if same(r, now) {
				continue
			}
		}
		changed = true
		if known { // what was there before the agent is no news
			if err := record(now.Name, changes(old, now)); err != nil {
				return false, err
			}
		}
		if err := q.PutContainer(ctx, db.PutContainerParams(now)); err != nil {
			return false, err
		}
	}
	for name, r := range have {
		if seen[name] || r.RemovedAt != nil {
			continue
		}
		changed = true
		if err := q.RemoveContainer(ctx, db.RemoveContainerParams{RemovedAt: &at, OrgID: org, HostID: host, Name: name}); err != nil {
			return false, err
		}
		if err := record(name, []db.AddContainerEventParams{{Kind: eventRemove, Times: 1}}); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// restarts counts restarts by container.
func (s *Service) restarts(ctx context.Context, org string) (map[spot]db.CountRestartsRow, error) {
	now := s.Now()
	rows, err := s.Store.Read().CountRestarts(ctx, db.CountRestartsParams{
		OrgID: org, Since: now.Add(-restartsWindow).UnixMilli(), Recent: now.Add(-loopWindow).UnixMilli(),
	})
	out := make(map[spot]db.CountRestartsRow, len(rows))
	for _, r := range rows {
		out[spot{r.HostID, r.Name}] = r
	}
	return out, err
}

func blind(h db.Host) bool { return !h.Online || h.DockerVersion == "" }

// StateOf sums up a container of a host by its row alone, without its last restarts.
func StateOf(h db.Host, r db.Container) string {
	if blind(h) {
		return StateSilent
	}
	return stateOf(r, 0)
}

func containerOf(m *core.Membership, h db.Host, r db.Container, n db.CountRestartsRow) (Container, error) {
	c := Container{
		Host: h.Name, Project: h.ProjectID, Name: r.Name, State: stateOf(r, n.Recent), Status: r.State, Health: r.Health, ExitCode: r.ExitCode, OOMKilled: r.OomKilled,
		LastLine: r.LastLine, Restarts: n.Total, RestartPolicy: r.RestartPolicy, ID: r.DockerID, Image: r.Image, ImageID: r.ImageID, Compose: r.ComposeProject, Service: r.ComposeService, Swarm: r.Swarm, Pod: r.Pod, Blocked: blockedOf(m, h, r),
		Ports: []Port{}, Networks: []string{}, StartedAt: core.MillisPtr(r.StartedAt), FinishedAt: core.MillisPtr(r.FinishedAt), RemovedAt: core.MillisPtr(r.RemovedAt),
	}
	if blind(h) && r.RemovedAt == nil {
		c.State = StateSilent
	}
	if err := json.Unmarshal([]byte(r.Ports), &c.Ports); err != nil {
		return c, err
	}
	return c, json.Unmarshal([]byte(r.Networks), &c.Networks)
}

// measure adds the present values.
func (s *Service) measure(ctx context.Context, m *core.Membership, filter string, list []Container) {
	if len(list) == 0 {
		return
	}
	at := make(map[spot]*ContainerMetrics, len(list))
	for i := range list {
		// A stopped one has no present values, though the last samples are still fresh.
		if c := list[i]; c.RemovedAt == nil && (c.Status == "running" || c.Status == "paused") {
			at[spot{list[i].Host, list[i].Name}] = &list[i].Metrics
		}
	}
	for _, v := range s.latest(ctx, m, fmt.Sprintf(`last_over_time({__name__=~"container_cpu_usage_percent|container_memory_rss_bytes|container_memory_limit_bytes"%s}[%s])`, filter, fresh)) {
		to := at[spot{v.Labels["host"], v.Labels["container"]}]
		if to == nil {
			continue
		}
		switch v.Labels["__name__"] {
		case "container_cpu_usage_percent":
			to.CPU = &v.V
		case "container_memory_rss_bytes":
			to.Memory = &v.V
		case "container_memory_limit_bytes":
			to.MemoryLimit = &v.V
		}
	}
}

// Containers lists the containers that the caller may see, of one host if its name is given.
func (s *Service) Containers(ctx context.Context, m *core.Membership, host string) ([]Container, error) {
	q := s.Store.Read()
	filter := ""
	byID := map[string]db.Host{}
	if host != "" {
		h, err := s.see(ctx, q, m, host)
		if err != nil {
			return nil, err
		}
		byID[h.ID], filter = h, fmt.Sprintf(",host=%q", h.Name)
	} else {
		if !anywhere(m) {
			return nil, forbidden(authz.Read)
		}
		rows, err := q.ListHosts(ctx, m.Org.ID)
		if err != nil {
			return nil, err
		}
		for _, h := range rows {
			if may(m, h.ProjectID, authz.Read) {
				byID[h.ID] = h
			}
		}
	}
	gone := s.Now().Add(-failedStays).UnixMilli()
	rows, err := q.ListContainers(ctx, db.ListContainersParams{OrgID: m.Org.ID, RemovedAt: &gone})
	if err != nil {
		return nil, err
	}
	restarts, err := s.restarts(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	joined, err := s.joinedServices(ctx, q, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := []Container{}
	for _, r := range rows {
		h, ok := byID[r.HostID]
		if !ok || r.RemovedAt != nil && !failed(r) {
			continue
		}
		c, err := containerOf(m, h, r, restarts[spot{r.HostID, r.Name}])
		if err != nil {
			return nil, err
		}
		c.ServiceID = serviceID(h, r, joined)
		out = append(out, c)
	}
	s.measure(ctx, m, filter, out)
	return out, nil
}

func (s *Service) container(ctx context.Context, m *core.Membership, host, name string) (h db.Host, r db.Container, err error) {
	q := s.Store.Read()
	if h, err = s.see(ctx, q, m, host); err != nil {
		return h, r, err
	}
	r, err = q.GetContainer(ctx, db.GetContainerParams{OrgID: m.Org.ID, HostID: h.ID, Name: name})
	if meta.NotFound(err) {
		err = apperr.New(http.StatusNotFound, "container_not_found", "err.notFound")
	}
	return h, r, err
}

// Container describes one container, also a removed one while its history is kept.
func (s *Service) Container(ctx context.Context, m *core.Membership, host, name string) (Container, error) {
	h, r, err := s.container(ctx, m, host, name)
	if err != nil {
		return Container{}, err
	}
	restarts, err := s.restarts(ctx, m.Org.ID)
	if err != nil {
		return Container{}, err
	}
	joined, err := s.joinedServices(ctx, s.Store.Read(), m.Org.ID)
	if err != nil {
		return Container{}, err
	}
	c, err := containerOf(m, h, r, restarts[spot{h.ID, name}])
	if err != nil {
		return Container{}, err
	}
	c.ServiceID = serviceID(h, r, joined)
	one := []Container{c}
	s.measure(ctx, m, fmt.Sprintf(",host=%q,container=%q", h.Name, name), one)
	return one[0], nil
}

func eventOf(r db.ContainerEvent) Event {
	return Event{core.Millis(r.At), r.Kind, r.Times, r.ExitCode, r.Detail}
}

// Events lists what has happened to a container, the newest first.
func (s *Service) Events(ctx context.Context, m *core.Membership, host, name string) ([]Event, error) {
	h, _, err := s.container(ctx, m, host, name)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Read().ListContainerEvents(ctx, db.ListContainerEventsParams{OrgID: m.Org.ID, HostID: h.ID, Name: name, Limit: maxEvents})
	out := make([]Event, 0, len(rows))
	for _, r := range rows {
		out = append(out, eventOf(r))
	}
	return out, err
}
