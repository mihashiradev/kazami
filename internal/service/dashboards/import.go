package dashboards

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// knownFor is how old the data may be whose names are still offered.
const knownFor = 7 * 24 * time.Hour

// ImportInput is a file with answers to what this organization does not have.
type ImportInput struct {
	File   DashboardFile                `json:"file" description:"A file of Kazami, or a dashboard of Grafana as it exports it"`
	DryRun bool                         `json:"dryRun,omitempty" description:"Only tell what would be there, save nothing"`
	Names  map[string]map[string]string `json:"names,omitempty" description:"What to put instead of names by their kind: {\"host\": {\"db-01\": \"pg-1\"}}, \"all\" to show everything. Kinds are project, host, container, service and source. Other names stay as they are"`
	To     []ImportPlace                `json:"to,omitempty" description:"What to do with every dashboard of the file, in its order"`
}

// ImportPlace tells where a dashboard of a file goes.
type ImportPlace struct {
	Skip    bool    `json:"skip,omitempty" description:"Leave it out"`
	Project *string `json:"project,omitempty" description:"Short name of a project, empty to make the dashboard common. By default the project from the file, if there is such a one"`
	Replace string  `json:"replace,omitempty" description:"Id of the dashboard that gets the contents of this one; it stays in its project"`
	Version int64   `json:"version,omitempty" description:"The version of that dashboard; a newer one is not replaced"`
}

// DashboardImport is what an import has made or would make.
type DashboardImport struct {
	Dashboards []ImportedDashboard `json:"dashboards" description:"In the order of the file"`
	Missing    []MissingName       `json:"missing" description:"Names from the file that this organization does not have, whatever the answer to them is"`
	Known      map[string][]string `json:"known" description:"Names to choose from, for every kind that something is missing of"`
}

// ImportedDashboard is a dashboard of a file with the names changed.
type ImportedDashboard struct {
	DashboardInput
	ID   string         `json:"id" description:"Empty in a dry run and for a dashboard that is left out"`
	Same *SameDashboard `json:"same" description:"A dashboard with this title that the caller may replace, null if there is none"`
	// Grafana is there for a file of Grafana only.
	Grafana *GrafanaReport `json:"grafana,omitempty" description:"What has become of every panel, for a file of Grafana"`
}

