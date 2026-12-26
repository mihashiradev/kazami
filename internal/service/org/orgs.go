package org

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/alerts"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/dashboards"
	"github.com/mihashiradev/kazami/internal/service/notify"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	orgSlugMax  = 40
	metricsDays = 30
	logsDays    = 14
	tracesDays  = 7
)

var tints = []string{"blue", "green", "orange", "ink"}

// Summary is an organization in the list of the person.
type Summary struct {
	core.OrgInfo
	Members     int64 `json:"members" description:"People with access"`
	IPAllowed   bool  `json:"ipAllowed" description:"False when the organization does not accept connections from this address"`
	SSORequired bool  `json:"ssoRequired" description:"True when the organization lets the person in only through its own identity provider, and this session was started in another way"`
}

// Orgs lists the organizations of the person.
func (s *Service) Orgs(ctx context.Context, who *core.Identity) ([]Summary, error) {
	sizes, err := s.Store.Read().ListOrgSizes(ctx, who.User.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(who.Orgs))
	for _, m := range who.Orgs {
		o := Summary{OrgInfo: m.Info(), IPAllowed: m.IPAllowed, SSORequired: m.SSORequired}
		for _, n := range sizes {
			if n.OrgID == m.Org.ID {
				o.Members = n.Members
			}
		}
		out = append(out, o)
	}
	return out, nil
}

// Details is an organization with what only its settings show.
type Details struct {
	core.OrgInfo
	Version      int64  `json:"version"`
	ContactEmail string `json:"contactEmail"`
}

// Get reads the settings of an organization.
func (s *Service) Get(m *core.Membership) Details {
	return Details{OrgInfo: m.Info(), Version: m.Org.Version, ContactEmail: m.Org.ContactEmail}
}

func nameTaken(who *core.Identity, name, except string) bool {
	return slices.ContainsFunc(who.Orgs, func(m core.Membership) bool { return m.Org.ID != except && strings.EqualFold(m.Org.Name, name) })
}

// oneLine trims a text and joins repeated spaces.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// CreateInput is the form of a new organization.
type CreateInput struct {
	Name     string `json:"name" minLength:"2" maxLength:"60"`
	Slug     string `json:"slug,omitempty" description:"Made from the name when empty; cannot be changed later"`
	Tint     string `json:"tint,omitempty" enum:"blue,green,orange,ink"`
	CopyFrom string `json:"copyFrom,omitempty" description:"Short name of an organization to take settings from"`
	Starters *bool  `json:"starters,omitempty" description:"Add the starter dashboards and rules of alerts, true by default; a copy gets those of the other organization"`
	Switch   bool   `json:"switch,omitempty" description:"Make it the current organization"`
}

