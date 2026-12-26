package org

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	projectSlugMax = 24
	projectNameMax = 40
	maxProjects    = 500
)

// Project separates hosts, data and people inside an organization.
type Project struct {
	ID            string            `json:"id" description:"Short name, never changes"`
	Version       int64             `json:"version"`
	Name          string            `json:"name"`
	Letter        string            `json:"letter"`
	Tint          string            `json:"tint" enum:"blue,green,orange,ink"`
	Description   string            `json:"description"`
	RetentionDays *int64            `json:"retentionDays" enum:"7,14,30,90,180" description:"null means as in the organization"`
	CreatedAt     time.Time         `json:"createdAt"`
	Role          string            `json:"role" enum:",owner,admin,editor,viewer" description:"Role of the caller in this project, empty if there is none"`
	Permissions   map[string]string `json:"permissions" description:"What the caller may do here: the wider of the roles in the organization and in the project"`
	Members       []Member          `json:"members"`
}

// Member is a person with a role in a project or someone invited to it.
type Member struct {
	ID         string     `json:"id" description:"Id of the person, or of the invitation while it is not accepted"`
	Name       string     `json:"name" description:"Empty until the invitation is accepted"`
	Email      string     `json:"email"`
	Role       string     `json:"role" enum:"owner,admin,editor,viewer"`
	Invited    bool       `json:"invited"`
	InvitedAt  *time.Time `json:"invitedAt"`
	LastSeenAt *time.Time `json:"lastSeenAt"`
}

func projectOf(m *core.Membership, p db.Project, members []Member) Project {
	return Project{
		ID: p.ID, Version: p.Version, Name: p.Name, Letter: p.Letter, Tint: p.Tint, Description: p.Description, RetentionDays: p.RetentionDays,
		CreatedAt: core.Millis(p.CreatedAt), Role: m.Projects[p.ID], Permissions: m.InProject(p.ID).Strings(), Members: append([]Member{}, members...),
	}
}

// projectMembers collects people of all projects of an organization by project.
func projectMembers(ctx context.Context, q *db.Queries, orgID string) (map[string][]Member, error) {
	rows, err := q.ListProjectMembers(ctx, orgID)
	if err != nil {
		return nil, err
	}
	invites, err := q.ListInvites(ctx, orgID)
	if err != nil {
		return nil, err
	}
	out := map[string][]Member{}
	for _, r := range rows {
		pm := r.ProjectMember
		out[pm.ProjectID] = append(out[pm.ProjectID], Member{
			ID: r.User.ID, Name: r.User.Name, Email: r.User.Email, Role: pm.Role, LastSeenAt: core.MillisPtr(r.User.LastSeenAt),
		})
	}
	for _, r := range invites {
		grants, err := core.ParseGrants(r.Invite.Projects)
		if err != nil {
			return nil, err
		}
		for _, g := range grants {
			out[g.ID] = append(out[g.ID], Member{
				ID: r.Invite.ID, Email: r.Invite.Email, Role: g.Role, Invited: true, InvitedAt: core.MillisPtr(&r.Invite.UpdatedAt),
			})
		}
	}
	return out, nil
}

// Projects lists the projects the caller may see.
func (s *Service) Projects(ctx context.Context, who *core.Identity, m *core.Membership) ([]Project, error) {
	q := s.Store.Read()
	in := db.ListProjectsParams{OrgID: m.Org.ID, UserID: who.User.ID}
	if m.Perms.Allow(authz.Projects, authz.Read) {
		in.AllProjects = 1
	}
	rows, err := q.ListProjects(ctx, in)
	if err != nil {
		return nil, err
	}
	members, err := projectMembers(ctx, q, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Project, 0, len(rows))
	for _, p := range rows {
		out = append(out, projectOf(m, p, members[p.ID]))
	}
	return out, nil
}

// Project reads one project.
func (s *Service) Project(ctx context.Context, m *core.Membership, projectID string) (Project, error) {
	return readProject(ctx, s.Store.Read(), m, projectID)
}

