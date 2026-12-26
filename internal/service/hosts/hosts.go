// Package hosts is the registry of machines where agents run.
package hosts

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

const (
	// Interval is how often an agent sends its report.
	Interval = 30 * time.Second
	// silence is how long a host may be silent before it is considered offline.
	silence = 3 * Interval
)

// fresh is how old a value may be to be called the present one.
const fresh = "2m"

// Telemetry reads metrics.
type Telemetry interface {
	Latest(ctx context.Context, m *core.Membership, query string) ([]telemetry.Value, error)
}

// Service keeps the registry.
type Service struct {
	*core.Core
	telemetry Telemetry
	bus       *live.Bus
	started   time.Time
	orders    *orders
}

// New makes the service.
func New(c *core.Core, t Telemetry, bus *live.Bus) *Service {
	return &Service{Core: c, telemetry: t, bus: bus, started: c.Now(), orders: newOrders()}
}

// Host is a machine with an agent.
type Host struct {
	ID            string     `json:"id" description:"Never changes, unlike the name"`
	Name          string     `json:"name" description:"The label host of its metrics"`
	Hostname      string     `json:"hostname" description:"What the agent calls itself; differs from the name if two hosts have the same one"`
	Project       *string    `json:"project"`
	UnknownHint   string     `json:"unknownProject" description:"KAZAMI_PROJECT of the agent if there is no such project"`
	Online        bool       `json:"online"`
	StatusSince   time.Time  `json:"statusSince" description:"When it came online, or when it was seen last"`
	LastSeenAt    time.Time  `json:"lastSeenAt"`
	LastMetricsAt *time.Time `json:"lastMetricsAt"`
	FirstSeenAt   time.Time  `json:"firstSeenAt"`
	BootAt        *time.Time `json:"bootAt"`
	OS            string     `json:"os"`
	Kernel        string     `json:"kernel"`
	Arch          string     `json:"arch"`
	CPUModel      string     `json:"cpuModel"`
	CPUCores      int64      `json:"cpuCores"`
	MemoryBytes   int64      `json:"memoryBytes"`
	IPs           []string   `json:"ips"`
	Tags          []string   `json:"tags"`
	AgentVersion  string     `json:"agentVersion"`
	DockerVersion string     `json:"dockerVersion" description:"Empty if the agent does not see Docker"`
	InsecureTLS   bool       `json:"insecureTls" description:"The agent does not check the certificate of the hub"`
	Actions       bool       `json:"actions" description:"The agent was started with the permission to start and stop containers"`
	Programs      []string   `json:"programs" description:"Types of programs that the agent can read here without an exporter"`
	Scrape        string     `json:"scrape" enum:",on,off" description:"Whether the agent reads /metrics of programs: off if the owner of the machine forbade it, empty if the agent is too old"`
	Containers    Containers `json:"containers"`
	Problems      []Problem  `json:"problems"`
	Metrics       Metrics    `json:"metrics"`
	Logs          Logs       `json:"logs"`
}

// Logs tells what the agent of a host collects.
type Logs struct {
	Containers bool `json:"containers"`
	System     bool `json:"system"`
}

func logsOf(h db.Host) Logs { return Logs{h.LogsContainers, h.LogsSystem} }

// Metrics are the present values of a host; null means that there is no fresh one.
type Metrics struct {
	CPU     *float64 `json:"cpu" description:"Percent"`
	Memory  *float64 `json:"memory" description:"Percent"`
	Disk    *float64 `json:"disk" description:"Percent, of the root file system or of the fullest one if there is no root"`
	Load    *float64 `json:"load" description:"In 1 minute"`
	Network *float64 `json:"network" description:"Bytes per second, in both directions"`
	Celsius *float64 `json:"celsius" description:"Temperature of the processor"`
}

// Containers counts containers of a host.
type Containers struct {
	Running int64 `json:"running"`
	Total   int64 `json:"total"`
	Failing int64 `json:"failing" description:"Unhealthy, failed or in a restart loop"`
}

