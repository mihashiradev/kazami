// Package dashboards keeps the dashboards of organizations and reads the data of their widgets.
package dashboards

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	maxDashboards = 300
	mostValues    = 1000 // of a variable
	maxTags       = 10
	tagMax        = 30
)

// Service works with dashboards.
type Service struct {
	*core.Core
	telemetry *telemetry.Service
	bus       *live.Bus
}

// New makes the service.
func New(c *core.Core, t *telemetry.Service, bus *live.Bus) *Service {
	return &Service{Core: c, telemetry: t, bus: bus}
}

// Info is a dashboard in a list.
type Info struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Project     *string   `json:"project" description:"null if everybody in the organization sees it, otherwise only those who see the project"`
	Tags        []string  `json:"tags"`
	Icon        string    `json:"icon"`
	Color       string    `json:"color"`
	Favorite    bool      `json:"favorite" description:"Of the caller, others have their own"`
	Types       []string  `json:"types" description:"The type of every widget"`
	CreatedBy   string    `json:"createdBy"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Version     int64     `json:"version"`
}

// Dashboard is a dashboard with everything on it.
type Dashboard struct {
	Info
	Variables []Variable `json:"variables"`
	Widgets   []Widget   `json:"widgets"`
}

func dashboardOf(r db.Dashboard) (Dashboard, error) {
	d := Dashboard{Info: Info{
		ID: r.ID, Title: r.Title, Description: r.Description, Project: r.ProjectID, Icon: r.Icon, Color: r.Color, Types: []string{},
		CreatedBy: r.CreatedBy, CreatedAt: core.Millis(r.CreatedAt), UpdatedAt: core.Millis(r.UpdatedAt), Version: r.Version,
	}}
	err := errors.Join(json.Unmarshal([]byte(r.Tags), &d.Tags), json.Unmarshal([]byte(r.Variables), &d.Variables), json.Unmarshal([]byte(r.Widgets), &d.Widgets))
	for _, w := range d.Widgets {
		d.Types = append(d.Types, w.Type)
	}
	return d, err
}

// may reports whether the caller has a right on the dashboards of a project, or on common ones.
func may(m *core.Membership, project *string, need authz.Level) bool {
	if project == nil {
		return m.Perms.Allow(authz.Dashboards, need)
	}
	return m.InProject(*project).Allow(authz.Dashboards, need)
}

func forbidden(need authz.Level) error {
	return apperr.Forbidden(string(authz.Dashboards) + ":" + need.String())
}

// Anywhere reports whether the caller may see at least the dashboards of some project.
func Anywhere(m *core.Membership) bool {
	for project := range m.Projects {
		if may(m, &project, authz.Read) {
			return true
		}
	}
	return may(m, nil, authz.Read)
}

func (d Dashboard) input() DashboardInput {
	return DashboardInput{d.Title, d.Description, d.Project, d.Tags, d.Icon, d.Color, d.Variables, d.Widgets}
}

func (s *Service) favorites(ctx context.Context, who *core.Identity, m *core.Membership) (map[string]bool, error) {
	ids, err := s.Store.Read().ListFavoriteDashboards(ctx, db.ListFavoriteDashboardsParams{UserID: who.User.ID, OrgID: m.Org.ID})
	out := map[string]bool{}
	for _, one := range ids {
		out[one] = true
	}
	return out, err
}

// List returns the dashboards that the caller may see, the last changed ones first.
func (s *Service) List(ctx context.Context, who *core.Identity, m *core.Membership) ([]Info, error) {
	if !Anywhere(m) {
		return nil, forbidden(authz.Read)
	}
	rows, err := s.Store.Read().ListDashboards(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	favorite, err := s.favorites(ctx, who, m)
	if err != nil {
		return nil, err
	}
	out := []Info{}
	for _, r := range rows {
		if !may(m, r.ProjectID, authz.Read) {
			continue
		}
		d, err := dashboardOf(r)
		if err != nil {
			return nil, err
		}
		d.Favorite = favorite[r.ID]
		out = append(out, d.Info)
	}
	return out, nil
}

func see(ctx context.Context, q *db.Queries, m *core.Membership, dashboardID string) (db.Dashboard, error) {
	r, err := q.GetDashboard(ctx, db.GetDashboardParams{OrgID: m.Org.ID, ID: dashboardID})
	if meta.NotFound(err) || err == nil && !may(m, r.ProjectID, authz.Read) {
		return r, apperr.NotFound()
	}
	return r, err
}

// find reads a dashboard that the caller may change.
func find(ctx context.Context, q *db.Queries, m *core.Membership, dashboardID string) (db.Dashboard, error) {
	r, err := see(ctx, q, m, dashboardID)
	if err == nil && !may(m, r.ProjectID, authz.Write) {
		err = forbidden(authz.Write)
	}
	return r, err
}

// Get returns a dashboard.
func (s *Service) Get(ctx context.Context, who *core.Identity, m *core.Membership, dashboardID string) (Dashboard, error) {
	r, err := see(ctx, s.Store.Read(), m, dashboardID)
	if err != nil {
		return Dashboard{}, err
	}
	d, err := dashboardOf(r)
	if err != nil {
		return d, err
	}
	favorite, err := s.favorites(ctx, who, m)
	d.Favorite = favorite[r.ID]
	return d, err
}

// DashboardInput is a new dashboard.
type DashboardInput struct {
	Title       string     `json:"title" minLength:"1" maxLength:"120"`
	Description string     `json:"description" maxLength:"300"`
	Project     *string    `json:"project" description:"null makes it common for the organization"`
	Tags        []string   `json:"tags"`
	Icon        string     `json:"icon" description:"A word that the UI knows, like server"`
	Color       string     `json:"color" description:"A word that the UI knows, like navy"`
	Variables   []Variable `json:"variables"`
	Widgets     []Widget   `json:"widgets"`
}

var reWordOf = regexp.MustCompile(`^[a-z]{1,20}$`)

func (in *DashboardInput) check() error {
	f := apperr.Fields{}
	if in.Title = strings.Join(strings.Fields(in.Title), " "); !valid.Text(in.Title, 1, titleMax) {
		f.Add("title", "err.name", "n", titleMax)
	}
	if in.Description = strings.TrimSpace(in.Description); !valid.Text(in.Description, 0, textMax) {
		f.Add("description", "err.long", "n", textMax)
	}
	tags := []string{}
	for _, tag := range in.Tags {
		if tag = strings.ToLower(strings.TrimSpace(tag)); !valid.Text(tag, 1, tagMax) {
			f.Add("tags", "err.value")
		} else if !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	if in.Tags = tags; len(tags) > maxTags {
		f.Add("tags", "err.tooMany", "n", maxTags)
	}
	if !reWordOf.MatchString(in.Icon) {
		f.Add("icon", "err.value")
	}
	if !reWordOf.MatchString(in.Color) {
		f.Add("color", "err.value")
	}
	if in.Variables == nil {
		in.Variables = []Variable{}
	}
	if in.Widgets == nil {
		in.Widgets = []Widget{}
	}
	checkVariables(f, in.Variables)
	checkWidgets(f, in.Widgets)
	return f.Err()
}

// texts are the lists of a dashboard as they are stored.
type texts struct{ tags, variables, widgets string }

func (in *DashboardInput) texts() (texts, error) {
	tags, err1 := json.Marshal(in.Tags)
	vars, err2 := json.Marshal(in.Variables)
	widgets, err3 := json.Marshal(in.Widgets)
	return texts{string(tags), string(vars), string(widgets)}, errors.Join(err1, err2, err3)
}

func (in *DashboardInput) insert(ctx context.Context, q *db.Queries, org, dashboardID, by string, now int64) error {
	t, err := in.texts()
	if err != nil {
		return err
	}
	return q.CreateDashboard(ctx, db.CreateDashboardParams{
		OrgID: org, ID: dashboardID, ProjectID: in.Project, Title: in.Title, Description: in.Description, Tags: t.tags, Icon: in.Icon, Color: in.Color,
		Variables: t.variables, Widgets: t.widgets, CreatedBy: by, CreatedAt: now, UpdatedAt: now,
	})
}

func (s *Service) record(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action, dashboardID, title string, project *string, diff map[string]audit.Change) error {
	params := map[string]any{}
	if project != nil {
		params["project"] = *project
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: "dashboard", TargetID: dashboardID, TargetName: title, Params: params, Diff: diff,
	})
}

func (s *Service) publish(m *core.Membership, projects ...*string) {
	for _, p := range projects {
		e := live.Event{Topic: live.Dashboards}
		if p != nil {
			e.Project = *p
		}
		s.bus.Publish(m.Org.ID, e)
	}
}

func knownProject(ctx context.Context, q *db.Queries, org string, project *string) error {
	if project == nil {
		return nil
	}
	_, err := q.GetProject(ctx, db.GetProjectParams{OrgID: org, ID: *project})
	if meta.NotFound(err) {
		return apperr.Field("project", "err.value")
	}
	return err
}

// Create adds a dashboard.
func (s *Service) Create(ctx context.Context, who *core.Identity, m *core.Membership, in DashboardInput) (Dashboard, error) {
	if !may(m, in.Project, authz.Write) {
		return Dashboard{}, forbidden(authz.Write)
	}
	if err := in.check(); err != nil {
		return Dashboard{}, err
	}
	var dashboardID string
	if err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		dashboardID, err = s.add(ctx, q, who, m, in)
		return err
	}); err != nil {
		return Dashboard{}, err
	}
	s.publish(m, in.Project)
	return s.Get(ctx, who, m, dashboardID)
}

// add saves a checked dashboard in a place where the caller may have it.
func (s *Service) add(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, in DashboardInput) (string, error) {
	if err := knownProject(ctx, q, m.Org.ID, in.Project); err != nil {
		return "", err
	}
	n, err := q.CountDashboards(ctx, m.Org.ID)
	if err != nil {
		return "", err
	}
	if n >= maxDashboards {
		return "", apperr.Field("title", "err.tooMany", "n", maxDashboards)
	}
	dashboardID := id.New()
	return dashboardID, errors.Join(
		in.insert(ctx, q, m.Org.ID, dashboardID, who.Actor().Name, s.Now().UnixMilli()),
		s.record(ctx, q, who, m, audit.CreateDashboard, dashboardID, in.Title, in.Project, nil),
	)
}

// Patch is a change of a dashboard; fields that are not given stay as they are.
type Patch struct {
	Title       *string     `json:"title,omitempty" maxLength:"120"`
	Description *string     `json:"description,omitempty" maxLength:"300"`
	Project     *string     `json:"project,omitempty" description:"Short name of a project, empty to make the dashboard common"`
	Tags        *[]string   `json:"tags,omitempty"`
	Icon        *string     `json:"icon,omitempty"`
	Color       *string     `json:"color,omitempty"`
	Variables   *[]Variable `json:"variables,omitempty"`
	Widgets     *[]Widget   `json:"widgets,omitempty" description:"All widgets in their order"`
}

func set[T any](to *T, v *T) {
	if v != nil {
		*to = *v
	}
}

// Update changes a dashboard.
func (s *Service) Update(ctx context.Context, who *core.Identity, m *core.Membership, version int64, dashboardID string, p Patch) (Dashboard, error) {
	var was, now *string
	changed := false
	if err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		was, now, changed, err = s.change(ctx, q, who, m, version, dashboardID, p)
		return err
	}); err != nil {
		return Dashboard{}, err
	}
	if changed {
		s.moved(m, was, now)
	}
	return s.Get(ctx, who, m, dashboardID)
}

// moved tells that a dashboard has changed, in both projects if it went from one to another.
func (s *Service) moved(m *core.Membership, was, now *string) {
	if was != nil && now != nil && *was == *now || was == nil && now == nil {
		s.publish(m, now)
		return
	}
	s.publish(m, was, now)
}

// change saves a patch and returns the projects where the dashboard was and is.
func (s *Service) change(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, version int64, dashboardID string, p Patch) (was, now *string, changed bool, err error) {
	row, err := find(ctx, q, m, dashboardID)
	if err != nil {
		return nil, nil, false, err
	}
	if version != 0 && version != row.Version {
		return nil, nil, false, apperr.Stale()
	}
	old, err := dashboardOf(row)
	if err != nil {
		return nil, nil, false, err
	}
	before := old.input()
	in := before
	set(&in.Title, p.Title)
	set(&in.Description, p.Description)
	set(&in.Tags, p.Tags)
	set(&in.Icon, p.Icon)
	set(&in.Color, p.Color)
	set(&in.Variables, p.Variables)
	set(&in.Widgets, p.Widgets)
	if p.Project != nil {
		if in.Project = p.Project; *p.Project == "" {
			in.Project = nil
		}
		if !may(m, in.Project, authz.Write) {
			return nil, nil, false, forbidden(authz.Write)
		}
		if err := knownProject(ctx, q, m.Org.ID, in.Project); err != nil {
			return nil, nil, false, err
		}
	}
	if err := in.check(); err != nil {
		return nil, nil, false, err
	}
	was, now = before.Project, in.Project
	if reflect.DeepEqual(before, in) {
		return was, now, false, nil
	}
	t, err := in.texts()
	if err != nil {
		return nil, nil, false, err
	}
	if err := q.UpdateDashboard(ctx, db.UpdateDashboardParams{
		ProjectID: in.Project, Title: in.Title, Description: in.Description, Tags: t.tags, Icon: in.Icon, Color: in.Color, Variables: t.variables, Widgets: t.widgets,
		UpdatedAt: s.Now().UnixMilli(), OrgID: m.Org.ID, ID: dashboardID,
	}); err != nil {
		return nil, nil, false, err
	}
	if diff := differ(before, in); len(diff) > 0 {
		err = s.record(ctx, q, who, m, audit.UpdateDashboard, dashboardID, in.Title, in.Project, diff)
	}
	return was, now, true, err
}

// differ describes a change for the change log. Moving and resizing widgets is not worth it.
func differ(a, b DashboardInput) map[string]audit.Change {
	project := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	diff := map[string]audit.Change{}
	for name, v := range map[string][2]string{
		"title": {a.Title, b.Title}, "description": {a.Description, b.Description}, "project": {project(a.Project), project(b.Project)},
		"tags": {strings.Join(a.Tags, ", "), strings.Join(b.Tags, ", ")}, "icon": {a.Icon, b.Icon}, "color": {a.Color, b.Color},
	} {
		if v[0] != v[1] {
			diff[name] = audit.Change{From: v[0], To: v[1]}
		}
	}
	names := func(list []Variable) (out []string) {
		for _, v := range list {
			out = append(out, "$"+v.Name)
		}
		return out
	}
	if !slices.Equal(a.Variables, b.Variables) {
		diff["variables"] = audit.Change{From: names(a.Variables), To: names(b.Variables)}
	}
	if !sameContent(a.Widgets, b.Widgets) {
		diff["widgets"] = audit.Change{From: titles(a.Widgets, b.Widgets), To: titles(b.Widgets, a.Widgets)}
	}
	return diff
}

// titles names the widgets that are not the same in the other list.
func titles(list, other []Widget) []string {
	out := []string{}
	for _, w := range list {
		if !slices.ContainsFunc(other, func(o Widget) bool { return o.ID == w.ID && sameContent([]Widget{o}, []Widget{w}) }) {
			out = append(out, w.Title)
		}
	}
	return out
}

// Delete removes a dashboard.
func (s *Service) Delete(ctx context.Context, who *core.Identity, m *core.Membership, dashboardID string) error {
	var row db.Dashboard
	if err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		if row, err = find(ctx, q, m, dashboardID); err != nil {
			return err
		}
		return errors.Join(
			q.DeleteDashboard(ctx, db.DeleteDashboardParams{OrgID: m.Org.ID, ID: dashboardID}),
			s.record(ctx, q, who, m, audit.RemoveDashboard, dashboardID, row.Title, row.ProjectID, nil),
		)
	}); err != nil {
		return err
	}
	s.publish(m, row.ProjectID)
	return nil
}

// SetFavorite adds a dashboard to the favorites of the caller or takes it out.
func (s *Service) SetFavorite(ctx context.Context, who *core.Identity, m *core.Membership, dashboardID string, on bool) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		if _, err := see(ctx, q, m, dashboardID); err != nil {
			return err
		}
		if on {
			return q.AddFavoriteDashboard(ctx, db.AddFavoriteDashboardParams{UserID: who.User.ID, OrgID: m.Org.ID, DashboardID: dashboardID})
		}
		return q.DeleteFavoriteDashboard(ctx, db.DeleteFavoriteDashboardParams{UserID: who.User.ID, OrgID: m.Org.ID, DashboardID: dashboardID})
	})
}

// ——— Data ———

// RenderInput asks for the data of a widget, also of one that is not saved yet.
type RenderInput struct {
	Data  Data              `json:"data"`
	Vars  map[string]string `json:"vars,omitempty" description:"Values of variables, \"all\" for everything"`
	Start string            `json:"start" description:"Unix time in seconds or RFC 3339"`
	End   string            `json:"end"`
	Step  string            `json:"step" description:"Seconds or a duration like 30s"`
}

// Rendered is the data of a widget.
type Rendered struct {
	Queries []RenderedQuery `json:"queries"`
}

// RenderedQuery is the answer to one query of a widget.
type RenderedQuery struct {
	Expr     string           `json:"expr" description:"The query with variables in it, as it can be edited"`
	Resolved string           `json:"resolved" description:"The same query with the values of the variables"`
	Legend   string           `json:"legend"`
	Answer   telemetry.Answer `json:"answer"`
}

// ValuesInput asks what a variable of the source label can be.
type ValuesInput struct {
	Label string            `json:"label" description:"A label of metrics"`
	Match string            `json:"match,omitempty" description:"Metrics to look at, like node_uname_info{job=\"$job\"}; empty for all"`
	Vars  map[string]string `json:"vars,omitempty" description:"Values of the variables that match has, \"all\" for everything"`
}

// Values are the values of a variable, only from the data that the caller may see.
type Values struct {
	Values []string `json:"values" description:"In the order of the alphabet, a thousand at most"`
}

// Values lists the values of a label for the last days.
func (s *Service) Values(ctx context.Context, m *core.Membership, in ValuesInput) (Values, error) {
	if !reLabel.MatchString(in.Label) {
		return Values{}, apperr.Field("label", "err.value")
	}
	list := telemetry.List{Start: strconv.FormatInt(s.Now().Add(-knownFor).Unix(), 10), Limit: mostValues}
	match, err := substitute(in.Match, withPeriod(in.Vars, minWindow, time.Hour))
	if err != nil {
		return Values{}, err
	}
	if strings.TrimSpace(match) != "" {
		list.Match = []string{match}
	}
	found, _, err := s.telemetry.LabelValues(ctx, m, in.Label, list)
	return Values{slices.DeleteFunc(found, func(v string) bool { return v == "" })}, err
}

// Render reads the data of a widget. It shows only what the caller may see anyway.
func (s *Service) Render(ctx context.Context, m *core.Membership, in RenderInput) (Rendered, error) {
	if !in.Data.check("metrics") {
		return Rendered{}, apperr.Field("data", "err.value")
	}
	queries := in.Data.Queries
	if in.Data.Mode == modePreset {
		queries = []Query{{in.Data.Preset.Expr(), in.Data.Preset.Legend}}
	}
	out := Rendered{Queries: []RenderedQuery{}}
	period, err := telemetry.Period(in.Start, in.End, s.Now())
	if err != nil {
		return Rendered{}, err
	}
	vars := withPeriod(in.Vars, max(minWindow, telemetry.ParseStep(in.Step)), period)
	for i, q := range queries {
		if strings.TrimSpace(q.Expr) == "" {
			continue
		}
		expr, err := substitute(q.Expr, vars)
		if err != nil {
			return out, err
		}
		a, err := s.telemetry.Range(ctx, m, expr, in.Start, in.End, in.Step)
		if err != nil {
			var bad *apperr.Error
			if errors.As(err, &bad) && len(queries) > 1 {
				named := *bad // errors may be shared
				named.Query = string(rune('A' + i))
				err = &named
			}
			return out, err
		}
		out.Queries = append(out.Queries, RenderedQuery{q.Expr, expr, q.Legend, a})
	}
	return out, nil
}