func getProject(ctx context.Context, q *db.Queries, m *core.Membership, projectID string) (db.Project, error) {
	p, err := q.GetProject(ctx, db.GetProjectParams{OrgID: m.Org.ID, ID: projectID})
	if meta.NotFound(err) {
		return p, apperr.NotFound()
	}
	return p, err
}

func readProject(ctx context.Context, q *db.Queries, m *core.Membership, projectID string) (Project, error) {
	p, err := getProject(ctx, q, m, projectID)
	if err != nil {
		return Project{}, err
	}
	members, err := projectMembers(ctx, q, m.Org.ID)
	return projectOf(m, p, members[p.ID]), err
}

func freeProjectName(ctx context.Context, q *db.Queries, orgID, name, except string) (count int, err error) {
	rows, err := q.ListProjects(ctx, db.ListProjectsParams{OrgID: orgID, AllProjects: 1})
	if err != nil {
		return 0, err
	}
	for _, p := range rows {
		if p.ID != except && strings.EqualFold(p.Name, name) {
			return 0, apperr.Field("name", "projects.create.nameTaken")
		}
	}
	return len(rows), nil
}

func (s *Service) auditProject(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action string, p db.Project, params map[string]any, diff map[string]audit.Change) error {
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: "project", TargetID: p.ID, TargetName: p.Name, Params: params, Diff: diff,
	})
}

func firstLetter(name string) string {
	r, _ := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(r))
}

// ProjectInput is the form of a new project.
type ProjectInput struct {
	Name        string `json:"name" minLength:"1" maxLength:"40"`
	Tint        string `json:"tint" enum:"blue,green,orange,ink"`
	Description string `json:"description,omitempty" maxLength:"200"`
}

// CreateProject makes a project owned by the caller.
func (s *Service) CreateProject(ctx context.Context, who *core.Identity, m *core.Membership, in ProjectInput) (Project, error) {
	in.Name, in.Description = oneLine(in.Name), oneLine(in.Description)
	f := apperr.Fields{}
	if !valid.Text(in.Name, 1, projectNameMax) {
		f.Add("name", "err.name", "n", projectNameMax)
	}
	if !valid.Text(in.Description, 0, 200) {
		f.Add("description", "err.long", "n", 200)
	}
	if !slices.Contains(tints, in.Tint) {
		f.Add("tint", "err.value")
	}
	if err := f.Err(); err != nil {
		return Project{}, err
	}
	now := s.Now().UnixMilli()
	base := valid.Slugify(in.Name, projectSlugMax)
	if base == "" {
		base = "project"
	}
	p := db.Project{
		OrgID: m.Org.ID, StoreID: id.New(), Name: in.Name, Letter: firstLetter(in.Name), Tint: in.Tint,
		Description: in.Description, CreatedAt: now, Version: 1,
	}
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		count, err := freeProjectName(ctx, q, m.Org.ID, p.Name, "")
		if err != nil {
			return err
		}
		if count >= maxProjects {
			return apperr.Field("name", "err.tooMany", "n", maxProjects)
		}
		p.ID, err = freeName(base, projectSlugMax, true, func(slug string) (bool, error) {
			_, err := q.GetProject(ctx, db.GetProjectParams{OrgID: m.Org.ID, ID: slug})
			if meta.NotFound(err) {
				return false, nil
			}
			return true, err
		})
		if err != nil {
			return err
		}
		if err := q.CreateProject(ctx, db.CreateProjectParams{
			OrgID: p.OrgID, ID: p.ID, StoreID: p.StoreID, Name: p.Name, Letter: p.Letter, Tint: p.Tint, Description: p.Description,
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		if err := q.SetProjectMember(ctx, db.SetProjectMemberParams{
			OrgID: p.OrgID, ProjectID: p.ID, UserID: who.User.ID, Role: authz.Owner, CreatedAt: now,
		}); err != nil {
			return err
		}
		return s.auditProject(ctx, q, who, m, audit.CreateProject, p, nil, nil)
	})
	if err != nil {
		return Project{}, err
	}
	mine := *m
	mine.Projects = map[string]string{p.ID: authz.Owner}
	return projectOf(&mine, p, []Member{{
		ID: who.User.ID, Name: who.User.Name, Email: who.User.Email, Role: authz.Owner, LastSeenAt: core.MillisPtr(who.User.LastSeenAt),
	}}), nil
}

