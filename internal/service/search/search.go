// Package search finds hosts, containers, dashboards and everything else by a few letters.
package search

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/service/alerts"
	"github.com/mihashiradev/kazami/internal/service/checks"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/dashboards"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/service/sources"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	perKind    = 6
	perKindMax = 20
	maxText    = 200
)

// Kinds of things that can be found.
const (
	Host      = "host"
	Container = "container"
	Cluster   = "cluster"
	Program   = "service"
	Check     = "check"
	Alert     = "alert"
	Dashboard = "dashboard"
	Source    = "source"
	Project   = "project"
	User      = "user"
)

// Item is something that has been found.
type Item struct {
	Kind    string  `json:"kind" enum:"host,cluster,service,container,check,alert,dashboard,source,project,user"`
	ID      string  `json:"id" description:"The id; the name for a host and a container"`
	Title   string  `json:"title"`
	Detail  string  `json:"detail" description:"OS, image, address, tags or e-mail"`
	Host    string  `json:"host" description:"For a container and an alert; all hosts of a service"`
	Project *string `json:"project"`
	State   string  `json:"state" enum:",ok,warn,crit,off" description:"Empty if the thing has no state"`
	Icon    string  `json:"icon" description:"Of a dashboard"`
	Color   string  `json:"color" description:"Of a dashboard, or the tint of a project"`
}

// Service searches.
type Service struct {
	*core.Core
	alerts     *alerts.Service
	dashboards *dashboards.Service
	hosts      *hosts.Service
	checks     *checks.Service
}

// New makes the service.
func New(c *core.Core, a *alerts.Service, d *dashboards.Service, h *hosts.Service, p *checks.Service) *Service {
	return &Service{c, a, d, h, p}
}

// words makes texts comparable: the case and the Russian letter "ё" do not matter.
func words(text string) string { return strings.ReplaceAll(strings.ToLower(text), "ё", "е") }

type found struct {
	Item
	rank int
}

type finder struct {
	query  string
	tokens []string
	kinds  map[string][]found
}

// add keeps a thing if every word of the query is somewhere in its texts.
func (f *finder) add(it Item, more ...string) {
	title := words(it.Title)
	all := title + "\n" + words(it.Detail+"\n"+it.Host+"\n"+strings.Join(more, "\n"))
	for _, token := range f.tokens {
		if !strings.Contains(all, token) {
			return
		}
	}
	rank := 2
	if strings.HasPrefix(title, f.query) {
		rank = 0
	} else if strings.Contains(title, f.query) {
		rank = 1
	}
	f.kinds[it.Kind] = append(f.kinds[it.Kind], found{it, rank})
}

func allowed(m *core.Membership, project *string, area authz.Area) bool {
	if project == nil {
		return m.Perms.Allow(area, authz.Read)
	}
	return m.InProject(*project).Allow(area, authz.Read)
}

// denied drops the refusal: what the caller may not see is simply not found.
func denied(err error) error {
	var e *apperr.Error
	if errors.As(err, &e) && e.Status == http.StatusForbidden {
		return nil
	}
	return err
}

// Find looks for a text. An empty one finds what needs attention: silent hosts and alerts.
func (s *Service) Find(ctx context.Context, who *core.Identity, m *core.Membership, text string, limit int) ([]Item, error) {
	if !valid.Text(text, 0, maxText) {
		return nil, apperr.Field("q", "err.long", "n", maxText)
	}
	if limit <= 0 {
		limit = perKind
	}
	limit = min(limit, perKindMax)
	f := &finder{query: words(strings.TrimSpace(text)), kinds: map[string][]found{}}
	f.tokens = strings.Fields(f.query)
	kinds := []func(context.Context, *finder, *core.Identity, *core.Membership) error{s.fleet, s.findAlerts}
	if f.query != "" {
		kinds = append(kinds, s.findClusters, s.findPrograms, s.findChecks, s.findDashboards, s.findProjects, s.findSources, s.findUsers)
	}
	for _, find := range kinds {
		if err := denied(find(ctx, f, who, m)); err != nil {
			return nil, err
		}
	}
	out := []Item{}
	for _, kind := range []string{Dashboard, Host, Cluster, Program, Container, Check, Alert, Project, Source, User} {
		list := f.kinds[kind]
		slices.SortStableFunc(list, func(a, b found) int { return cmp.Or(cmp.Compare(a.rank, b.rank), strings.Compare(a.Title, b.Title)) })
		for _, one := range list[:min(len(list), limit)] {
			out = append(out, one.Item)
		}
	}
	return out, nil
}

func (s *Service) fleet(ctx context.Context, f *finder, _ *core.Identity, m *core.Membership) error {
	q := s.Store.Read()
	rows, err := q.ListHosts(ctx, m.Org.ID)
	if err != nil {
		return err
	}
	byID := map[string]db.Host{}
	for _, h := range rows {
		if !allowed(m, h.ProjectID, authz.Hosts) || f.query == "" && h.Online {
			continue
		}
		byID[h.ID] = h
		state := "ok"
		if !h.Online {
			state = "off"
		}
		f.add(Item{Kind: Host, ID: h.Name, Title: h.Name, Detail: h.Os, Project: h.ProjectID, State: state}, h.Hostname, h.Ips, h.Tags, h.Arch)
	}
	if f.query == "" {
		return nil
	}
	list, err := q.ListContainers(ctx, db.ListContainersParams{OrgID: m.Org.ID, RemovedAt: core.Ptr(s.Now().UnixMilli())})
	if err != nil {
		return err
	}
	for _, c := range list {
		h, ok := byID[c.HostID]
		if !ok || c.RemovedAt != nil {
			continue
		}
		f.add(Item{Kind: Container, ID: c.Name, Title: c.Name, Detail: c.Image, Host: h.Name, Project: h.ProjectID, State: containerState(h, c)}, c.ComposeProject, c.ComposeService)
	}
	return nil
}

