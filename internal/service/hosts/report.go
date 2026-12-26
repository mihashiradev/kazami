package hosts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	// MaxHosts limits an organization, so that a broken fleet cannot fill the database.
	MaxHosts = 5000

	nameMax     = 63
	idMax       = 64
	maxTags     = 8
	maxTag      = 40
	maxIPs      = 16
	maxProblems = 16
	maxText     = 200
	maxDetail   = 500
)

// Errors for agents.
var (
	// ErrUnknown means that the hub has not seen a report of this host yet.
	ErrUnknown = errors.New("unknown host, send a report first")
	// ErrRemoved means that people have removed the host.
	ErrRemoved = errors.New("the host was removed from Kazami; to bring it back, restart the agent with a new key")
	// ErrTaken means that a key of one project sends data of a host of another one.
	ErrTaken = errors.New("this host sends data to another project now; use the key of that project, or turn off the old agent and wait until the host is offline")
	// ErrReport means that a report makes no sense.
	ErrReport = errors.New("the report has no host id or no host name")
	// ErrTooMany means that the organization has too many hosts.
	ErrTooMany = fmt.Errorf("the organization already has %d hosts", MaxHosts)
)

// Sender is the key that a report came with.
type Sender struct {
	Org, KeyID string
	Project    string // empty if the key belongs to no project
	CreatedAt  int64  // of the key, in milliseconds
}

// Place tells where the data of a host goes.
type Place struct {
	Host    string // name
	Project string // empty if there is none
	Store   string // of the project, empty if there is none
	Sampled bool   // metrics have come at least once
	Key     string // the key of the last report
	Logs    Logs
	// Cluster is what the hub wants to know about the cluster of the host, nil if nothing.
	Cluster *agentproto.ClusterConfig
	// ClusterName is the label cluster of all metrics of the host. Only nodes of Kubernetes have it.
	ClusterName string
}

// Name turns what a machine calls itself into a name for labels and addresses, empty if nothing is left.
func Name(hostname string) string {
	name := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '-':
			return r
		}
		return '-'
	}, strings.ToLower(strings.TrimSpace(hostname)))
	name = strings.Trim(name, ".-")
	return strings.Trim(name[:min(len(name), nameMax)], ".-")
}