// ProjectPatch holds the fields to change; missing ones keep the old value.
type ProjectPatch struct {
	Name          *string `json:"name,omitempty" minLength:"1" maxLength:"40"`
	Letter        *string `json:"letter,omitempty" minLength:"1" maxLength:"1"`
	Tint          *string `json:"tint,omitempty" enum:"blue,green,orange,ink"`
	Description   *string `json:"description,omitempty" maxLength:"200"`
	RetentionDays *int64  `json:"retentionDays,omitempty" enum:"0,7,14,30,90,180" description:"0 means as in the organization"`
	Confirm       bool    `json:"confirm,omitempty" description:"Required when data will be kept for less time: older data is deleted"`
}

func (in *ProjectPatch) check() error {
	f := apperr.Fields{}
	if in.Name != nil {
		if *in.Name = oneLine(*in.Name); !valid.Text(*in.Name, 1, projectNameMax) {
			f.Add("name", "err.name", "n", projectNameMax)
		}
	}
	if in.Letter != nil {
		*in.Letter = strings.TrimSpace(*in.Letter)
		if !valid.Text(*in.Letter, 1, 1) {
			f.Add("letter", "err.value")
		} else {
			*in.Letter = firstLetter(*in.Letter)
		}
	}
	if in.Tint != nil && !slices.Contains(tints, *in.Tint) {
		f.Add("tint", "err.value")
	}
	if in.Description != nil {
		if *in.Description = oneLine(*in.Description); !valid.Text(*in.Description, 0, 200) {
			f.Add("description", "err.long", "n", 200)
		}
	}
	if in.RetentionDays != nil && !slices.Contains([]int64{0, 7, 14, 30, 90, 180}, *in.RetentionDays) {
		f.Add("retentionDays", "err.value")
	}
	return f.Err()
}

// UpdateProject changes a project. version is the value of If-Match, 0 if there was none.
func (s *Service) UpdateProject(ctx context.Context, who *core.Identity, m *core.Membership, version int64, projectID string, in ProjectPatch) (Project, error) {
	if err := in.check(); err != nil {
		return Project{}, err
	}
	var out Project
	retention := false
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		p, err := getProject(ctx, q, m, projectID)
		if err != nil {
			return err
		}
		if version != 0 && version != p.Version {
			return apperr.Stale()
		}
		if in.Name != nil {
			if _, err := freeProjectName(ctx, q, m.Org.ID, *in.Name, p.ID); err != nil {
				return err
			}
		}
		var days int64
		if p.RetentionDays != nil {
			days = *p.RetentionDays
		}
		diff := map[string]audit.Change{}
		change(diff, "name", &p.Name, in.Name)
		change(diff, "letter", &p.Letter, in.Letter)
		change(diff, "tint", &p.Tint, in.Tint)
		change(diff, "description", &p.Description, in.Description)
		change(diff, "retentionDays", &days, in.RetentionDays)
		if _, retention = diff["retentionDays"]; retention && !in.Confirm {
			if err := s.keepsLonger(ctx, q, p, days); err != nil {
				return err
			}
		}
		if len(diff) > 0 {
			p.RetentionDays = nil
			if days > 0 {
				p.RetentionDays = &days
			}
			if _, err := q.UpdateProject(ctx, db.UpdateProjectParams{
				Name: p.Name, Letter: p.Letter, Tint: p.Tint, Description: p.Description, RetentionDays: p.RetentionDays,
				UpdatedAt: s.Now().UnixMilli(), OrgID: p.OrgID, ID: p.ID, Version: p.Version,
			}); err != nil {
				return err
			}
			if err := s.auditProject(ctx, q, who, m, audit.UpdateProject, p, nil, diff); err != nil {
				return err
			}
		}
		out, err = readProject(ctx, q, m, p.ID)
		return err
	})
	if err == nil && retention {
		s.applyRetention(m.Org.ID)
	}
	return out, err
}