// Create makes an organization owned by the caller. Only people who already manage one may do it.
func (s *Service) Create(ctx context.Context, who *core.Identity, in CreateInput) (core.OrgInfo, error) {
	manages := func(m core.Membership) bool { return authz.IsAdmin(m.Role.ID) && m.Closed() == nil }
	first := slices.IndexFunc(who.Orgs, manages)
	if first < 0 {
		return core.OrgInfo{}, apperr.Forbidden("admin")
	}
	base := &who.Orgs[first]
	in.Name = oneLine(in.Name)
	f := apperr.Fields{}
	if !valid.Text(in.Name, 2, 60) {
		f.Add("name", "setup.org.nameErr")
	} else if nameTaken(who, in.Name, "") {
		f.Add("name", "orgs.err.nameTaken")
	}
	auto := in.Slug == ""
	if auto {
		if in.Slug = valid.Slugify(in.Name, orgSlugMax); !valid.Slug(in.Slug) {
			in.Slug = "org"
		}
	} else if !valid.Slug(in.Slug) {
		f.Add("slug", "setup.org.slugErr")
	}
	if in.Tint == "" {
		in.Tint = tints[len(who.Orgs)%len(tints)]
	} else if !slices.Contains(tints, in.Tint) {
		f.Add("tint", "err.value")
	}
	var from *core.Membership
	if in.CopyFrom != "" {
		n := slices.IndexFunc(who.Orgs, func(m core.Membership) bool { return m.Org.Slug == in.CopyFrom && manages(m) })
		if n < 0 {
			f.Add("copyFrom", "err.value")
		} else {
			from = &who.Orgs[n]
			base = from
		}
	}
	if err := f.Err(); err != nil {
		return core.OrgInfo{}, err
	}

	now := s.Now().UnixMilli()
	org := db.Org{
		ID: id.New(), Slug: in.Slug, Name: in.Name, Tint: in.Tint, Timezone: base.Org.Timezone, WeekStart: base.Org.WeekStart,
		TimeFormat: base.Org.TimeFormat, ContactEmail: who.User.Email, CreatedAt: now, Workloads: WorkloadServices,
	}
	if from != nil {
		org.Workloads = from.Org.Workloads
		org.CopiedFrom = &from.Org.ID
	}
	err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		org.Slug, err = freeName(in.Slug, orgSlugMax, auto, func(slug string) (bool, error) {
			n, err := q.SlugExists(ctx, slug)
			return n > 0, err
		})
		if err != nil {
			return err
		}
		if org.Slug == "" {
			return apperr.Field("slug", "orgs.err.slugTaken")
		}
		if err := q.CreateOrg(ctx, db.CreateOrgParams{
			ID: org.ID, Slug: org.Slug, Name: org.Name, Tint: org.Tint, Timezone: org.Timezone, WeekStart: org.WeekStart,
			TimeFormat: org.TimeFormat, ContactEmail: org.ContactEmail, CopiedFrom: org.CopiedFrom, Workloads: org.Workloads, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		if err := newSettings(ctx, q, org.ID, from, now); err != nil {
			return err
		}
		switch {
		case from != nil:
			err = errors.Join(alerts.Copy(ctx, q, from.Org.ID, org.ID, now), notify.Copy(ctx, q, from.Org.ID, org.ID, now), dashboards.Copy(ctx, q, from.Org.ID, org.ID, now))
		case in.Starters == nil || *in.Starters:
			lang, by := i18n.Lang(who.User.Lang), who.Actor().Name
			err = errors.Join(alerts.AddStarters(ctx, q, org.ID, lang, by, now), dashboards.AddStarters(ctx, q, org.ID, lang, by, now))
		}
		if err := errors.Join(err, q.SetAlertsReady(ctx, org.ID), q.SetDashboardsReady(ctx, org.ID)); err != nil {
			return err
		}
		if err := q.AddMember(ctx, db.AddMemberParams{OrgID: org.ID, UserID: who.User.ID, RoleID: authz.Owner, JoinedAt: now}); err != nil {
			return err
		}
		if in.Switch {
			if err := q.SetCurrentOrg(ctx, db.SetCurrentOrgParams{OrgID: &org.ID, ID: who.User.ID}); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{
			OrgID: org.ID, Actor: who.Actor(), Action: audit.CreateOrg, TargetKind: "org", TargetID: org.ID, TargetName: org.Name,
		})
	})
	if err != nil {
		return core.OrgInfo{}, err
	}
	owner := core.Membership{Org: org, Role: db.Role{ID: authz.Owner, Name: authz.Owner}, Perms: authz.SystemRole(authz.Owner)}
	return owner.Info(), nil
}

// freeName returns the name itself or, if a number may be added, name-2, name-3 and so on.
// It returns an empty string when the name is taken.
func freeName(name string, maxLen int, number bool, taken func(string) (bool, error)) (string, error) {
	try := name
	for n := 2; ; n++ {
		busy, err := taken(try)
		switch {
		case err != nil:
			return "", err
		case !busy:
			return try, nil
		case !number:
			return "", nil
		}
		suffix := "-" + strconv.Itoa(n)
		try = strings.TrimRight(name[:min(len(name), maxLen-len(suffix))], "-") + suffix
	}
}

// newSettings fills in the settings of a new organization: the defaults or a copy.
func newSettings(ctx context.Context, q *db.Queries, orgID string, from *core.Membership, now int64) error {
	if err := q.CreateSecuritySettings(ctx, db.CreateSecuritySettingsParams{OrgID: orgID, UpdatedAt: now}); err != nil {
		return err
	}
	if err := q.CreateMailSettings(ctx, db.CreateMailSettingsParams{OrgID: orgID, Port: 587, Security: "starttls", UpdatedAt: now}); err != nil {
		return err
	}
	if err := q.CreateAISettings(ctx, db.CreateAISettingsParams{OrgID: orgID, UpdatedAt: now}); err != nil {
		return err
	}
	if from == nil {
		if err := q.CreateRetention(ctx, db.CreateRetentionParams{OrgID: orgID, MetricsDays: metricsDays, LogsDays: logsDays, TracesDays: tracesDays, UpdatedAt: now}); err != nil {
			return err
		}
		return q.CreateSSOSettings(ctx, db.CreateSSOSettingsParams{
			OrgID: orgID, Provider: "keycloak", Jit: true, DefaultRole: authz.Viewer, Domains: "[]", UpdatedAt: now,
		})
	}
	return copySettings(ctx, q, orgID, from, now)
}

