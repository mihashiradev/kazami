package checks

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	maxPages     = 50
	maxShown     = 100
	maxPageTitle = 100
	maxPageText  = 500
	// Visitors do not need an account, so their number must not matter.
	shownFor        = 15 * time.Second
	publicIncidents = 30 * 24 * time.Hour
	maxIncidents    = 50
)

// Shown is a check on a status page.
type Shown struct {
	ID   string `json:"id"`
	Name string `json:"name" maxLength:"100" description:"What visitors read"`
}

// Page is a status page as its owners see it.
type Page struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug" description:"The page is at /status/{slug}"`
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	Enabled   bool      `json:"enabled"`
	Checks    []Shown   `json:"checks"`
	CreatedAt time.Time `json:"createdAt"`
	Version   int64     `json:"version"`
}

// PageInput describes a status page.
type PageInput struct {
	Slug    string  `json:"slug" description:"Small latin letters, digits and dashes; one for the whole hub"`
	Title   string  `json:"title" minLength:"1" maxLength:"100"`
	Text    string  `json:"text,omitempty" maxLength:"500"`
	Enabled bool    `json:"enabled"`
	Checks  []Shown `json:"checks" maxItems:"100" description:"In the order of the page"`
}

func (in *PageInput) check(f apperr.Fields) {
	in.Title = strings.Join(strings.Fields(in.Title), " ")
	in.Text = strings.TrimSpace(in.Text)
	if in.Slug = strings.TrimSpace(in.Slug); !valid.Slug(in.Slug) {
		f.Add("slug", "checks.err.slug")
	}
	if !valid.Text(in.Title, 1, maxPageTitle) {
		f.Add("title", "err.name", "n", maxPageTitle)
	}
	if len([]rune(in.Text)) > maxPageText || strings.ContainsRune(in.Text, 0) {
		f.Add("text", "err.long", "n", maxPageText)
	}
	if len(in.Checks) > maxShown {
		f.Add("checks", "err.tooMany", "n", maxShown)
	}
	seen := map[string]bool{}
	for i := range in.Checks {
		c := &in.Checks[i]
		c.Name = strings.Join(strings.Fields(c.Name), " ")
		if seen[c.ID] || !valid.Text(c.Name, 1, maxName) {
			f.Add("checks", "err.value")
		}
		seen[c.ID] = true
	}
}

// Pages show checks of all projects, so only the right on the whole organization counts.
func pageRight(m *core.Membership, need authz.Level) error {
	if !m.Perms.Allow(authz.Sources, need) {
		return apperr.Forbidden("sources:" + need.String())
	}
	return nil
}

func pageOf(r db.StatusPage, all []db.StatusPageCheck) Page {
	out := Page{ID: r.ID, Slug: r.Slug, Title: r.Title, Text: r.Text, Enabled: r.Enabled, Checks: []Shown{}, CreatedAt: core.Millis(r.CreatedAt), Version: r.VersionN}
	for _, c := range all {
		if c.PageID == r.ID {
			out.Checks = append(out.Checks, Shown{c.CheckID, c.Name})
		}
	}
	return out
}

// Pages lists status pages.
func (s *Service) Pages(ctx context.Context, m *core.Membership) ([]Page, error) {
	if err := pageRight(m, authz.Read); err != nil {
		return nil, err
	}
	rows, err := s.Store.Read().ListStatusPages(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	all, err := s.Store.Read().ListPageChecks(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := []Page{}
	for _, r := range rows {
		out = append(out, pageOf(r, all))
	}
	return out, nil
}

func (s *Service) page(ctx context.Context, m *core.Membership, pageID string) (Page, error) {
	list, err := s.Pages(ctx, m)
	if err != nil {
		return Page{}, err
	}
	i := slices.IndexFunc(list, func(p Page) bool { return p.ID == pageID })
	if i < 0 {
		return Page{}, apperr.NotFound()
	}
	return list[i], nil
}

func (s *Service) auditPage(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action, pageID, title, slug string, diff map[string]audit.Change) error {
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: "statusPage", TargetID: pageID, TargetName: title, Params: map[string]any{"slug": slug}, Diff: diff,
	})
}

// putChecks saves what a page shows.
func putChecks(ctx context.Context, q *db.Queries, org, pageID string, list []Shown) error {
	if err := q.DeletePageChecks(ctx, db.DeletePageChecksParams{OrgID: org, PageID: pageID}); err != nil {
		return err
	}
	for i, c := range list {
		_, err := q.GetCheck(ctx, db.GetCheckParams{OrgID: org, ID: c.ID})
		if meta.NotFound(err) {
			return apperr.Field("checks", "err.value")
		}
		if err != nil {
			return err
		}
		if err := q.AddPageCheck(ctx, db.AddPageCheckParams{OrgID: org, PageID: pageID, CheckID: c.ID, Position: int64(i), Name: c.Name}); err != nil {
			return err
		}
	}
	return nil
}