// keepsLonger fails if the new term of a project is shorter than the one that works now.
func (s *Service) keepsLonger(ctx context.Context, q *db.Queries, p db.Project, days int64) error {
	org, err := q.GetRetention(ctx, p.OrgID)
	if err != nil {
		return err
	}
	term := func(days int64) int64 {
		if days == 0 {
			return org.MetricsDays
		}
		return days
	}
	old := int64(0)
	if p.RetentionDays != nil {
		old = *p.RetentionDays
	}
	if term(days) < term(old) {
		return confirmRetention()
	}
	return nil
}

// ownsProject reports whether the caller may do what only owners of a project may:
// delete it and make other owners.
func ownsProject(m *core.Membership, projectID string) bool {
	owner := m.Projects[projectID] == authz.Owner && m.InProject(projectID).Allow(authz.Projects, authz.Write)
	return owner || m.Perms.Allow(authz.Projects, authz.Write)
}

// mayGrant checks that the caller may give or take away a role in a project.
func mayGrant(m *core.Membership, projectID, role string) error {
	if !m.InProject(projectID).Allow(authz.Projects, authz.Write) {
		return apperr.Forbidden("projects:write")
	}
	if role == authz.Owner && !ownsProject(m, projectID) {
		return apperr.Forbidden("owner")
	}
	return nil
}

// DeleteProject deletes a project without hosts.
func (s *Service) DeleteProject(ctx context.Context, who *core.Identity, m *core.Membership, projectID, name string) error {
	if !ownsProject(m, projectID) {
		return apperr.Forbidden("owner")
	}
	var store manager.Key
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		p, err := getProject(ctx, q, m, projectID)
		if err != nil {
			return err
		}
		store = manager.Key{Org: p.OrgID, Store: p.StoreID}
		if strings.TrimSpace(name) != p.Name {
			return apperr.Field("name", "err.confirmName")
		}
		n, err := q.CountProjectHosts(ctx, db.CountProjectHostsParams{OrgID: p.OrgID, ProjectID: &p.ID})
		if err != nil {
			return err
		}
		if n > 0 {
			return apperr.New(http.StatusConflict, "project_has_hosts", "err.projectHosts")
		}
		invites, err := q.ListInvites(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		for _, r := range invites {
			if err := s.setGrant(ctx, q, r.Invite, p.ID, ""); err != nil {
				return err
			}
		}
		// Programs keep sending with these keys, their data belongs to no project now.
		if err := q.UnbindIngestKeys(ctx, db.UnbindIngestKeysParams{OrgID: p.OrgID, ProjectID: &p.ID}); err != nil {
			return err
		}
		if err := q.UnbindSources(ctx, db.UnbindSourcesParams{OrgID: p.OrgID, ProjectID: &p.ID}); err != nil {
			return err
		}
		if err := q.UnbindChecks(ctx, db.UnbindChecksParams{OrgID: p.OrgID, ProjectID: &p.ID}); err != nil {
			return err
		}
		if err := q.DeleteMetricMetadata(ctx, db.DeleteMetricMetadataParams{OrgID: p.OrgID, StoreID: p.StoreID}); err != nil {
			return err
		}
		if _, err := q.DeleteProject(ctx, db.DeleteProjectParams{OrgID: p.OrgID, ID: p.ID}); err != nil {
			return err
		}
		return s.auditProject(ctx, q, who, m, audit.RemoveProject, p, nil, nil)
	})
	if err != nil {
		return err
	}
	s.dropped(store)
	// If the hub stops now, the daily round of the manager finds the files.
	s.Go("drop-project", func(ctx context.Context) error { return s.Stores.Drop(ctx, store) })
	return nil
}

// setGrant changes the role that an invitation gives in a project; an empty role removes it.
func (s *Service) setGrant(ctx context.Context, q *db.Queries, inv db.Invite, projectID, role string) error {
	old, err := core.ParseGrants(inv.Projects)
	if err != nil {
		return err
	}
	grants := slices.DeleteFunc(slices.Clone(old), func(g core.ProjectGrant) bool { return g.ID == projectID })
	if role != "" {
		grants = append(grants, core.ProjectGrant{ID: projectID, Role: role})
	} else if len(grants) == len(old) {
		return nil
	}
	raw, err := json.Marshal(grants)
	if err != nil {
		return err
	}
	return q.SetInviteProjects(ctx, db.SetInviteProjectsParams{Projects: string(raw), ID: inv.ID})
}