func clip(s string, n int) string {
	s = strings.ToValidUTF8(strings.TrimSpace(s), "�")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func clipAll(list []string, count, n int) string {
	out := []string{}
	for _, v := range list {
		if v = clip(v, n); v != "" && !slices.Contains(out, v) && len(out) < count {
			out = append(out, v)
		}
	}
	raw, _ := json.Marshal(out) // a list of texts always encodes
	return string(raw)
}

func number(n uint64) int64 { return int64(min(n, math.MaxInt64)) }

// Report updates the registry. Warnings are for the log of the agent.
func (s *Service) Report(ctx context.Context, from Sender, r *agentproto.Report) (Place, []string, error) {
	name, facts, agent := Name(r.GetHostname()), r.GetFacts(), r.GetAgent()
	if name == "" || r.GetHostId() == "" || len(r.GetHostId()) > idMax || !utf8.ValidString(r.GetHostId()) {
		return Place{}, nil, ErrReport
	}
	now := s.Now().UnixMilli()
	row := db.PutHostParams{
		OrgID: from.Org, ID: r.GetHostId(), Name: name, Hostname: name, ProjectHint: clip(r.GetProjectHint(), nameMax), IngestKeyID: &from.KeyID,
		Os: clip(facts.GetOs(), maxText), Kernel: clip(facts.GetKernel(), maxText), Arch: clip(facts.GetArch(), maxText), CpuModel: clip(facts.GetCpuModel(), maxText),
		CpuCores: int64(facts.GetCpuCores()), MemoryBytes: number(facts.GetMemoryBytes()), Ips: clipAll(facts.GetIps(), maxIPs, maxTag),
		Tags: clipAll(r.GetTags(), maxTags, maxTag), AgentVersion: clip(agent.GetVersion(), maxTag), DockerVersion: clip(facts.GetDockerVersion(), maxTag),
		InsecureTls: agent.GetInsecureTls(), Actions: agent.GetActions(), ContainersTotal: int64(len(r.GetContainers())), FirstSeenAt: now, LastReportAt: now,
	}
	if on := agent.GetScrape(); on == agentproto.ScrapeOn || on == agentproto.ScrapeOff {
		row.Scrape = on
	}
	if on := agent.GetChecks(); on == agentproto.ChecksOn || on == agentproto.ChecksOff {
		row.Checks = on
	}
	if on := agent.GetProcesses(); on == agentproto.ProcessesOn || on == agentproto.ProcessesArgs || on == agentproto.ProcessesOff {
		row.Processes = on
	}
	row.Programs = strings.Join(slices.DeleteFunc(slices.Clone(agentproto.Types), func(t string) bool { return !slices.Contains(agent.GetTypes(), t) }), ",")
	access, err := json.Marshal(accessOf(r))
	if err != nil {
		return Place{}, nil, err
	}
	row.LogAccess = string(access)
	if boot := facts.GetBootTimeMs(); boot > 0 {
		row.BootAt = &boot
	}
	for _, c := range r.GetContainers() {
		if c.GetState() == "running" {
			row.ContainersRunning++
		}
	}
	problems := []Problem{}
	for _, p := range agent.GetProblems()[:min(len(agent.GetProblems()), maxProblems)] {
		problems = append(problems, Problem{clip(p.GetCode(), maxTag), clip(p.GetDetail(), maxDetail)})
	}
	raw, err := json.Marshal(problems)
	if err != nil {
		return Place{}, nil, err
	}
	row.Problems = string(raw)
	noDocker := slices.ContainsFunc(problems, func(p Problem) bool {
		return p.Code == agentproto.ProblemDocker || p.Code == agentproto.ProblemKubernetes
	})

	var place Place
	var warnings []string
	var hostNews, boxNews bool
	var before *string // project
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		place, warnings, hostNews, boxNews, before = Place{}, nil, false, false, nil
		old, err := q.GetHost(ctx, db.GetHostParams{OrgID: from.Org, ID: row.ID})
		known := err == nil
		if err != nil && !meta.NotFound(err) {
			return err
		}
		if known && old.Host.RemovedAt != nil && !old.Host.Archived && from.CreatedAt <= *old.Host.RemovedAt {
			return ErrRemoved
		}
		active := known && old.Host.RemovedAt == nil
		if !active {
			n, err := q.CountHosts(ctx, from.Org)
			if err != nil {
				return err
			}
			if n >= MaxHosts {
				return ErrTooMany
			}
		}
		if active {
			if err := s.mayTake(ctx, q, from, old.Host); err != nil {
				return err
			}
		}
		// A person decides first, then the key, then the setting of the agent. Another key means
		// that the agent was set up anew.
		want := from.Project
		if want == "" {
			want = row.ProjectHint
		}
		row.ProjectChosen = active && old.Host.ProjectChosen && textOf(old.Host.IngestKeyID) == from.KeyID
		if row.ProjectChosen {
			want = textOf(old.Host.ProjectID)
		}
		if want != "" {
			p, err := q.GetProject(ctx, db.GetProjectParams{OrgID: from.Org, ID: want})
			switch {
			case err == nil:
				row.ProjectID, place.Project, place.Store = &p.ID, p.ID, p.StoreID
			case !meta.NotFound(err):
				return err
			default:
				warnings = append(warnings, fmt.Sprintf("there is no project %q, the data of this host belongs to no project", want))
			}
		}
		if !row.ProjectChosen && from.Project != "" && row.ProjectHint != "" && row.ProjectHint != from.Project {
			warnings = append(warnings, fmt.Sprintf("KAZAMI_PROJECT=%s is ignored: the key belongs to the project %q", row.ProjectHint, from.Project))
		}
		if active && old.Host.Hostname == name {
			row.Name = old.Host.Name
		} else if row.Name, err = freeName(ctx, q, from.Org, row.ID, name); err != nil {
			return err
		}
		if row.Name != name {
			warnings = append(warnings, fmt.Sprintf("another host is already called %q, this one is shown as %q", name, row.Name))
		}
		place.Key = from.KeyID
		place.Host, place.Sampled = row.Name, known && old.Host.LastSampleAt != nil
		row.StatusSince, place.Logs = now, Logs{Containers: true, System: true}
		if active {
			if place.Logs, err = logsOf(old.Host); err != nil {
				return err
			}
			before = old.Host.ProjectID
			if old.Host.Online {
				row.StatusSince = old.Host.StatusSince
			}
			if noDocker { // the containers are still there, only the agent does not see them
				row.ContainersRunning, row.ContainersTotal = old.Host.ContainersRunning, old.Host.ContainersTotal
			}
			if old.Host.Name != row.Name {
				if err := q.SetHostAlias(ctx, db.SetHostAliasParams{OrgID: from.Org, Name: old.Host.Name, HostID: row.ID, CreatedAt: now}); err != nil {
					return err
				}
			}
		}
		var prior *db.Host
		if known {
			prior = &old.Host
		}
		if place.Cluster, place.ClusterName, err = s.memberOf(ctx, q, from.Org, &row, prior, r.GetMember()); err != nil {
			return err
		}
		hostNews = !active || !old.Host.Online || old.Host.Name != row.Name || textOf(old.Host.ProjectID) != textOf(row.ProjectID) || old.Host.Problems != row.Problems || old.Host.Actions != row.Actions || old.Host.Scrape != row.Scrape || old.Host.Programs != row.Programs || old.Host.LogAccess != row.LogAccess || old.Host.Checks != row.Checks || old.Host.Processes != row.Processes
		if err := q.PutHost(ctx, row); err != nil {
			return err
		}
		if !noDocker {
			// An agent finds Docker a moment after its first report.
			boxNews, err = s.sync(ctx, q, from.Org, row.ID, active && old.Host.DockerVersion != "", r.GetContainers()[:min(len(r.GetContainers()), maxContainers)])
		}
		return err
	})
	if err != nil {
		return place, nil, err
	}
	if hostNews {
		s.publish(live.Hosts, from.Org, before)
		s.publish(live.Hosts, from.Org, row.ProjectID)
	}
	if hostNews || boxNews {
		s.publish(live.Containers, from.Org, row.ProjectID)
	}
	return place, warnings, nil
}