func freeSlug(ctx context.Context, q *db.Queries, slug, pageID string) error {
	n, err := q.StatusSlugTaken(ctx, db.StatusSlugTakenParams{Slug: slug, ID: pageID})
	if err == nil && n > 0 {
		err = apperr.Field("slug", "checks.err.slugTaken")
	}
	return err
}

// CreatePage adds a status page.
func (s *Service) CreatePage(ctx context.Context, who *core.Identity, m *core.Membership, in PageInput) (Page, error) {
	if err := s.working(); err != nil {
		return Page{}, err
	}
	if err := pageRight(m, authz.Write); err != nil {
		return Page{}, err
	}
	f := apperr.Fields{}
	in.check(f)
	if err := f.Err(); err != nil {
		return Page{}, err
	}
	pageID, now := id.New(), s.Now().UnixMilli()
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		n, err := q.CountStatusPages(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if n >= maxPages {
			return apperr.Field("title", "err.tooMany", "n", maxPages)
		}
		if err := freeSlug(ctx, q, in.Slug, pageID); err != nil {
			return err
		}
		if err := q.CreateStatusPage(ctx, db.CreateStatusPageParams{OrgID: m.Org.ID, ID: pageID, Slug: in.Slug, Title: in.Title, Text: in.Text, Enabled: in.Enabled, CreatedAt: now, UpdatedAt: now}); err != nil {
			return err
		}
		if err := putChecks(ctx, q, m.Org.ID, pageID, in.Checks); err != nil {
			return err
		}
		return s.auditPage(ctx, q, who, m, audit.CreateStatusPage, pageID, in.Title, in.Slug, nil)
	})
	if err != nil {
		return Page{}, err
	}
	s.publish(m.Org.ID)
	return s.page(ctx, m, pageID)
}

// UpdatePage changes a status page.
func (s *Service) UpdatePage(ctx context.Context, who *core.Identity, m *core.Membership, version int64, pageID string, in PageInput) (Page, error) {
	if err := s.working(); err != nil {
		return Page{}, err
	}
	if err := pageRight(m, authz.Write); err != nil {
		return Page{}, err
	}
	f := apperr.Fields{}
	in.check(f)
	if err := f.Err(); err != nil {
		return Page{}, err
	}
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		old, err := q.GetStatusPage(ctx, db.GetStatusPageParams{OrgID: m.Org.ID, ID: pageID})
		if meta.NotFound(err) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if version != 0 && version != old.VersionN {
			return apperr.Stale()
		}
		if err := freeSlug(ctx, q, in.Slug, pageID); err != nil {
			return err
		}
		if err := q.UpdateStatusPage(ctx, db.UpdateStatusPageParams{Slug: in.Slug, Title: in.Title, Text: in.Text, Enabled: in.Enabled, UpdatedAt: s.Now().UnixMilli(), OrgID: m.Org.ID, ID: pageID}); err != nil {
			return err
		}
		if err := putChecks(ctx, q, m.Org.ID, pageID, in.Checks); err != nil {
			return err
		}
		names := make([]string, len(in.Checks))
		for i, c := range in.Checks {
			names[i] = c.Name
		}
		diff := map[string]audit.Change{"checks": {To: strings.Join(names, ", ")}}
		if old.Slug != in.Slug {
			diff["slug"] = audit.Change{From: old.Slug, To: in.Slug}
		}
		if old.Title != in.Title {
			diff["title"] = audit.Change{From: old.Title, To: in.Title}
		}
		if old.Enabled != in.Enabled {
			diff["enabled"] = audit.Change{From: old.Enabled, To: in.Enabled}
		}
		return s.auditPage(ctx, q, who, m, audit.UpdateStatusPage, pageID, in.Title, in.Slug, diff)
	})
	if err != nil {
		return Page{}, err
	}
	s.publish(m.Org.ID)
	return s.page(ctx, m, pageID)
}

// RemovePage deletes a status page. The checks stay.
func (s *Service) RemovePage(ctx context.Context, who *core.Identity, m *core.Membership, pageID string) error {
	if err := pageRight(m, authz.Write); err != nil {
		return err
	}
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		old, err := q.GetStatusPage(ctx, db.GetStatusPageParams{OrgID: m.Org.ID, ID: pageID})
		if meta.NotFound(err) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if err := q.DeleteStatusPage(ctx, db.DeleteStatusPageParams{OrgID: m.Org.ID, ID: pageID}); err != nil {
			return err
		}
		return s.auditPage(ctx, q, who, m, audit.RemoveStatusPage, pageID, old.Title, old.Slug, nil)
	})
	if err == nil {
		s.publish(m.Org.ID)
	}
	return err
}

