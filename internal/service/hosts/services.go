package hosts

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/presets"
	"github.com/mihashiradev/kazami/internal/programs"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/store/meta"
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
	originProgram   = "program"
)

// typeNone is a choice: the program has no type, whatever its image tells.
const typeNone = "none"

// Program is a service: one program, however many containers it has.
type Program struct {
	ID      string  `json:"id" description:"An id that the service had before it was joined or split finds it too"`
	Name    string  `json:"name"`
	Stack   string  `json:"stack" description:"Project of Compose, stack of Swarm, namespace of Kubernetes or service.namespace"`
	Project *string `json:"project"`
	Origin  string  `json:"origin" enum:"container,otlp,program" description:"otlp is a program that sends its data itself, and nobody knows its containers; program works on a host without a container and was added by hand"`
	Swarm   bool    `json:"swarm" description:"A service of Swarm: its hosts are one by themselves"`
	Kube    bool    `json:"kubernetes" description:"A program of Kubernetes, the same as with Swarm"`
	Joined  bool    `json:"joined" description:"A person has joined the same services of different hosts"`
	Twins   int     `json:"twins" description:"How many other services of the project have the same name and stack on other hosts"`
	Type    string  `json:"type" enum:",postgres,mysql,redis,nginx" description:"What the program is, if Kazami knows it: by the choice of a person, the label kazami.type or the image"`
	Chosen  bool    `json:"typeChosen" description:"A person has chosen the type or told that there is none"`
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
	Numbers    []ProgramNumber  `json:"numbers" description:"The main numbers of a program of a known type; the list of services has only the first two"`

	jobs     []string // service.name with its namespace, as in the label job
	reads    []reading
	label    string   // kazami.type
	keys     []string // all ids that lead here
	host     string   // id of the first host
	cluster  string   // id
	group    string
	lastSeen int64
}

// reading is whose metrics a source brings. Programs on different hosts may have the same name, so
// the host tells them apart; it is empty if the hub reads the source.
type reading struct{ job, host string }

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
	// The rest is for scrape.
	Type   string     `json:"type" enum:",postgres,mysql,redis,nginx" description:"The agent reads the program itself; empty for an address with metrics"`
	Host   string     `json:"host" description:"Whose agent reads it, empty for the hub"`
	LastAt *time.Time `json:"lastAt" description:"The last reading, for scrape"`
	Code   string     `json:"code" description:"Why the last reading failed, as in the source"`
	Paused bool       `json:"paused"`
}

// ProgramNumber is a main number of a program of a known type.
type ProgramNumber struct {
	Key   string   `json:"key"`
	Value *float64 `json:"value"`
	Max   *float64 `json:"max" description:"The limit, null if there is none"`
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

// kubeID is the service of a cluster of Kubernetes: two clusters often have the same names in them.
func kubeID(project *string, uid, group string) string {
	return programID("kubernetes", textOf(project), uid, group)
}

// clustered reports whether a cluster decides where the service works.
func (p *Program) clustered() bool { return p.Swarm || p.Kube }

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
	if r.Pod != "" {
		return kubeID(h.ProjectID, h.NodeCluster, group)
	}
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
	types    map[shared]string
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
	if f.joined, err = s.joinedServices(ctx, q, m.Org.ID); err != nil {
		return nil, err
	}
	types, err := q.ListServiceTypes(ctx, m.Org.ID)
	f.types = make(map[shared]string, len(types))
	for _, t := range types {
		f.types[shared{textOf(t.ProjectID), t.Name}] = t.Type
	}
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
			ID: id, Name: cmp.Or(r.ComposeService, r.Name), Stack: r.ComposeProject, Project: h.ProjectID, Origin: originContainer, Swarm: r.Swarm, Kube: r.Pod != "",
			Joined: !r.Swarm && r.Pod == "" && f.joined[shared{textOf(h.ProjectID), group}], host: h.ID, group: group,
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
			p.label = cmp.Or(p.label, r.Type)
			p.Hosts, p.Images = addOnce(p.Hosts, h.Name), addOnce(p.Images, r.Image)
			p.Containers = append(p.Containers, ProgramPart{h.Name, r.Name})
			p.keys = addOnce(p.keys, ownID(h.ID, p.group))
			if !p.Kube { // another cluster may have the same one
				p.keys = addOnce(p.keys, sharedID(h.ProjectID, p.group))
			}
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
		p.recognize(f)
		if !p.clustered() {
			twins[shared{textOf(p.Project), p.group}]++
		}
	}
	for _, p := range out {
		if !p.clustered() {
			p.Twins = twins[shared{textOf(p.Project), p.group}] - 1
		}
	}
	return out
}