// MemberInput is the form that adds a person to a project.
type MemberInput struct {
	Email string `json:"email"`
	Role  string `json:"role" enum:"owner,admin,editor,viewer"`
}

// NewMember is the added person and, if they are new to the organization, the invitation to it.
type NewMember struct {
	Member Member  `json:"member"`
	Invite *Invite `json:"invite"`
}

// AddMember gives a person a role in a project. Someone who is not in the organization yet
// is also invited to it, as a viewer.
func (s *Service) AddMember(ctx context.Context, who *core.Identity, m *core.Membership, projectID string, in MemberInput) (NewMember, error) {
	in.Email = valid.NormEmail(in.Email)
	f := apperr.Fields{}
	if !valid.Email(in.Email) {
		f.Add("email", "setup.owner.emailErr")
	}
	if authz.ProjectRole(in.Role) == nil {
		f.Add("role", "err.value")
	}
	if err := f.Err(); err != nil {
		return NewMember{}, err
	}
	if err := mayGrant(m, projectID, in.Role); err != nil {
		return NewMember{}, err
	}
	var out NewMember
	var token string
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		p, err := getProject(ctx, q, m, projectID)
		if err != nil {
			return err
		}
		members, err := projectMembers(ctx, q, m.Org.ID)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(members[p.ID], func(x Member) bool { return x.Email == in.Email }) {
			return apperr.Field("email", "projects.settings.alreadyMember")
		}
		if out, token, err = s.addMember(ctx, q, who, m, p, in); err != nil {
			return err
		}
		return s.auditProject(ctx, q, who, m, audit.AddToProject, p, map[string]any{"email": in.Email, "role": in.Role}, nil)
	})
	if err != nil || token == "" {
		return out, err
	}
	list := []Invite{*out.Invite}
	err = s.deliver(ctx, who, m, i18n.Lang(who.User.Lang), list, []string{token})
	out.Invite = &list[0]
	return out, err
}

// addMember stores the role: in the project for a member of the organization, in the invitation for others.
func (s *Service) addMember(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, p db.Project, in MemberInput) (out NewMember, token string, err error) {
	now := s.Now().UnixMilli()
	user, err := q.GetUserByEmail(ctx, in.Email)
	if err != nil && !meta.NotFound(err) {
		return out, "", err
	}
	if err == nil {
		_, err := q.GetMember(ctx, db.GetMemberParams{OrgID: m.Org.ID, UserID: user.ID})
		if err == nil {
			out.Member = Member{ID: user.ID, Name: user.Name, Email: user.Email, Role: in.Role, LastSeenAt: core.MillisPtr(user.LastSeenAt)}
			return out, "", q.SetProjectMember(ctx, db.SetProjectMemberParams{
				OrgID: m.Org.ID, ProjectID: p.ID, UserID: user.ID, Role: in.Role, CreatedAt: now,
			})
		}
		if !meta.NotFound(err) {
			return out, "", err
		}
	}
	out.Member = Member{Email: in.Email, Role: in.Role, Invited: true, InvitedAt: core.MillisPtr(&now)}
	pending, err := q.GetPendingInvite(ctx, db.GetPendingInviteParams{OrgID: m.Org.ID, Email: in.Email})
	if err == nil && pending.ExpiresAt > now {
		out.Member.ID = pending.ID
		return out, "", s.setGrant(ctx, q, pending, p.ID, in.Role) // the letter has been sent already
	}
	if err != nil && !meta.NotFound(err) {
		return out, "", err
	}
	// An invited person sees the whole organization as a viewer, so the caller must be able to give that.
	if !m.Perms.Covers(authz.SystemRole(authz.Viewer)) {
		return out, "", apperr.New(403, "forbidden", "err.inviteViewer")
	}
	raw, err := json.Marshal([]core.ProjectGrant{{ID: p.ID, Role: in.Role}})
	if err != nil {
		return out, "", err
	}
	inv, token, err := s.newInvite(ctx, q, who, m, in.Email, authz.Viewer, string(raw))
	out.Member.ID, out.Invite = inv.ID, &inv
	return out, token, err
}

