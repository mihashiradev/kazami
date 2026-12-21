// Package hosts is the registry of machines where agents run.
package hosts

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

const (
	// Interval is how often an agent sends its report.
	Interval = 30 * time.Second
	// silence is how long a host may be silent before it is considered offline.
	silence = 3 * Interval
)

// Service keeps the registry.
type Service struct{ *core.Core }

// New makes the service.
func New(c *core.Core) *Service { return &Service{c} }

// Host is a machine with an agent.
type Host struct {
	ID            string     `json:"id" description:"Never changes, unlike the name"`
	Name          string     `json:"name" description:"The label host of its metrics"`
	Hostname      string     `json:"hostname" description:"What the agent calls itself; differs from the name if two hosts have the same one"`
	Project       *string    `json:"project"`
	UnknownHint   string     `json:"unknownProject" description:"KAZAMI_PROJECT of the agent if there is no such project"`
	Online        bool       `json:"online"`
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
	Containers    Containers `json:"containers"`
	Problems      []Problem  `json:"problems"`
}

// Containers counts containers of a host.
type Containers struct {
	Running int64 `json:"running"`
	Total   int64 `json:"total"`
}

// Problem tells what does not work in an agent.
type Problem struct {
	Code   string `json:"code" enum:"docker_unavailable,metrics,logs,journal,rejected,buffer_full"`
	Detail string `json:"detail"`
}

func (s *Service) hostOf(r db.Host) (Host, error) {
	h := Host{
		ID: r.ID, Name: r.Name, Hostname: r.Hostname, Project: r.ProjectID, Online: s.Now().Sub(core.Millis(r.LastReportAt)) < silence,
		LastSeenAt: core.Millis(r.LastReportAt), LastMetricsAt: core.MillisPtr(r.LastSampleAt), FirstSeenAt: core.Millis(r.FirstSeenAt),
		BootAt: core.MillisPtr(r.BootAt), OS: r.Os, Kernel: r.Kernel, Arch: r.Arch, CPUModel: r.CpuModel, CPUCores: r.CpuCores,
		MemoryBytes: r.MemoryBytes, AgentVersion: r.AgentVersion, DockerVersion: r.DockerVersion, InsecureTLS: r.InsecureTls,
		Containers: Containers{r.ContainersRunning, r.ContainersTotal}, IPs: []string{}, Tags: []string{}, Problems: []Problem{},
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

// List returns the hosts that the caller may see.
func (s *Service) List(ctx context.Context, m *core.Membership) ([]Host, error) {
	allowed := may(m, nil, authz.Read)
	for project := range m.Projects {
		allowed = allowed || may(m, &project, authz.Read)
	}
	if !allowed {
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
	return out, nil
}

// Remove takes a host off the list. Its data stays until the end of its term, and its agent is
// told to stop.
func (s *Service) Remove(ctx context.Context, who *core.Identity, m *core.Membership, name string) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		h, err := q.GetHostByName(ctx, db.GetHostByNameParams{OrgID: m.Org.ID, Name: name})
		switch {
		case meta.NotFound(err), err == nil && !may(m, h.ProjectID, authz.Read):
			return apperr.NotFound()
		case err != nil:
			return err
		case !may(m, h.ProjectID, authz.Write):
			return forbidden(authz.Write)
		}
		now := s.Now().UnixMilli()
		if err := q.RemoveHost(ctx, db.RemoveHostParams{RemovedAt: &now, OrgID: m.Org.ID, ID: h.ID}); err != nil {
			return err
		}
		params := map[string]any{}
		if h.ProjectID != nil {
			params["project"] = *h.ProjectID
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{
			OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.RemoveHost, TargetKind: "host", TargetID: h.ID, TargetName: h.Name, Params: params,
		})
	})
}