// recognize tells what the program is: a person knows it best, then its label, then the image.
func (p *Program) recognize(f *fleet) {
	p.Type = f.types[shared{textOf(p.Project), p.group}]
	if p.Chosen = p.Type != ""; !p.Chosen {
		if p.Type = p.label; p.Type == "" && len(p.Images) > 0 {
			p.Type = programs.OfImage(p.Images[0])
		}
	}
	if p.Type == typeNone {
		p.Type = ""
	}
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
		if p.Swarm && p.ID == all || p.Kube && p.ID == kubeID(h.ProjectID, h.NodeCluster, group) { // it was moved to another host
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
	out, err := s.fromClusters(ctx, m, f, f.fromContainers())
	if err != nil {
		return nil, nil, err
	}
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
	now := s.Now()
	for _, r := range targets {
		src, t := r.Source, r.ScrapeTarget
		if !may(m, src.ProjectID, authz.Read) {
			continue
		}
		hostID, group := t.HostID, t.Container
		if src.Linked && src.Container != "" { // an exporter: its metrics are about another service
			hostID, group = src.HostID, src.Container
		}
		// The target may belong to another project, then its data is not here.
		p := f.linked(out, src.ProjectID, textOf(hostID), group)
		if h, ok := f.hosts[textOf(t.HostID)]; p == nil && group == "" && t.Type != "" && ok {
			p = byHand(src, t, h, now)
			out = append(out, p)
		}
		if p == nil {
			continue
		}
		p.reads = append(p.reads, reading{src.Name, f.hosts[textOf(t.HostID)].Name})
		if sources(src.ProjectID) {
			p.Sources = append(p.Sources, ProgramSource{
				ID: src.ID, Name: src.Name, Kind: "scrape", Job: src.Name, Type: t.Type, Host: f.hosts[textOf(t.HostID)].Name, LastAt: core.MillisPtr(t.LastAt), Code: t.LastCode, Paused: src.PausedAt != nil,
			})
		}
	}
	rows, err := q.ListPrograms(ctx, m.Org.ID)
	if err != nil {
		return nil, nil, err
	}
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
		p.Instances, p.Sources, p.Numbers = filled(p.Instances), filled(p.Sources), filled(p.Numbers)
	}
	return out, f, nil
}

// byHand makes a service of a program that works on a host without a container.
func byHand(src db.Source, t db.ScrapeTarget, h db.Host, now time.Time) *Program {
	p := &Program{
		ID: programID("program", src.ID), Name: src.Name, Project: src.ProjectID, Origin: originProgram, Type: t.Type, Hosts: []string{h.Name}, Total: 1, host: h.ID,
	}
	stale := now.Add(-2*time.Minute - 2*time.Duration(t.IntervalS)*time.Second).UnixMilli()
	switch {
	case src.PausedAt != nil:
		p.State = StateStopped
	case blind(h) || t.LastAt == nil || *t.LastAt < stale:
		p.State = StateSilent
	case t.LastCode == "" || t.LastCode == agentproto.ScrapeGrant:
		p.State, p.Running = StateOK, 1
	case slices.Contains(unanswered, t.LastCode):
		p.State = StateDown
	default: // it works, but does not let the agent in
		p.State = StateSilent
	}
	return p
}

