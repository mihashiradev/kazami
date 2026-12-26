package hosts

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// SourceSilence is how long a program that sends its data itself may be silent before it has a problem.
const SourceSilence = 10 * time.Minute

// States of a service besides ok, silent and stopped of its containers.
const (
	StatePartial = "partial"
	StateDown    = "down"
)

// Origins of services.
const (
	originContainer = "container"
	originOTLP      = "otlp"
)

// Program is a service: one program, however many containers it has.
type Program struct {
	ID      string  `json:"id" description:"An id that the service had before it was joined or split finds it too"`
	Name    string  `json:"name"`
	Stack   string  `json:"stack" description:"Project of Compose, stack of Swarm or service.namespace"`
	Project *string `json:"project"`
	Origin  string  `json:"origin" enum:"container,otlp" description:"otlp is a program that sends its data itself, and nobody knows its containers"`
	Swarm   bool    `json:"swarm" description:"A service of Swarm: its hosts are one by themselves"`
	Joined  bool    `json:"joined" description:"A person has joined the same services of different hosts"`
	Twins   int     `json:"twins" description:"How many other services of the project have the same name and stack on other hosts"`
	State   string  `json:"state" enum:"ok,partial,down,silent,stopped"`

	Hosts      []string         `json:"hosts"`
	Containers []ProgramPart    `json:"containers"`
	Running    int              `json:"running" description:"Containers that work well"`
	Total      int              `json:"total" description:"Containers without those that a person has stopped, or instances"`
	Images     []string         `json:"images"`
	Instances  []Instance       `json:"instances" description:"What a program that sends its data itself has called its instances"`
	Sources    []ProgramSource  `json:"sources" description:"Where its data comes from besides the agent, if the caller may see sources"`
	Restarts   int64            `json:"restarts" description:"In the last hour"`
	Metrics    ContainerMetrics `json:"metrics" description:"The sum of all containers"`
	Requests   Requests         `json:"requests"`

	jobs     []string // service.name with its namespace, as in the label job
	keys     []string // all ids that lead here
	host     string   // id of the first host
	group    string
	lastSeen int64
}

// ProgramPart is a container of a service.
type ProgramPart struct {
	Host string `json:"host"`
	Name string `json:"name"`
}

// Instance is a running program by its own words.
type Instance struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ProgramSource is a source of data of a service.
type ProgramSource struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind" enum:"otlp,scrape"`
	Job  string `json:"job" description:"The label job of its metrics"`
	// Service is the name in the logs.
	Service string `json:"service" description:"The name of the program in logs, for otlp"`
}

// Requests are the present values of HTTP metrics of OpenTelemetry; null means that there are none.
type Requests struct {
	Rate    *float64 `json:"rate" description:"Per second"`
	Errors  *float64 `json:"errors" description:"Percent of answers 5xx"`
	Latency *float64 `json:"latency" description:"p95, seconds"`
}

func programID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// ownID is the service of a container on one host, sharedID is the service of all hosts of a project.
func ownID(hostID, group string) string { return programID("host", hostID, group) }
func sharedID(project *string, group string) string {
	return programID("project", textOf(project), group)
}

// shared is a service of a project by its name.
type shared struct{ project, group string }

func (s *Service) joinedServices(ctx context.Context, q *db.Queries, org string) (map[shared]bool, error) {
	rows, err := q.ListJoinedServices(ctx, org)
	out := make(map[shared]bool, len(rows))
	for _, r := range rows {
		out[shared{textOf(r.ProjectID), r.Name}] = true
	}
	return out, err
}

func groupOf(r db.Container) string {
	return agentproto.GroupOf(r.Name, r.ComposeProject, r.ComposeService)
}

// serviceID tells which service a container belongs to.
func serviceID(h db.Host, r db.Container, joined map[shared]bool) string {
	group := groupOf(r)
	if r.Swarm || joined[shared{textOf(h.ProjectID), group}] {
		return sharedID(h.ProjectID, group)
	}
	return ownID(h.ID, group)
}

// fleet is what services are made of, as far as the caller may see it.
type fleet struct {
	hosts    map[string]db.Host
	rows     []db.Container
	restarts map[spot]db.CountRestartsRow
	joined   map[shared]bool
}