func copySettings(ctx context.Context, q *db.Queries, orgID string, from *core.Membership, now int64) error {
	src := from.Org.ID
	keep, err := q.GetRetention(ctx, src)
	if err != nil {
		return err
	}
	if err := q.CreateRetention(ctx, db.CreateRetentionParams{OrgID: orgID, MetricsDays: keep.MetricsDays, LogsDays: keep.LogsDays, TracesDays: keep.TracesDays, UpdatedAt: now}); err != nil {
		return err
	}
	sec := from.Security
	if _, err := q.UpdateSecuritySettings(ctx, db.UpdateSecuritySettingsParams{
		PasswordLogin: true, // SSO is off until its secret is entered again
		PasswordMin:   sec.PasswordMin, Mfa: sec.Mfa, SessionHours: sec.SessionHours, IdleMinutes: sec.IdleMinutes,
		IpAllowlist: sec.IpAllowlist, AuditDays: sec.AuditDays, UpdatedAt: now, OrgID: orgID, Version: 1,
	}); err != nil {
		return err
	}
	roles, err := q.ListRoles(ctx, &src)
	if err != nil {
		return err
	}
	copies := map[string]string{}
	for _, r := range roles {
		copies[r.ID] = r.ID
		if r.System {
			continue
		}
		copies[r.ID] = id.New()
		if err := q.CreateRole(ctx, db.CreateRoleParams{
			ID: copies[r.ID], OrgID: &orgID, Name: r.Name, Description: r.Description, Perms: r.Perms, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
	}
	sso, err := q.GetSSOSettings(ctx, src)
	if err != nil {
		return err
	}
	if err := q.CopySSOSettings(ctx, db.CopySSOSettingsParams{NewOrg: orgID, DefaultRole: copies[sso.DefaultRole], Now: now, FromOrg: src}); err != nil {
		return err
	}
	mappings, err := q.ListGroupMappings(ctx, src)
	if err != nil {
		return err
	}
	for _, g := range mappings {
		if err := q.AddGroupMapping(ctx, db.AddGroupMappingParams{OrgID: orgID, GroupName: g.GroupName, RoleID: copies[g.RoleID], Position: g.Position}); err != nil {
			return err
		}
	}
	return nil
}

// What the menu shows.
const (
	WorkloadServices   = "services"
	WorkloadContainers = "containers"
)

// Patch holds the settings of an organization to change; nil keeps the old value.
type Patch struct {
	Name         *string `json:"name,omitempty" minLength:"2" maxLength:"60"`
	Tint         *string `json:"tint,omitempty" enum:"blue,green,orange,ink"`
	Timezone     *string `json:"timezone,omitempty"`
	WeekStart    *int64  `json:"weekStart,omitempty" enum:"0,1"`
	TimeFormat   *string `json:"timeFormat,omitempty" enum:"24,12"`
	ContactEmail *string `json:"contactEmail,omitempty" description:"An empty string removes it"`
	Workloads    *string `json:"workloads,omitempty" enum:"services,containers" description:"What the menu shows"`
}

func (in *Patch) check(who *core.Identity, orgID string) error {
	f := apperr.Fields{}
	if in.Name != nil {
		*in.Name = oneLine(*in.Name)
		if !valid.Text(*in.Name, 2, 60) {
			f.Add("name", "setup.org.nameErr")
		} else if nameTaken(who, *in.Name, orgID) {
			f.Add("name", "orgs.err.nameTaken")
		}
	}
	if in.Tint != nil && !slices.Contains(tints, *in.Tint) {
		f.Add("tint", "err.value")
	}
	if in.Timezone != nil && !valid.Timezone(*in.Timezone) {
		f.Add("timezone", "err.value")
	}
	if in.WeekStart != nil && *in.WeekStart != 0 && *in.WeekStart != 1 {
		f.Add("weekStart", "err.value")
	}
	if in.TimeFormat != nil && *in.TimeFormat != "24" && *in.TimeFormat != "12" {
		f.Add("timeFormat", "err.value")
	}
	if in.Workloads != nil && *in.Workloads != WorkloadServices && *in.Workloads != WorkloadContainers {
		f.Add("workloads", "err.value")
	}
	if in.ContactEmail != nil {
		*in.ContactEmail = valid.NormEmail(*in.ContactEmail)
		if *in.ContactEmail != "" && !valid.Email(*in.ContactEmail) {
			f.Add("contactEmail", "setup.owner.emailErr")
		}
	}
	return f.Err()
}

// Update changes the settings of an organization. version is the value of If-Match, 0 if there was none.
func (s *Service) Update(ctx context.Context, who *core.Identity, m *core.Membership, version int64, in Patch) (Details, error) {
	if err := in.check(who, m.Org.ID); err != nil {
		return Details{}, err
	}
	out := *m
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetOrg(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if version != 0 && version != row.Version {
			return apperr.Stale()
		}
		diff := map[string]audit.Change{}
		change(diff, "name", &row.Name, in.Name)
		change(diff, "tint", &row.Tint, in.Tint)
		change(diff, "timezone", &row.Timezone, in.Timezone)
		change(diff, "weekStart", &row.WeekStart, in.WeekStart)
		change(diff, "timeFormat", &row.TimeFormat, in.TimeFormat)
		change(diff, "contactEmail", &row.ContactEmail, in.ContactEmail)
		change(diff, "workloads", &row.Workloads, in.Workloads)
		out.Org = row
		if len(diff) == 0 {
			return nil
		}
		if _, err := q.UpdateOrg(ctx, db.UpdateOrgParams{
			Name: row.Name, Tint: row.Tint, Timezone: row.Timezone, WeekStart: row.WeekStart, TimeFormat: row.TimeFormat,
			ContactEmail: row.ContactEmail, Workloads: row.Workloads, UpdatedAt: s.Now().UnixMilli(), ID: row.ID, Version: row.Version,
		}); err != nil {
			return err
		}
		out.Org.Version++
		return audit.Record(ctx, q, s.Now(), audit.Entry{
			OrgID: row.ID, Actor: who.Actor(), Action: audit.OrgChanged, TargetKind: "org", TargetID: row.ID, TargetName: row.Name, Diff: diff,
		})
	})
	return s.Get(&out), err
}

// change sets a field to a new value, if there is one, and remembers the old.
func change[T comparable](diff map[string]audit.Change, name string, field, next *T) {
	if next == nil || *next == *field {
		return
	}
	diff[name] = audit.Change{From: *field, To: *next}
	*field = *next
}

// Switch makes an organization the current one of the person.
func (s *Service) Switch(ctx context.Context, who *core.Identity, m *core.Membership) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.SetCurrentOrg(ctx, db.SetCurrentOrgParams{OrgID: &m.Org.ID, ID: who.User.ID})
	})
}