// mayTake lets another key speak for a host. People change keys, but whoever knows only the key of
// one project must not take a working host away from another one.
func (s *Service) mayTake(ctx context.Context, q *db.Queries, from Sender, h db.Host) error {
	old := textOf(h.IngestKeyID)
	if old == "" || old == from.KeyID || from.Project == "" || from.Project == textOf(h.ProjectID) || !h.Online {
		return nil
	}
	k, err := q.GetIngestKey(ctx, db.GetIngestKeyParams{OrgID: from.Org, ID: old})
	if meta.NotFound(err) || err == nil && (k.RevokedAt != nil || textOf(k.ProjectID) == from.Project) {
		return nil
	}
	if err != nil {
		return err
	}
	return ErrTaken
}

// freeName finds a name that no other host has: web-01, web-01-2, web-01-3…
func freeName(ctx context.Context, q *db.Queries, org, hostID, name string) (string, error) {
	for n := 1; ; n++ {
		try := name
		if n > 1 {
			end := fmt.Sprintf("-%d", n)
			try = strings.TrimRight(name[:min(len(name), nameMax-len(end))], ".-") + end
		}
		h, err := q.GetHostByName(ctx, db.GetHostByNameParams{OrgID: org, Name: try})
		if meta.NotFound(err) || err == nil && h.ID == hostID {
			return try, nil
		}
		if err != nil {
			return "", err
		}
	}
}

// Find tells where the data of a host goes.
func (s *Service) Find(ctx context.Context, org, hostID string) (Place, error) {
	r, err := s.Store.Read().GetHost(ctx, db.GetHostParams{OrgID: org, ID: hostID})
	if meta.NotFound(err) {
		return Place{}, ErrUnknown
	}
	if err != nil {
		return Place{}, err
	}
	if r.Host.RemovedAt != nil {
		return Place{}, ErrRemoved
	}
	p := Place{Key: textOf(r.Host.IngestKeyID), Host: r.Host.Name, Sampled: r.Host.LastSampleAt != nil}
	if p.Logs, err = logsOf(r.Host); err != nil {
		return Place{}, err
	}
	if r.Host.ProjectID != nil && r.StoreID != nil {
		p.Project, p.Store = *r.Host.ProjectID, *r.StoreID
	}
	if r.Host.ClusterID != nil {
		c, err := s.Store.Read().GetCluster(ctx, db.GetClusterParams{OrgID: org, ID: *r.Host.ClusterID})
		if err != nil && !meta.NotFound(err) {
			return Place{}, err
		}
		if c.Kind == agentproto.ClusterKubernetes {
			p.ClusterName = c.Name
		}
	}
	return p, nil
}

// Sampled remembers that metrics of a host have come.
func (s *Service) Sampled(ctx context.Context, org, hostID string) error {
	now := s.Now().UnixMilli()
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.TouchHostSample(ctx, db.TouchHostSampleParams{LastSampleAt: &now, OrgID: org, ID: hostID})
	})
}