// SameDashboard is a dashboard with the same title.
type SameDashboard struct {
	ID        string    `json:"id"`
	Project   *string   `json:"project"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// MissingName is a name that is not known here. A metric that has no data yet is missing too.
type MissingName struct {
	Kind    string `json:"kind" enum:"project,host,container,service,source,metric"`
	Name    string `json:"name"`
	Widgets int    `json:"widgets" description:"How many widgets use it, 0 if only the dashboard itself does"`
}

// names reads the names of an organization when they are needed.
type names struct {
	s    *Service
	m    *core.Membership
	have map[string][]string
	err  error
}

func (n *names) of(ctx context.Context, kind string) []string {
	list, ok := n.have[kind]
	if !ok && n.err == nil {
		list, n.err = n.s.namesOf(ctx, n.m, kind)
		n.have[kind] = list
	}
	return list
}

func (s *Service) namesOf(ctx context.Context, m *core.Membership, kind string) ([]string, error) {
	out := []string{}
	sees := func(project *string, area authz.Area) bool {
		if project == nil {
			return m.Perms.Allow(area, authz.Read)
		}
		return m.InProject(*project).Allow(area, authz.Read)
	}
	var labels []string
	switch kind {
	case kindProject:
		rows, err := s.Store.Read().ListProjects(ctx, db.ListProjectsParams{OrgID: m.Org.ID, AllProjects: 1})
		for _, p := range rows {
			if sees(&p.ID, authz.Dashboards) || sees(&p.ID, authz.Telemetry) || sees(&p.ID, authz.Hosts) {
				out = append(out, p.ID)
			}
		}
		return out, err
	case kindHost:
		rows, err := s.Store.Read().ListHosts(ctx, m.Org.ID)
		if err != nil {
			return out, err
		}
		for _, h := range rows {
			if sees(h.ProjectID, authz.Hosts) {
				out = append(out, h.Name)
			}
		}
		labels = []string{"host"}
	case kindService:
		labels = []string{"job", "service"}
	case kindMetric:
		labels = []string{"__name__"}
	default:
		labels = []string{kind}
	}
	for _, label := range labels {
		found, _, err := s.telemetry.LabelValues(ctx, m, label, telemetry.List{Start: strconv.FormatInt(s.Now().Add(-knownFor).Unix(), 10)})
		var refused *apperr.Error
		if errors.As(err, &refused) && refused.Status == http.StatusForbidden {
			continue // the caller sees no data, so there is nothing to choose from
		}
		if err != nil {
			return out, err
		}
		out = append(out, found...)
	}
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), func(name string) bool { return name == "" }), nil
}

// allOf are the variables of a dashboard when nothing is chosen in them.
func allOf(variables []Variable) map[string]string {
	vars := map[string]string{}
	for _, v := range variables {
		vars[v.Name] = varAll
	}
	return withPeriod(vars, minWindow, time.Hour)
}

// metricsOf lists the metrics that a widget reads. A query with a mistake is shown on the widget.
func (s *Service) metricsOf(w Widget, variables []Variable) (out []string) {
	vars := allOf(variables)
	var queries []Query
	switch w.Data.Mode {
	case modePreset:
		queries = []Query{{Expr: w.Data.Preset.Expr()}}
	case modePromQL:
		queries = w.Data.Queries
	}
	for _, q := range queries {
		if expr, err := substitute(q.Expr, vars); err == nil {
			out = append(out, s.telemetry.MetricsOf(expr)...)
		}
	}
	return out
}

// Import makes dashboards of a file, all of them or none.
func (s *Service) Import(ctx context.Context, who *core.Identity, m *core.Membership, in ImportInput) (DashboardImport, error) {
	out := DashboardImport{Dashboards: []ImportedDashboard{}, Missing: []MissingName{}, Known: map[string][]string{}}
	have := &names{s, m, map[string][]string{}, nil}
	var places []*string // where the caller may put a dashboard
	if may(m, nil, authz.Write) {
		places = append(places, nil)
	}
	for _, p := range have.of(ctx, kindProject) {
		if may(m, &p, authz.Write) {
			places = append(places, &p)
		}
	}
	if have.err != nil {
		return out, have.err
	}
	if len(places) == 0 {
		return out, forbidden(authz.Write)
	}
	if err := in.File.check(); err != nil {
		return out, err
	}
	rows, err := s.Store.Read().ListDashboards(ctx, m.Org.ID)
	if err != nil {
		return out, err
	}

	type widget struct{ dashboard, at int }
	missing := map[MissingName]map[widget]bool{}
	miss := func(kind, name string, dashboard, at int) {
		one := MissingName{Kind: kind, Name: name}
		if missing[one] == nil {
			missing[one] = map[widget]bool{}
		}
		if at >= 0 {
			missing[one][widget{dashboard, at}] = true
		}
	}
	for i, d := range in.File.Dashboards {
		var to ImportPlace
		if i < len(in.To) {
			to = in.To[i]
		}
		fn := rename(func(at int, kind, name, pattern string) string {
			if !to.Skip && !known(have.of(ctx, kind), name, pattern) {
				miss(kind, name, i, at)
			}
			return cmp.Or(in.Names[kind][name], name)
		})
		fn.dashboard(&d)
		for at, w := range d.Widgets {
			for _, name := range s.metricsOf(w, d.Variables) {
				if !to.Skip && !slices.Contains(have.of(ctx, kindMetric), name) {
					miss(kindMetric, name, i, at)
				}
			}
		}
		if d.Project != nil {
			fn.one(-1, kindProject, d.Project)
		}
		if err := s.settle(&d, to, places, i); err != nil {
			return out, err
		}
		one := ImportedDashboard{DashboardInput: d, Same: sameAs(m, rows, d)}
		if i < len(in.File.reports) {
			one.Grafana = in.File.reports[i]
			s.checkQueries(d, one.Grafana)
		}
		out.Dashboards = append(out.Dashboards, one)
	}
	if have.err != nil {
		return out, have.err
	}
	// The names from the request are in the dashboards now
	changed := DashboardFile{Dashboards: make([]DashboardInput, 0, len(out.Dashboards))}
	for _, d := range out.Dashboards {
		changed.Dashboards = append(changed.Dashboards, d.DashboardInput)
	}
	if err := changed.check(); err != nil {
		return out, err
	}
	for one, widgets := range missing {
		one.Widgets = len(widgets)
		out.Missing = append(out.Missing, one)
		if one.Kind != kindMetric {
			out.Known[one.Kind] = have.of(ctx, one.Kind)
		}
	}
	slices.SortFunc(out.Missing, func(a, b MissingName) int {
		return cmp.Or(cmp.Compare(slices.Index(kinds, a.Kind), slices.Index(kinds, b.Kind)), strings.Compare(a.Name, b.Name))
	})
	return out, s.put(ctx, who, m, in, &out)
}

// checkQueries tells about queries that are not PromQL: Grafana does not always know it itself.
func (s *Service) checkQueries(d DashboardInput, report *GrafanaReport) {
	vars := allOf(d.Variables)
	for i := range report.Panels {
		p := &report.Panels[i]
		at := slices.IndexFunc(d.Widgets, func(w Widget) bool { return p.Widget != "" && w.ID == p.Widget })
		if at < 0 {
			continue
		}
		for k, q := range d.Widgets[at].Data.Queries {
			expr, err := substitute(q.Expr, vars)
			if err == nil {
				_, err = s.telemetry.Check(expr)
			}
			if err != nil {
				p.Notes, p.Result = append(p.Notes, GrafanaNote{Code: "query", Name: string(rune('A' + k))}), "partial"
			}
		}
	}
}

// settle decides whose dashboard it will be: the one of the project that was asked for, or of the
// project from the file, or of any place where the caller may put it.
func (s *Service) settle(d *DashboardInput, to ImportPlace, places []*string, i int) error {
	want := func(project *string) bool {
		return slices.ContainsFunc(places, func(p *string) bool {
			return p == nil && project == nil || p != nil && project != nil && *p == *project
		})
	}
	if to.Project != nil && to.Replace == "" && !to.Skip {
		if d.Project = to.Project; *to.Project == "" {
			d.Project = nil
		}
		if !want(d.Project) {
			return apperr.Field(fmt.Sprintf("to.%d.project", i), "err.value")
		}
		return nil
	}
	if want(d.Project) {
		return nil
	}
	if d.Project = nil; !want(nil) {
		d.Project = places[0]
	}
	return nil
}

func sameAs(m *core.Membership, rows []db.Dashboard, d DashboardInput) *SameDashboard {
	var out *SameDashboard
	for _, r := range rows { // the last changed ones are first
		if !strings.EqualFold(r.Title, d.Title) || !may(m, r.ProjectID, authz.Write) {
			continue
		}
		near := r.ProjectID == nil && d.Project == nil || r.ProjectID != nil && d.Project != nil && *r.ProjectID == *d.Project
		if out == nil || near {
			out = &SameDashboard{r.ID, r.ProjectID, r.Version, core.Millis(r.UpdatedAt)}
		}
		if near {
			break
		}
	}
	return out
}

// errDry undoes the transaction of a dry run.
var errDry = errors.New("dry run")

// put saves the dashboards. A dry run does the same and undoes it, so it finds the same mistakes.
func (s *Service) put(ctx context.Context, who *core.Identity, m *core.Membership, in ImportInput, out *DashboardImport) error {
	type move struct{ was, now *string }
	var moves []move
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		replaced := map[string]bool{}
		for i := range out.Dashboards {
			d := &out.Dashboards[i]
			var to ImportPlace
			if i < len(in.To) {
				to = in.To[i]
			}
			switch {
			case to.Skip:
				continue
			case to.Replace == "":
				dashboardID, err := s.add(ctx, q, who, m, d.DashboardInput)
				if err != nil {
					return err
				}
				d.ID, moves = dashboardID, append(moves, move{d.Project, d.Project})
			case replaced[to.Replace]:
				return apperr.Field(fmt.Sprintf("to.%d.replace", i), "err.value")
			default:
				was, now, changed, err := s.change(ctx, q, who, m, to.Version, to.Replace, Patch{
					Title: &d.Title, Description: &d.Description, Tags: &d.Tags, Icon: &d.Icon, Color: &d.Color, Variables: &d.Variables, Widgets: &d.Widgets,
				})
				if err != nil {
					return err
				}
				if d.ID, d.Project = to.Replace, now; changed {
					moves = append(moves, move{was, now})
				}
				replaced[to.Replace] = true
			}
		}
		if in.DryRun {
			return errDry
		}
		return nil
	})
	if in.DryRun && errors.Is(err, errDry) {
		for i := range out.Dashboards {
			out.Dashboards[i].ID = ""
		}
		return nil
	}
	if err != nil {
		return err
	}
	for _, one := range moves {
		s.moved(m, one.was, one.now)
	}
	return nil
}