// clusterKinds are names of products, so nobody translates them.
var clusterKinds = map[string]string{agentproto.ClusterSwarm: "Docker Swarm", agentproto.ClusterKubernetes: "Kubernetes"}

func (s *Service) findClusters(ctx context.Context, f *finder, _ *core.Identity, m *core.Membership) error {
	if !s.Clusters.On() {
		return nil
	}
	list, err := s.hosts.ClusterList(ctx, m)
	if err != nil {
		return err
	}
	states := map[string]string{hosts.StateOK: "ok", hosts.StatePartial: "warn", hosts.StateDown: "crit"}
	for _, c := range list.Items {
		f.add(Item{Kind: Cluster, ID: c.ID, Title: c.Name, Detail: clusterKinds[c.Kind] + " " + c.Version, Project: c.Project, State: cmp.Or(states[c.State], "off")}, c.Kind)
	}
	return nil
}

func (s *Service) findPrograms(ctx context.Context, f *finder, _ *core.Identity, m *core.Membership) error {
	list, err := s.hosts.ProgramList(ctx, m)
	if err != nil {
		return err
	}
	for _, p := range list {
		state := "ok"
		switch p.State {
		case hosts.StateSilent, hosts.StateStopped:
			state = "off"
		case hosts.StatePartial:
			state = "warn"
		case hosts.StateDown:
			state = "crit"
		}
		f.add(Item{Kind: Program, ID: p.ID, Title: p.Name, Detail: strings.Join(p.Images, ", "), Host: strings.Join(p.Hosts, ", "), Project: p.Project, State: state}, p.Stack)
	}
	return nil
}

func (s *Service) findChecks(ctx context.Context, f *finder, _ *core.Identity, m *core.Membership) error {
	if !s.Checks.On() {
		return nil
	}
	list, err := s.checks.List(ctx, m)
	if err != nil {
		return err
	}
	for _, c := range list {
		state := "off"
		switch c.State {
		case checks.Up:
			state = "ok"
		case checks.Down:
			state = "crit"
		}
		f.add(Item{Kind: Check, ID: c.ID, Title: c.Name, Detail: c.Target, Host: c.Host, Project: c.Project, State: state})
	}
	return nil
}

func containerState(h db.Host, c db.Container) string {
	switch hosts.StateOf(h, c) {
	case hosts.StateSilent, hosts.StateStopped:
		return "off"
	case hosts.StateOK:
		return "ok"
	case hosts.StateUnhealthy:
		return "warn"
	}
	return "crit"
}

func (s *Service) findAlerts(ctx context.Context, f *finder, _ *core.Identity, m *core.Membership) error {
	list, err := s.alerts.Active(ctx, m)
	if err != nil {
		return err
	}
	for _, a := range list {
		if f.query == "" && a.Status != "firing" {
			continue
		}
		state := "warn"
		if a.State == "firing" && a.Severity == "critical" {
			state = "crit"
		}
		var labels []string
		for _, v := range a.Labels {
			labels = append(labels, v)
		}
		f.add(Item{Kind: Alert, ID: a.ID, Title: a.Name, Detail: a.Rule, Host: a.Labels["host"], Project: a.Project, State: state}, labels...)
	}
	return nil
}

func (s *Service) findDashboards(ctx context.Context, f *finder, who *core.Identity, m *core.Membership) error {
	list, err := s.dashboards.List(ctx, who, m)
	if err != nil {
		return err
	}
	for _, d := range list {
		f.add(Item{Kind: Dashboard, ID: d.ID, Title: d.Title, Detail: strings.Join(d.Tags, ", "), Project: d.Project, Icon: d.Icon, Color: d.Color}, d.Description)
	}
	return nil
}

func (s *Service) findProjects(ctx context.Context, f *finder, _ *core.Identity, m *core.Membership) error {
	list, err := s.Store.Read().ListProjects(ctx, db.ListProjectsParams{OrgID: m.Org.ID, AllProjects: 1})
	if err != nil {
		return err
	}
	for _, p := range list {
		if allowed(m, &p.ID, authz.Projects) {
			f.add(Item{Kind: Project, ID: p.ID, Title: p.Name, Detail: p.Description, Project: &p.ID, Color: p.Tint}, p.ID)
		}
	}
	return nil
}

func (s *Service) findSources(ctx context.Context, f *finder, _ *core.Identity, m *core.Membership) error {
	list, err := s.Store.Read().ListSources(ctx, m.Org.ID)
	if err != nil {
		return err
	}
	for _, r := range list {
		src := r.Source
		if !allowed(m, src.ProjectID, authz.Sources) || src.RejectedAt != nil {
			continue
		}
		state := "ok"
		switch {
		case src.PausedAt != nil:
			state = "off"
		case src.ProjectID == nil, src.LastSeen == nil || s.Now().Sub(core.Millis(*src.LastSeen)) > sources.Stale:
			state = "warn"
		}
		f.add(Item{Kind: Source, ID: src.ID, Title: src.Name, Detail: src.Addr, Project: src.ProjectID, State: state}, src.Kind, src.Tags, src.Version)
	}
	return nil
}

func (s *Service) findUsers(ctx context.Context, f *finder, _ *core.Identity, m *core.Membership) error {
	if !m.Perms.Allow(authz.Users, authz.Read) {
		return nil
	}
	list, err := s.Store.Read().ListMembers(ctx, m.Org.ID)
	if err != nil {
		return err
	}
	for _, r := range list {
		f.add(Item{Kind: User, ID: r.User.ID, Title: r.User.Name, Detail: r.User.Email})
	}
	return nil
}