func (s *Service) fleet(ctx context.Context, m *core.Membership) (*fleet, error) {
	if !anywhere(m) {
		return nil, forbidden(authz.Read)
	}
	q := s.Store.Read()
	list, err := q.ListHosts(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	f := &fleet{hosts: map[string]db.Host{}}
	for _, h := range list {
		if may(m, h.ProjectID, authz.Read) {
			f.hosts[h.ID] = h
		}
	}
	gone := s.Now().Add(-failedStays).UnixMilli()
	if f.rows, err = q.ListContainers(ctx, db.ListContainersParams{OrgID: m.Org.ID, RemovedAt: &gone}); err != nil {
		return nil, err
	}
	f.rows = slices.DeleteFunc(f.rows, func(r db.Container) bool {
		_, ok := f.hosts[r.HostID]
		return !ok || r.RemovedAt != nil && !failed(r)
	})
	slices.SortStableFunc(f.rows, func(a, b db.Container) int {
		return cmp.Or(strings.Compare(f.hosts[a.HostID].Name, f.hosts[b.HostID].Name), strings.Compare(a.Name, b.Name))
	})
	if f.restarts, err = s.restarts(ctx, m.Org.ID); err != nil {
		return nil, err
	}
	f.joined, err = s.joinedServices(ctx, q, m.Org.ID)
	return f, err
}

func addOnce(list []string, v string) []string {
	if v == "" || slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

// stateOfAll sums up the containers of a service. A silent host is a trouble of the host, and a
// program that does not pass its check is still alive.
func stateOfAll(states []string) string {
	n := map[string]int{}
	for _, state := range states {
		n[state]++
	}
	known := len(states) - n[StateSilent] - n[StateStopped]
	switch bad := n[StateUnhealthy] + n[StateRestarting] + n[StateExited]; {
	case known == 0 && n[StateSilent] > 0:
		return StateSilent
	case known == 0:
		return StateStopped
	case bad == 0:
		return StateOK
	case bad == known && n[StateUnhealthy] == 0:
		return StateDown
	}
	return StatePartial
}

// fromContainers makes services of containers.
func (f *fleet) fromContainers() []*Program {
	byID := map[string]*Program{}
	var out []*Program
	rows := map[string][]db.Container{}
	for _, r := range f.rows {
		h := f.hosts[r.HostID]
		id := serviceID(h, r, f.joined)
		rows[id] = append(rows[id], r)
		if byID[id] != nil {
			continue
		}
		group := groupOf(r)
		p := &Program{
			ID: id, Name: cmp.Or(r.ComposeService, r.Name), Stack: r.ComposeProject, Project: h.ProjectID, Origin: originContainer, Swarm: r.Swarm,
			Joined: !r.Swarm && f.joined[shared{textOf(h.ProjectID), group}], host: h.ID, group: group,
		}
		byID[id] = p
		out = append(out, p)
	}
	twins := map[shared]int{}
	for _, p := range out {
		list := rows[p.ID]
		if slices.ContainsFunc(list, func(r db.Container) bool { return r.RemovedAt == nil }) {
			list = slices.DeleteFunc(list, func(r db.Container) bool { return r.RemovedAt != nil })
		}
		var states []string
		for _, r := range list {
			h, n := f.hosts[r.HostID], f.restarts[spot{r.HostID, r.Name}]
			state := stateOf(r, n.Recent)
			if blind(h) && r.RemovedAt == nil {
				state = StateSilent
			}
			states = append(states, state)
			p.Restarts += n.Total
			p.Hosts, p.Images = addOnce(p.Hosts, h.Name), addOnce(p.Images, r.Image)
			p.Containers = append(p.Containers, ProgramPart{h.Name, r.Name})
			p.keys = addOnce(addOnce(p.keys, ownID(h.ID, p.group)), sharedID(h.ProjectID, p.group))
			switch state {
			case StateOK:
				p.Running++
				p.Total++
			case StateStopped:
			default:
				p.Total++
			}
		}
		if p.Total == 0 {
			p.Total = len(list)
		}
		p.State = stateOfAll(states)
		if !p.Swarm {
			twins[shared{textOf(p.Project), p.group}]++
		}
	}
	for _, p := range out {
		if !p.Swarm {
			p.Twins = twins[shared{textOf(p.Project), p.group}] - 1
		}
	}
	return out
}

// linked finds the service that a source belongs to, nil if there is none.
func (f *fleet) linked(list []*Program, project *string, hostID, group string) *Program {
	h, ok := f.hosts[hostID]
	if !ok || group == "" || textOf(h.ProjectID) != textOf(project) {
		return nil
	}
	own, all := ownID(h.ID, group), sharedID(h.ProjectID, group)
	var other *Program
	for _, p := range list {
		if p.Origin != originContainer {
			continue
		}
		if slices.Contains(p.keys, own) {
			return p
		}
		if p.Swarm && p.ID == all { // Swarm has moved it to another host
			other = p
		}
	}
	return other
}

// jobOf is the label job of a program that sends its data itself.
func jobOf(namespace, name string) string {
	if namespace == "" {
		return name
	}
	return namespace + "/" + name
}

// nameOTLP reads the names of a program from the identity of its source: a key, a namespace and a name.
func nameOTLP(identity string) (namespace, name string) {
	_, rest, _ := strings.Cut(identity, "|")
	namespace, name, _ = strings.Cut(rest, "|")
	return namespace, name
}

const unknownProgram = "unknown_service" // it has not told its name

// programs lists the services that the caller may see.
func (s *Service) programs(ctx context.Context, m *core.Membership) ([]*Program, *fleet, error) {
	f, err := s.fleet(ctx, m)
	if err != nil {
		return nil, nil, err
	}
	out := f.fromContainers()
	q := s.Store.Read()
	targets, err := q.ListServiceTargets(ctx, m.Org.ID)
	if err != nil {
		return nil, nil, err
	}
	sources := func(project *string) bool {
		if project == nil {
			return m.Perms.Allow(authz.Sources, authz.Read)
		}
		return m.InProject(*project).Allow(authz.Sources, authz.Read)
	}
	for _, r := range targets {
		// The target may belong to another project, then its data is not here.
		if p := f.linked(out, r.ProjectID, textOf(r.HostID), r.Container); p != nil && sources(r.ProjectID) {
			p.Sources = append(p.Sources, ProgramSource{ID: r.ID, Name: r.Name, Kind: "scrape", Job: r.Name})
		}
	}
	rows, err := q.ListPrograms(ctx, m.Org.ID)
	if err != nil {
		return nil, nil, err
	}
	now := s.Now()
	for _, r := range rows {
		if !may(m, r.ProjectID, authz.Read) {
			continue
		}
		namespace, name := nameOTLP(r.Identity)
		if name == "" || strings.HasPrefix(name, unknownProgram) {
			continue
		}
		job := jobOf(namespace, name)
		p := f.linked(out, r.ProjectID, textOf(r.HostID), r.Container)
		if p == nil {
			id := programID("otlp", *r.ProjectID, job)
			if i := slices.IndexFunc(out, func(p *Program) bool { return p.ID == id }); i >= 0 {
				p = out[i]
			} else {
				p = &Program{ID: id, Name: name, Stack: namespace, Project: r.ProjectID, Origin: originOTLP, Total: 1}
				out = append(out, p)
			}
		}
		p.keys, p.jobs = addOnce(p.keys, programID("otlp", *r.ProjectID, job)), addOnce(p.jobs, job)
		if sources(r.ProjectID) {
			p.Sources = append(p.Sources, ProgramSource{ID: r.ID, Name: r.Name, Kind: "otlp", Job: job, Service: name})
		}
		if p.Origin == originOTLP {
			if r.PausedAt == nil && r.LastSeen != nil {
				p.lastSeen = max(p.lastSeen, *r.LastSeen)
			}
			p.State = StateSilent
			if p.lastSeen > now.Add(-SourceSilence).UnixMilli() {
				p.State, p.Running = StateOK, 1
			}
			if len(p.Instances) == 0 {
				var about map[string]string
				if json.Unmarshal([]byte(r.Resource), &about) == nil && about["service.instance.id"] != "" {
					p.Instances = []Instance{{about["service.instance.id"], about["service.version"]}}
				}
			}
		}
	}
	for _, p := range out {
		p.Hosts, p.Images, p.Containers = filled(p.Hosts), filled(p.Images), filled(p.Containers)
		p.Instances, p.Sources = filled(p.Instances), filled(p.Sources)
	}
	return out, f, nil
}

// filled makes an empty list of nil, so that it is [] in JSON.
func filled[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

func plus(to **float64, v float64) {
	if *to != nil {
		v += **to
	}
	*to = &v
}

const (
	httpRequests = "http_server_request_duration_seconds"
	// Programs send their metrics once a minute, so there are a few of them in this time.
	httpWindow = "5m"
	instances  = "3m"
)

// gauge adds the present values.
func (s *Service) gauge(ctx context.Context, m *core.Membership, f *fleet, list []*Program) error {
	parts := map[spot]*Program{}
	jobs := map[shared]*Program{}
	for _, p := range list {
		for _, c := range p.Containers {
			parts[spot{c.Host, c.Name}] = p
		}
		for _, job := range p.jobs {
			jobs[shared{textOf(p.Project), job}] = p
		}
	}
	if len(parts) > 0 {
		var boxes []Container
		for _, r := range f.rows {
			if r.RemovedAt == nil {
				boxes = append(boxes, Container{Host: f.hosts[r.HostID].Name, Name: r.Name, Status: r.State})
			}
		}
		s.measure(ctx, m, "", boxes)
		for _, c := range boxes {
			p := parts[spot{c.Host, c.Name}]
			if p == nil {
				continue
			}
			for _, v := range []struct{ from, to **float64 }{{&c.Metrics.CPU, &p.Metrics.CPU}, {&c.Metrics.Memory, &p.Metrics.Memory}, {&c.Metrics.MemoryLimit, &p.Metrics.MemoryLimit}} {
				if *v.from != nil {
					plus(v.to, **v.from)
				}
			}
		}
	}
	if len(jobs) == 0 {
		return ctx.Err()
	}
	read := func(query string, use func(p *Program, labels map[string]string, v float64)) {
		for _, v := range s.latest(ctx, m, query) {
			if p := jobs[shared{v.Labels["project"], v.Labels["job"]}]; p != nil {
				use(p, v.Labels, v.V)
			}
		}
	}
	rate := func(filter string) string {
		return fmt.Sprintf(`sum by (project, job) (rate(%s_count%s[%s]))`, httpRequests, filter, httpWindow)
	}
	failed := map[*Program]float64{}
	read(rate(""), func(p *Program, _ map[string]string, v float64) { plus(&p.Requests.Rate, v) })
	read(rate(`{http_response_status_code=~"5.."}`), func(p *Program, _ map[string]string, v float64) { failed[p] += v })
	for _, p := range jobs {
		if all := p.Requests.Rate; all != nil && *all > 0 {
			share := failed[p] / *all * 100
			p.Requests.Errors = &share
		}
	}
	read(fmt.Sprintf(`histogram_quantile(0.95, sum by (le, project, job) (rate(%s_bucket[%s])))`, httpRequests, httpWindow), func(p *Program, _ map[string]string, v float64) {
		if p.Requests.Latency == nil || *p.Requests.Latency < v {
			p.Requests.Latency = &v
		}
	})
	found := map[*Program][]Instance{}
	read(fmt.Sprintf(`last_over_time(target_info[%s])`, instances), func(p *Program, ls map[string]string, _ float64) {
		one := Instance{ls["instance"], ls["service_version"]}
		if one.Name != "" && !slices.ContainsFunc(found[p], func(i Instance) bool { return i.Name == one.Name }) {
			found[p] = append(found[p], one)
		}
	})
	for p, list := range found {
		slices.SortFunc(list, func(a, b Instance) int { return strings.Compare(a.Name, b.Name) })
		p.Instances = list
		if p.Origin == originOTLP && p.State == StateOK {
			p.Running, p.Total = len(list), len(list)
		}
	}
	return ctx.Err()
}

func values(list []*Program) []Program {
	out := make([]Program, 0, len(list))
	for _, p := range list {
		out = append(out, *p)
	}
	return out
}

// Programs lists the services that the caller may see.
func (s *Service) Programs(ctx context.Context, m *core.Membership) ([]Program, error) {
	list, f, err := s.programs(ctx, m)
	if err == nil {
		err = s.gauge(ctx, m, f, list)
	}
	return values(list), err
}

// ProgramList is Programs without the present values of metrics.
func (s *Service) ProgramList(ctx context.Context, m *core.Membership) ([]Program, error) {
	list, _, err := s.programs(ctx, m)
	return values(list), err
}

func findProgram(list []*Program, id string) *Program {
	for _, by := range []func(*Program) bool{
		func(p *Program) bool { return p.ID == id },
		func(p *Program) bool { return slices.Contains(p.keys, id) },
	} {
		if i := slices.IndexFunc(list, by); i >= 0 {
			return list[i]
		}
	}
	return nil
}

func noService() error {
	return apperr.New(http.StatusNotFound, "service_not_found", "err.notFound")
}

// Program describes one service.
func (s *Service) Program(ctx context.Context, m *core.Membership, id string) (Program, error) {
	list, f, err := s.programs(ctx, m)
	if err != nil {
		return Program{}, err
	}
	p := findProgram(list, id)
	if p == nil {
		return Program{}, noService()
	}
	err = s.gauge(ctx, m, f, []*Program{p})
	return *p, err
}

// ProgramEvent is something that has happened to a container of a service.
type ProgramEvent struct {
	Host      string `json:"host"`
	Container string `json:"container"`
	Event
}

// ProgramEvents lists what has happened to the containers of a service, the newest first.
func (s *Service) ProgramEvents(ctx context.Context, m *core.Membership, id string) ([]ProgramEvent, error) {
	list, f, err := s.programs(ctx, m)
	if err != nil {
		return nil, err
	}
	p := findProgram(list, id)
	if p == nil {
		return nil, noService()
	}
	ids := map[string]string{}
	for id, h := range f.hosts {
		ids[h.Name] = id
	}
	out := []ProgramEvent{}
	for _, c := range p.Containers {
		rows, err := s.Store.Read().ListContainerEvents(ctx, db.ListContainerEventsParams{OrgID: m.Org.ID, HostID: ids[c.Host], Name: c.Name, Limit: maxEvents})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out = append(out, ProgramEvent{c.Host, c.Name, eventOf(r)})
		}
	}
	slices.SortStableFunc(out, func(a, b ProgramEvent) int { return b.At.Compare(a.At) })
	return out[:min(len(out), maxEvents)], nil
}

// Join makes one service of the services with the same name on the hosts of a project, or takes them
// apart again.
func (s *Service) Join(ctx context.Context, who *core.Identity, m *core.Membership, id string, joined bool) (Program, error) {
	list, _, err := s.programs(ctx, m)
	if err != nil {
		return Program{}, err
	}
	p := findProgram(list, id)
	switch {
	case p == nil:
		return Program{}, noService()
	case !may(m, p.Project, authz.Write):
		return Program{}, forbidden(authz.Write)
	case p.Origin != originContainer || p.Swarm:
		return Program{}, apperr.Field("joined", "err.value")
	case p.Joined == joined:
		return s.Program(ctx, m, p.ID)
	}
	action := audit.JoinServices
	if !joined {
		action = audit.SplitServices
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		var err error
		if joined {
			err = q.JoinServices(ctx, db.JoinServicesParams{OrgID: m.Org.ID, ProjectID: p.Project, Name: p.group})
		} else {
			err = q.SplitServices(ctx, db.SplitServicesParams{OrgID: m.Org.ID, ProjectID: p.Project, Name: p.group})
		}
		if err != nil {
			return err
		}
		return s.recordProgram(ctx, q, who, m, action, p, nil)
	})
	if err != nil {
		return Program{}, err
	}
	s.publish(live.Containers, m.Org.ID, p.Project)
	return s.Program(ctx, m, ownID(p.host, p.group))
}

func (s *Service) recordProgram(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action string, p *Program, diff map[string]audit.Change) error {
	params := map[string]any{}
	if p.Project != nil {
		params["project"] = *p.Project
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: "service", TargetID: p.ID, TargetName: p.Name, Params: params, Diff: diff,
	})
}

