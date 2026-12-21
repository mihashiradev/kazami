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
		InsecureTls: agent.GetInsecureTls(), ContainersTotal: int64(len(r.GetContainers())), FirstSeenAt: now, LastReportAt: now,
	}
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

	var place Place
	var warnings []string
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		place, warnings = Place{}, nil
		old, err := q.GetHost(ctx, db.GetHostParams{OrgID: from.Org, ID: row.ID})
		known := err == nil
		if err != nil && !meta.NotFound(err) {
			return err
		}
		if known && old.Host.RemovedAt != nil && from.CreatedAt <= *old.Host.RemovedAt {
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
		// The key decides first, then the setting of the agent.
		want := from.Project
		if want == "" {
			want = row.ProjectHint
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
		if from.Project != "" && row.ProjectHint != "" && row.ProjectHint != from.Project {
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
		place.Host, place.Sampled = row.Name, known && old.Host.LastSampleAt != nil
		return q.PutHost(ctx, row)
	})
	return place, warnings, err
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
	p := Place{Host: r.Host.Name, Sampled: r.Host.LastSampleAt != nil}
	if r.Host.ProjectID != nil && r.StoreID != nil {
		p.Project, p.Store = *r.Host.ProjectID, *r.StoreID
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