// ——— What everybody sees ———

// PublicDay is a day of a check on a status page.
type PublicDay struct {
	Day    string  `json:"day"`
	Uptime float64 `json:"uptime" description:"Percent"`
}

// PublicCheck is a check without anything that tells how it is made.
type PublicCheck struct {
	Name   string      `json:"name"`
	State  string      `json:"state" enum:"up,down,unknown"`
	Uptime *float64    `json:"uptime" description:"Percent of 90 days, null if there are no results"`
	Days   []PublicDay `json:"days" description:"90 days at most; days without results are left out"`
}

// PublicIncident is a time when something did not work.
type PublicIncident struct {
	Name      string     `json:"name"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
}

// PublicPage is a status page as visitors see it.
type PublicPage struct {
	Title     string           `json:"title"`
	Text      string           `json:"text"`
	Today     string           `json:"today" description:"The last day of the graphs, by the clock of the organization"`
	UpdatedAt time.Time        `json:"updatedAt"`
	Checks    []PublicCheck    `json:"checks"`
	Incidents []PublicIncident `json:"incidents" description:"Of the last 30 days, the last ones first"`
}

type shown struct {
	page  PublicPage
	until time.Time
}

// Public returns a status page for anybody who knows its address.
func (s *Service) Public(ctx context.Context, slug string) (PublicPage, error) {
	now := s.Now()
	s.mu.Lock()
	old, ok := s.shown[slug]
	s.mu.Unlock()
	if ok && s.Checks.On() && now.Before(old.until) {
		return old.page, nil
	}
	q := s.Store.Read()
	r, err := q.FindStatusPage(ctx, slug)
	if meta.NotFound(err) {
		return PublicPage{}, apperr.NotFound()
	}
	if err != nil {
		return PublicPage{}, err
	}
	if !s.Checks.On() { // what it showed last is not true any more
		return PublicPage{}, apperr.New(http.StatusServiceUnavailable, "checks_off", "checks.err.pageOff")
	}
	org, err := q.GetOrg(ctx, r.OrgID)
	if err != nil {
		return PublicPage{}, err
	}
	rows, err := q.ListShownChecks(ctx, db.ListShownChecksParams{OrgID: r.OrgID, PageID: r.ID})
	if err != nil {
		return PublicPage{}, err
	}
	out := PublicPage{Title: r.Title, Text: r.Text, Today: s.firstDay(org.Timezone, 1), UpdatedAt: now.UTC(), Checks: []PublicCheck{}, Incidents: []PublicIncident{}}
	for _, row := range rows {
		c := row.Check
		one := PublicCheck{Name: row.PublicName, State: s.stateOf(c), Days: []PublicDay{}}
		if one.State != Up && one.State != Down {
			one.State = Unknown
		}
		days, err := q.ListDaysOfCheck(ctx, db.ListDaysOfCheckParams{OrgID: r.OrgID, CheckID: c.ID, Day: s.firstDay(org.Timezone, pageDays)})
		if err != nil {
			return PublicPage{}, err
		}
		good, total := int64(0), int64(0)
		for _, d := range days {
			good, total = good+d.Good, total+d.Total
			one.Days = append(one.Days, PublicDay{d.Day, float64(d.Good) / float64(d.Total) * 100})
		}
		if total > 0 {
			one.Uptime = core.Ptr(float64(good) / float64(total) * 100)
		}
		out.Checks = append(out.Checks, one)
		list, err := q.ListIncidents(ctx, db.ListIncidentsParams{OrgID: r.OrgID, CheckID: c.ID, Limit: maxIncidents})
		if err != nil {
			return PublicPage{}, err
		}
		for _, i := range list {
			if i.EndedAt == nil || *i.EndedAt > now.Add(-publicIncidents).UnixMilli() {
				out.Incidents = append(out.Incidents, PublicIncident{row.PublicName, core.Millis(i.StartedAt), core.MillisPtr(i.EndedAt)})
			}
		}
	}
	slices.SortStableFunc(out.Incidents, func(a, b PublicIncident) int { return b.StartedAt.Compare(a.StartedAt) })
	out.Incidents = out.Incidents[:min(len(out.Incidents), maxIncidents)]
	s.mu.Lock()
	s.shown[slug] = shown{out, now.Add(shownFor)}
	s.mu.Unlock()
	return out, nil
}