// Link tells which containers a program that sends its data itself works in. An empty id means that
// they are not known. The hub does not change this choice.
func (s *Service) Link(ctx context.Context, who *core.Identity, m *core.Membership, sourceID, id string) (Program, error) {
	list, _, err := s.programs(ctx, m)
	if err != nil {
		return Program{}, err
	}
	// Whoever does not see sources does not find it here.
	i := slices.IndexFunc(list, func(p *Program) bool {
		return slices.ContainsFunc(p.Sources, func(src ProgramSource) bool { return src.ID == sourceID && src.Kind == "otlp" })
	})
	if i < 0 {
		return Program{}, apperr.NotFound()
	}
	was := list[i]
	if !m.InProject(textOf(was.Project)).Allow(authz.Sources, authz.Write) {
		return Program{}, apperr.Forbidden("sources:write")
	}
	link := db.LinkSourceParams{Linked: true, OrgID: m.Org.ID, ID: sourceID}
	next := ""
	if id != "" {
		to := findProgram(list, id)
		if to == nil || to.Origin != originContainer || textOf(to.Project) != textOf(was.Project) {
			return Program{}, apperr.Field("service", "err.value")
		}
		link.HostID, link.Container, next = &to.host, to.group, to.Name
	}
	before := ""
	if was.Origin == originContainer {
		before = was.Name
	}
	src := was.Sources[slices.IndexFunc(was.Sources, func(src ProgramSource) bool { return src.ID == sourceID })]
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := q.LinkSource(ctx, link); err != nil {
			return err
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{
			OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.LinkSource, TargetKind: "source", TargetID: src.ID, TargetName: src.Name,
			Params: map[string]any{"project": textOf(was.Project)}, Diff: map[string]audit.Change{"service": {From: before, To: next}},
		})
	})
	if err != nil {
		return Program{}, err
	}
	s.publish(live.Containers, m.Org.ID, was.Project)
	if id != "" {
		return s.Program(ctx, m, id)
	}
	return s.Program(ctx, m, programID("otlp", textOf(was.Project), src.Job))
}