// Problem tells what does not work in an agent.
type Problem struct {
	Code   string `json:"code" enum:"docker_unavailable,metrics,smart,logs,journal,rejected,buffer_full"`
	Detail string `json:"detail"`
}

func (s *Service) hostOf(r db.Host) (Host, error) {
	h := Host{
		ID: r.ID, Name: r.Name, Hostname: r.Hostname, Project: r.ProjectID, Online: r.Online, StatusSince: core.Millis(r.StatusSince),
		LastSeenAt: core.Millis(r.LastReportAt), Logs: logsOf(r), LastMetricsAt: core.MillisPtr(r.LastSampleAt), FirstSeenAt: core.Millis(r.FirstSeenAt),
		BootAt: core.MillisPtr(r.BootAt), OS: r.Os, Kernel: r.Kernel, Arch: r.Arch, CPUModel: r.CpuModel, CPUCores: r.CpuCores,
		MemoryBytes: r.MemoryBytes, AgentVersion: r.AgentVersion, DockerVersion: r.DockerVersion, InsecureTLS: r.InsecureTls, Actions: r.Actions, Scrape: r.Scrape, Programs: strings.FieldsFunc(r.Programs, func(c rune) bool { return c == ',' }),
		Containers: Containers{Running: r.ContainersRunning, Total: r.ContainersTotal}, IPs: []string{}, Tags: []string{}, Problems: []Problem{},
	}
	if r.ProjectID == nil {
		h.UnknownHint = r.ProjectHint
	}
	for raw, to := range map[string]any{r.Ips: &h.IPs, r.Tags: &h.Tags, r.Problems: &h.Problems} {
		if err := json.Unmarshal([]byte(raw), to); err != nil {
			return h, err
		}
	}
	return h, nil
}

// may reports whether the caller has a right on the hosts of a project, or on those without one.
func may(m *core.Membership, project *string, need authz.Level) bool {
	if project == nil {
		return m.Perms.Allow(authz.Hosts, need)
	}
	return m.InProject(*project).Allow(authz.Hosts, need)
}

func forbidden(need authz.Level) error {
	return apperr.Forbidden(string(authz.Hosts) + ":" + need.String())
}

// anywhere reports whether the caller may look at least at some hosts.
func anywhere(m *core.Membership) bool {
	allowed := may(m, nil, authz.Read)
	for project := range m.Projects {
		allowed = allowed || may(m, &project, authz.Read)
	}
	return allowed
}