// unanswered are the results of a reading that mean that the program does not work.
var unanswered = []string{agentproto.ScrapeRefused, agentproto.ScrapeTimeout, agentproto.ScrapeDNS}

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
	s.count(ctx, m, list)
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
	failed := map[*Program]float64{}
	read(presets.Requests("project, job", httpWindow), func(p *Program, _ map[string]string, v float64) { plus(&p.Requests.Rate, v) })
	read(presets.Failed("project, job", httpWindow), func(p *Program, _ map[string]string, v float64) { failed[p] += v })
	for _, p := range jobs {
		if all := p.Requests.Rate; all != nil && *all > 0 {
			share := failed[p] / *all * 100
			p.Requests.Errors = &share
		}
	}
	read(presets.Latency("project, job", httpWindow), func(p *Program, _ map[string]string, v float64) {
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

// inList is how many main numbers the list of services shows.
const inList = 2

// numbersWindow has a few readings: agents read a program every 15–60 seconds.
const numbersWindow = "2m"

// count adds the main numbers of programs of known types: all of them for one service, and the first
// ones for a list.
func (s *Service) count(ctx context.Context, m *core.Membership, list []*Program) {
	byType := map[string][]*Program{}
	for _, p := range list {
		if p.Type != "" && len(p.reads) > 0 {
			byType[p.Type] = append(byType[p.Type], p)
		}
	}
	for name, some := range byType {
		numbers := programs.Find(name).Numbers
		filter := ""
		if len(list) == 1 {
			quoted := make([]string, len(some[0].reads))
			for i, r := range some[0].reads {
				quoted[i] = regexp.QuoteMeta(r.job)
			}
			filter = "job=~" + strconv.Quote(strings.Join(quoted, "|"))
		} else {
			numbers = numbers[:min(len(numbers), inList)]
		}
		read := func(expr string) []telemetry.Value {
			if expr == "" {
				return nil
			}
			return s.latest(ctx, m, programs.Query(expr, filter, "by (project, job, host)", numbersWindow))
		}
		add := func(to **float64, p *Program, from []telemetry.Value) (n int) {
			for _, v := range from {
				if v.Labels["project"] == textOf(p.Project) && slices.ContainsFunc(p.reads, func(r reading) bool { return r.job == v.Labels["job"] && (r.host == "" || r.host == v.Labels["host"]) }) {
					plus(to, v.V)
					n++
				}
			}
			return n
		}
		for _, n := range numbers {
			now, limits := read(n.Expr), read(n.Max)
			for _, p := range some {
				one := ProgramNumber{Key: n.Key}
				if seen := add(&one.Value, p, now); seen > 1 && n.Format == "percent" {
					*one.Value /= float64(seen)
				}
				add(&one.Max, p, limits)
				p.Numbers = append(p.Numbers, one)
			}
		}
	}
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
	case p.Origin != originContainer || p.clustered():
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

// Chosen types besides the known ones.
const typeAuto = "auto"

// SetType tells what a program is, if its image does not tell it: a known type, none, or auto to
// forget the choice. It is for all services with this name in the project.
func (s *Service) SetType(ctx context.Context, who *core.Identity, m *core.Membership, id, name string) (Program, error) {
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
	case p.Origin != originContainer || name != typeAuto && knownType(name) == "":
		return Program{}, apperr.Field("type", "err.value")
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := q.ClearServiceType(ctx, db.ClearServiceTypeParams{OrgID: m.Org.ID, ProjectID: p.Project, Name: p.group}); err != nil {
			return err
		}
		if name != typeAuto {
			if err := q.AddServiceType(ctx, db.AddServiceTypeParams{OrgID: m.Org.ID, ProjectID: p.Project, Name: p.group, Type: name}); err != nil {
				return err
			}
		}
		return s.recordProgram(ctx, q, who, m, audit.ServiceType, p, map[string]audit.Change{"type": {From: p.Type, To: name}})
	})
	if err != nil {
		return Program{}, err
	}
	s.publish(live.Containers, m.Org.ID, p.Project)
	return s.Program(ctx, m, p.ID)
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

// Link tells which containers a program that sends its data itself works in, or which service the
// metrics of an exporter are about. An empty id means that they are not known. The hub does not
// change this choice.
func (s *Service) Link(ctx context.Context, who *core.Identity, m *core.Membership, sourceID, id string) (Program, error) {
	list, _, err := s.programs(ctx, m)
	if err != nil {
		return Program{}, err
	}
	// Whoever does not see sources does not find it here.
	row, err := s.Store.Read().GetSource(ctx, db.GetSourceParams{OrgID: m.Org.ID, ID: sourceID})
	if err != nil && !meta.NotFound(err) {
		return Program{}, err
	}
	perms := m.InProject(textOf(row.ProjectID))
	switch {
	case err != nil || row.ProjectID == nil || !may(m, row.ProjectID, authz.Read) || !perms.Allow(authz.Sources, authz.Read):
		return Program{}, apperr.NotFound()
	case !perms.Allow(authz.Sources, authz.Write):
		return Program{}, apperr.Forbidden("sources:write")
	}
	var was *Program // an exporter may belong to no service
	if i := slices.IndexFunc(list, func(p *Program) bool {
		return slices.ContainsFunc(p.Sources, func(src ProgramSource) bool { return src.ID == sourceID })
	}); i >= 0 {
		was = list[i]
	}
	switch row.Kind {
	case "otlp":
		if was == nil {
			return Program{}, apperr.NotFound()
		}
	case "scrape":
		t, err := s.Store.Read().GetScrapeTarget(ctx, db.GetScrapeTargetParams{OrgID: m.Org.ID, SourceID: sourceID})
		if err != nil {
			return Program{}, err
		}
		if t.Type != "" || was == nil && id == "" {
			return Program{}, apperr.Field("service", "err.value") // the agent reads the program itself
		}
	default:
		return Program{}, apperr.NotFound()
	}
	link := db.LinkSourceParams{Linked: true, OrgID: m.Org.ID, ID: sourceID}
	next := ""
	if id != "" {
		to := findProgram(list, id)
		if to == nil || to.Origin != originContainer || textOf(to.Project) != textOf(row.ProjectID) {
			return Program{}, apperr.Field("service", "err.value")
		}
		link.HostID, link.Container, next = &to.host, to.group, to.Name
	}
	before := ""
	if was != nil && was.Origin == originContainer {
		before = was.Name
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := q.LinkSource(ctx, link); err != nil {
			return err
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{
			OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.LinkSource, TargetKind: "source", TargetID: row.ID, TargetName: row.Name,
			Params: map[string]any{"project": *row.ProjectID}, Diff: map[string]audit.Change{"service": {From: before, To: next}},
		})
	})
	if err != nil {
		return Program{}, err
	}
	s.publish(live.Containers, m.Org.ID, row.ProjectID)
	switch {
	case id != "":
		return s.Program(ctx, m, id)
	case row.Kind == "scrape":
		return s.Program(ctx, m, was.ID)
	}
	namespace, name := nameOTLP(row.Identity)
	return s.Program(ctx, m, programID("otlp", *row.ProjectID, jobOf(namespace, name)))
}