func conflict(code, key string) error { return apperr.New(http.StatusConflict, code, key) }

// Leave takes the person out of an organization.
func (s *Service) Leave(ctx context.Context, who *core.Identity, m *core.Membership) error {
	if m.IsOwner() {
		return conflict("owner", "settings.orgs.ownerCantLeave")
	}
	if len(who.Orgs) == 1 {
		return conflict("only_org", "settings.orgs.onlyOne")
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := s.takeOut(ctx, q, m.Org.ID, who.User.ID); err != nil {
			return err
		}
		return s.auditUser(ctx, q, who, m, audit.LeaveOrg, who.User, nil)
	})
}

// Delete begins to delete an organization. It disappears for everyone at once, its rows go in the background.
func (s *Service) Delete(ctx context.Context, who *core.Identity, m *core.Membership, name string) error {
	if !m.IsOwner() {
		return apperr.Forbidden("owner")
	}
	if len(who.Orgs) == 1 {
		return conflict("only_org", "settings.orgs.onlyOne")
	}
	if strings.TrimSpace(name) != m.Org.Name {
		return apperr.Field("name", "err.confirmName")
	}
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		_, err := q.MarkOrgDeleting(ctx, db.MarkOrgDeletingParams{UpdatedAt: s.Now().UnixMilli(), ID: m.Org.ID})
		return err
	})
	if err != nil {
		return err
	}
	// Its own audit log disappears with it, so the trace stays in the log of the hub.
	s.Log.InfoContext(ctx, "organization is being deleted", "org", m.Org.Slug, "org_id", m.Org.ID, "user_id", who.User.ID)
	s.Go("delete-orgs", s.Purge)
	return nil
}

// Purge finishes deleting organizations. It also runs at start, in case the hub was stopped halfway.
func (s *Service) Purge(ctx context.Context) error {
	ids, err := s.Store.Read().ListDeletingOrgs(ctx)
	if err != nil {
		return err
	}
	for _, orgID := range ids {
		if err := s.Store.Tx(ctx, func(q *db.Queries) error { return q.DeleteOrg(ctx, orgID) }); err != nil {
			return err
		}
		s.dropped(manager.Key{Org: orgID})
		if err := s.Stores.DropOrg(ctx, orgID); err != nil {
			return err
		}
		s.Log.InfoContext(ctx, "organization is deleted", "org_id", orgID)
	}
	return nil
}