// List returns the hosts that the caller may see.
func (s *Service) List(ctx context.Context, m *core.Membership) ([]Host, error) {
	if !anywhere(m) {
		return nil, forbidden(authz.Read)
	}
	rows, err := s.Store.Read().ListHosts(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := []Host{}
	for _, r := range rows {
		if !may(m, r.ProjectID, authz.Read) {
			continue
		}
		h, err := s.hostOf(r)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, s.complete(ctx, m, "", out)
}

// Get describes one host. An old name of a host finds it too.
func (s *Service) Get(ctx context.Context, m *core.Membership, name string) (Host, error) {
	r, err := s.see(ctx, s.Store.Read(), m, name)
	if err != nil {
		return Host{}, err
	}
	h, err := s.hostOf(r)
	if err != nil {
		return Host{}, err
	}
	one := []Host{h}
	err = s.complete(ctx, m, fmt.Sprintf("host=%q", h.Name), one)
	return one[0], err
}

// see finds a host that the caller may look at.
func (s *Service) see(ctx context.Context, q *db.Queries, m *core.Membership, name string) (db.Host, error) {
	h, err := q.GetHostByName(ctx, db.GetHostByNameParams{OrgID: m.Org.ID, Name: name})
	if meta.NotFound(err) {
		h, err = q.FindHostAlias(ctx, db.FindHostAliasParams{OrgID: m.Org.ID, Name: name})
	}
	if meta.NotFound(err) || err == nil && !may(m, h.ProjectID, authz.Read) {
		return h, apperr.NotFound()
	}
	return h, err
}

// find is see for changes.
func (s *Service) find(ctx context.Context, q *db.Queries, m *core.Membership, name string) (db.Host, error) {
	h, err := s.see(ctx, q, m, name)
	if err == nil && !may(m, h.ProjectID, authz.Write) {
		err = forbidden(authz.Write)
	}
	return h, err
}

// latest runs a query for the present values. A list without numbers is better than none, so a
// failure goes only to the log.
func (s *Service) latest(ctx context.Context, m *core.Membership, query string) []telemetry.Value {
	list, err := s.telemetry.Latest(ctx, m, query)
	if err != nil && ctx.Err() == nil {
		s.Log.WarnContext(ctx, "present values are not read", "error", err)
	}
	return list
}

// complete adds the present values and the containers that need attention.
func (s *Service) complete(ctx context.Context, m *core.Membership, filter string, list []Host) error {
	if len(list) == 0 {
		return nil
	}
	restarts, err := s.restarts(ctx, m.Org.ID)
	if err != nil {
		return err
	}
	gone := s.Now().UnixMilli()
	rows, err := s.Store.Read().ListContainers(ctx, db.ListContainersParams{OrgID: m.Org.ID, RemovedAt: &gone})
	if err != nil {
		return err
	}
	failing := map[string]int64{}
	for _, r := range rows {
		switch stateOf(r, restarts[spot{r.HostID, r.Name}].Recent) {
		case StateUnhealthy, StateExited, StateRestarting:
			failing[r.HostID]++
		}
	}
	at := make(map[string]*Metrics, len(list))
	for i := range list {
		h := &list[i]
		h.Containers.Failing = failing[h.ID]
		if h.Online {
			at[h.Name] = &h.Metrics
		}
	}
	and := ""
	if filter != "" {
		and = "," + filter
	}
	root := map[string]bool{}
	for _, v := range s.latest(ctx, m, fmt.Sprintf(`last_over_time({__name__=~"host_cpu_usage_percent|host_memory_usage_percent|host_disk_usage_percent|host_load1"%s}[%s])`, and, fresh)) {
		name := v.Labels["host"]
		to := at[name]
		if to == nil {
			continue
		}
		switch v.Labels["__name__"] {
		case "host_cpu_usage_percent":
			to.CPU = &v.V
		case "host_memory_usage_percent":
			to.Memory = &v.V
		case "host_load1":
			to.Load = &v.V
		case "host_disk_usage_percent":
			if v.Labels["mount"] == "/" {
				root[name], to.Disk = true, &v.V
			} else if !root[name] && (to.Disk == nil || *to.Disk < v.V) {
				to.Disk = &v.V
			}
		}
	}
	for _, v := range s.latest(ctx, m, fmt.Sprintf("last_over_time(host_temperature_celsius{sensor=\"package\"%s}[%s])", and, fresh)) {
		if to := at[v.Labels["host"]]; to != nil {
			to.Celsius = &v.V
		}
	}
	for _, v := range s.latest(ctx, m, fmt.Sprintf("sum by (host) (rate(host_network_receive_bytes_total{%[1]s}[%[2]s])) + sum by (host) (rate(host_network_transmit_bytes_total{%[1]s}[%[2]s]))", filter, fresh)) {
		if to := at[v.Labels["host"]]; to != nil {
			to.Network = &v.V
		}
	}
	return nil
}

// Patch holds the fields to change.
type Patch struct {
	Project *string `json:"project" description:"Short name of a project, null for none"`
}

// Update moves a host to another project. New data goes there, the old data stays where it is.
// From now on the key of the agent does not decide, unless the agent gets another key.
func (s *Service) Update(ctx context.Context, who *core.Identity, m *core.Membership, name string, in Patch) (Host, error) {
	if !may(m, in.Project, authz.Write) {
		return Host{}, forbidden(authz.Write)
	}
	var h db.Host
	err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		if h, err = s.find(ctx, q, m, name); err != nil {
			return err
		}
		if in.Project != nil {
			_, err := q.GetProject(ctx, db.GetProjectParams{OrgID: m.Org.ID, ID: *in.Project})
			if meta.NotFound(err) {
				return apperr.Field("project", "err.value")
			}
			if err != nil {
				return err
			}
		}
		if textOf(h.ProjectID) == textOf(in.Project) {
			return nil
		}
		if err := q.MoveHost(ctx, db.MoveHostParams{ProjectID: in.Project, OrgID: m.Org.ID, ID: h.ID}); err != nil {
			return err
		}
		return s.record(ctx, q, who, h, audit.MoveHost, map[string]audit.Change{"project": {From: h.ProjectID, To: in.Project}})
	})
	if err != nil {
		return Host{}, err
	}
	if textOf(h.ProjectID) != textOf(in.Project) {
		s.EndSeries(ctx, m.Org.ID, h.ProjectID, metrics.HostLabel, h.Name)
	}
	for _, topic := range []string{live.Hosts, live.Containers} {
		s.publish(topic, m.Org.ID, h.ProjectID)
		s.publish(topic, m.Org.ID, in.Project)
	}
	return s.Get(ctx, m, h.Name)
}