// memberOf finds a person or an invitation in a project.
func memberOf(ctx context.Context, q *db.Queries, m *core.Membership, projectID, memberID string) (db.Project, Member, error) {
	p, err := getProject(ctx, q, m, projectID)
	if err != nil {
		return p, Member{}, err
	}
	members, err := projectMembers(ctx, q, m.Org.ID)
	if err != nil {
		return p, Member{}, err
	}
	n := slices.IndexFunc(members[p.ID], func(x Member) bool { return x.ID == memberID })
	if n < 0 {
		return p, Member{}, apperr.NotFound()
	}
	return p, members[p.ID][n], nil
}

// keepProjectOwner refuses to take the only owner of a project away.
func keepProjectOwner(ctx context.Context, q *db.Queries, p db.Project, x Member) error {
	if x.Role != authz.Owner || x.Invited {
		return nil
	}
	n, err := q.CountProjectOwners(ctx, db.CountProjectOwnersParams{OrgID: p.OrgID, ProjectID: p.ID})
	if err == nil && n <= 1 {
		return conflict("last_owner", "projects.settings.lastOwnerRole")
	}
	return err
}

// MemberPatch is a new role of a person in a project.
type MemberPatch struct {
	Role string `json:"role" enum:"owner,admin,editor,viewer"`
}

// UpdateMember changes the role of a person in a project.
func (s *Service) UpdateMember(ctx context.Context, who *core.Identity, m *core.Membership, projectID, memberID, role string) (Member, error) {
	if authz.ProjectRole(role) == nil {
		return Member{}, apperr.Field("role", "err.value")
	}
	return s.changeMember(ctx, who, m, projectID, memberID, role)
}

// RemoveMember takes a person out of a project; the membership in the organization stays.
func (s *Service) RemoveMember(ctx context.Context, who *core.Identity, m *core.Membership, projectID, memberID string) error {
	_, err := s.changeMember(ctx, who, m, projectID, memberID, "")
	return err
}

// changeMember sets a role, an empty one removes the person.
func (s *Service) changeMember(ctx context.Context, who *core.Identity, m *core.Membership, projectID, memberID, role string) (Member, error) {
	var out Member
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		p, x, err := memberOf(ctx, q, m, projectID, memberID)
		if err != nil {
			return err
		}
		out = x
		if x.Role == role {
			return nil
		}
		if err := mayGrant(m, p.ID, x.Role); err != nil {
			return err
		}
		if err := mayGrant(m, p.ID, role); err != nil {
			return err
		}
		if err := keepProjectOwner(ctx, q, p, x); err != nil {
			return err
		}
		out.Role = role
		params := map[string]any{"email": x.Email}
		action := audit.RemoveFromProject
		if role != "" {
			action = audit.SetProjectRole
			params["role"] = role
		}
		switch {
		case x.Invited:
			inv, err := q.GetInvite(ctx, db.GetInviteParams{OrgID: m.Org.ID, ID: x.ID})
			if err != nil {
				return err
			}
			if err := s.setGrant(ctx, q, inv, p.ID, role); err != nil {
				return err
			}
		case role == "":
			if _, err := q.DeleteProjectMember(ctx, db.DeleteProjectMemberParams{OrgID: p.OrgID, ProjectID: p.ID, UserID: x.ID}); err != nil {
				return err
			}
		default:
			if err := q.SetProjectMember(ctx, db.SetProjectMemberParams{
				OrgID: p.OrgID, ProjectID: p.ID, UserID: x.ID, Role: role, CreatedAt: s.Now().UnixMilli(),
			}); err != nil {
				return err
			}
		}
		return s.auditProject(ctx, q, who, m, action, p, params, nil)
	})
	return out, err
}