// SetLogs chooses which logs the agent of a host collects. It learns that with its next report.
func (s *Service) SetLogs(ctx context.Context, who *core.Identity, m *core.Membership, name string, want Logs) (Host, error) {
	var h db.Host
	err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		if h, err = s.find(ctx, q, m, name); err != nil {
			return err
		}
		diff := map[string]audit.Change{}
		if h.LogsContainers != want.Containers {
			diff["containers"] = audit.Change{From: h.LogsContainers, To: want.Containers}
		}
		if h.LogsSystem != want.System {
			diff["system"] = audit.Change{From: h.LogsSystem, To: want.System}
		}
		if len(diff) == 0 {
			return nil
		}
		if err := q.SetHostLogs(ctx, db.SetHostLogsParams{LogsContainers: want.Containers, LogsSystem: want.System, OrgID: m.Org.ID, ID: h.ID}); err != nil {
			return err
		}
		return s.record(ctx, q, who, h, audit.HostLogs, diff)
	})
	if err != nil {
		return Host{}, err
	}
	s.publish(live.Hosts, m.Org.ID, h.ProjectID)
	return s.Get(ctx, m, h.Name)
}

func textOf(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *Service) record(ctx context.Context, q *db.Queries, who *core.Identity, h db.Host, action string, diff map[string]audit.Change) error {
	params := map[string]any{}
	if h.ProjectID != nil {
		params["project"] = *h.ProjectID
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: h.OrgID, Actor: who.Actor(), Action: action, TargetKind: "host", TargetID: h.ID, TargetName: h.Name, Params: params, Diff: diff,
	})
}

// Remove takes a host off the list. Its data stays until the end of its term, and its agent is
// told to stop.
func (s *Service) Remove(ctx context.Context, who *core.Identity, m *core.Membership, name string) error {
	var h db.Host
	err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		if h, err = s.find(ctx, q, m, name); err != nil {
			return err
		}
		now := s.Now().UnixMilli()
		if err := q.RemoveHost(ctx, db.RemoveHostParams{RemovedAt: &now, OrgID: m.Org.ID, ID: h.ID}); err != nil {
			return err
		}
		return s.record(ctx, q, who, h, audit.RemoveHost, nil)
	})
	if err == nil {
		s.EndSeries(ctx, m.Org.ID, h.ProjectID, metrics.HostLabel, h.Name)
		s.publish(live.Hosts, m.Org.ID, h.ProjectID)
		s.publish(live.Containers, m.Org.ID, h.ProjectID)
	}
	return err
}
