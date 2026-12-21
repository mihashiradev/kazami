package org

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const maxRoles = 50

// Role is a set of permissions.
type Role struct {
	ID          string            `json:"id"`
	Version     int64             `json:"version"`
	Name        string            `json:"name" description:"For built-in roles it is the id"`
	Description string            `json:"description"`
	System      bool              `json:"system" description:"Built in, cannot be changed"`
	Permissions map[string]string `json:"permissions" description:"Level by area: none, read or write"`
	Users       int64             `json:"users"`
}

func roleOf(r db.Role) (Role, error) {
	perms, err := core.RolePerms(r)
	return Role{
		ID: r.ID, Version: r.Version, Name: r.Name, Description: r.Description, System: r.System, Permissions: perms.Strings(),
	}, err
}

// Roles lists built-in and own roles of an organization.
func (s *Service) Roles(ctx context.Context, m *core.Membership) ([]Role, error) {
	q := s.Store.Read()
	rows, err := q.ListRoles(ctx, &m.Org.ID)
	if err != nil {
		return nil, err
	}
	use, err := q.ListRoleUse(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Role, 0, len(rows))
	for _, r := range rows {
		role, err := roleOf(r)
		if err != nil {
			return nil, err
		}
		for _, u := range use {
			if u.RoleID == r.ID {
				role.Users = u.Users
			}
		}
		out = append(out, role)
	}
	return out, nil
}

// covers checks that the caller may hand out a role or take it away: nobody gives more
// than they have, and only an owner makes other owners.
func covers(m *core.Membership, r db.Role) error {
	if r.ID == authz.Owner && !m.IsOwner() {
		return apperr.Forbidden("owner")
	}
	perms, err := core.RolePerms(r)
	if err != nil {
		return err
	}
	if !m.Perms.Covers(perms) {
		return apperr.Forbidden("admin")
	}
	return nil
}

// giveable returns a role that the caller may give to somebody.
func (s *Service) giveable(ctx context.Context, q *db.Queries, m *core.Membership, roleID string) (db.Role, error) {
	r, err := q.GetRole(ctx, db.GetRoleParams{ID: roleID, OrgID: &m.Org.ID})
	if meta.NotFound(err) {
		return r, apperr.Field("role", "err.value")
	}
	if err != nil {
		return r, err
	}
	return r, covers(m, r)
}

// RoleInput is the form of a new role.
type RoleInput struct {
	Name        string `json:"name" minLength:"1" maxLength:"32"`
	Description string `json:"description,omitempty" maxLength:"120"`
	From        string `json:"from" description:"Id of the role whose permissions are copied"`
}

func checkRoleText(f apperr.Fields, name, description *string) {
	if name != nil {
		*name = oneLine(*name)
		if !valid.Text(*name, 1, 32) {
			f.Add("name", "err.name", "n", 32)
		}
	}
	if description != nil {
		*description = oneLine(*description)
		if !valid.Text(*description, 0, 120) {
			f.Add("description", "err.long", "n", 120)
		}
	}
}

func freeRoleName(ctx context.Context, q *db.Queries, orgID, name, except string) (count int, err error) {
	rows, err := q.ListRoles(ctx, &orgID)
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		if r.ID != except && strings.EqualFold(r.Name, name) {
			return 0, apperr.Field("name", "settings.roles.taken")
		}
	}
	return len(rows), nil
}

func (s *Service) auditRole(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action string, r db.Role, diff map[string]audit.Change) error {
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: "role", TargetID: r.ID, TargetName: r.Name, Diff: diff,
	})
}

// CreateRole makes an own role.
func (s *Service) CreateRole(ctx context.Context, who *core.Identity, m *core.Membership, in RoleInput) (Role, error) {
	f := apperr.Fields{}
	checkRoleText(f, &in.Name, &in.Description)
	if err := f.Err(); err != nil {
		return Role{}, err
	}
	var out Role
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		count, err := freeRoleName(ctx, q, m.Org.ID, in.Name, "")
		if err != nil {
			return err
		}
		if count >= maxRoles {
			return apperr.Field("name", "err.tooMany", "n", maxRoles)
		}
		base, err := q.GetRole(ctx, db.GetRoleParams{ID: in.From, OrgID: &m.Org.ID})
		if meta.NotFound(err) {
			return apperr.Field("from", "err.value")
		}
		if err != nil {
			return err
		}
		perms, err := core.RolePerms(base)
		if err != nil {
			return err
		}
		if !m.Perms.Covers(perms) {
			return apperr.Forbidden("admin")
		}
		raw, err := json.Marshal(perms.Strings())
		if err != nil {
			return err
		}
		now := s.Now().UnixMilli()
		row := db.Role{ID: id.New(), Name: in.Name, Description: in.Description, Perms: string(raw), Version: 1}
		if err := q.CreateRole(ctx, db.CreateRoleParams{
			ID: row.ID, OrgID: &m.Org.ID, Name: row.Name, Description: row.Description, Perms: row.Perms, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		if out, err = roleOf(row); err != nil {
			return err
		}
		return s.auditRole(ctx, q, who, m, audit.CreateRole, row, nil)
	})
	return out, err
}

// RolePatch holds the fields to change; nil and missing areas keep the old value.
type RolePatch struct {
	Name        *string           `json:"name,omitempty" minLength:"1" maxLength:"32"`
	Description *string           `json:"description,omitempty" maxLength:"120"`
	Permissions map[string]string `json:"permissions,omitempty" description:"New level by area: none, read or write"`
}

// ownRole loads a role that may be changed.
func ownRole(ctx context.Context, q *db.Queries, m *core.Membership, roleID string) (db.Role, error) {
	r, err := q.GetRole(ctx, db.GetRoleParams{ID: roleID, OrgID: &m.Org.ID})
	switch {
	case meta.NotFound(err):
		return r, apperr.NotFound()
	case err != nil:
		return r, err
	case r.System:
		return r, conflict("system_role", "err.systemRole")
	}
	return r, covers(m, r)
}

// UpdateRole changes an own role. version is the value of If-Match, 0 if there was none.
func (s *Service) UpdateRole(ctx context.Context, who *core.Identity, m *core.Membership, version int64, roleID string, in RolePatch) (Role, error) {
	f := apperr.Fields{}
	checkRoleText(f, in.Name, in.Description)
	next, bad := authz.ParsePerms(in.Permissions)
	if len(bad) > 0 {
		f.Add("permissions", "err.value")
	}
	if err := f.Err(); err != nil {
		return Role{}, err
	}
	var out Role
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := ownRole(ctx, q, m, roleID)
		if err != nil {
			return err
		}
		if version != 0 && version != row.Version {
			return apperr.Stale()
		}
		if in.Name != nil {
			if _, err := freeRoleName(ctx, q, m.Org.ID, *in.Name, row.ID); err != nil {
				return err
			}
		}
		diff := map[string]audit.Change{}
		change(diff, "name", &row.Name, in.Name)
		change(diff, "description", &row.Description, in.Description)
		perms, err := core.RolePerms(row)
		if err != nil {
			return err
		}
		for area, level := range next {
			if perms[area] != level {
				diff[string(area)] = audit.Change{From: perms[area].String(), To: level.String()}
				perms[area] = level
			}
		}
		if !m.Perms.Covers(perms) {
			return apperr.Forbidden("admin")
		}
		raw, err := json.Marshal(perms.Strings())
		if err != nil {
			return err
		}
		row.Perms = string(raw)
		if len(diff) > 0 {
			if _, err := q.UpdateRole(ctx, db.UpdateRoleParams{
				Name: row.Name, Description: row.Description, Perms: row.Perms, UpdatedAt: s.Now().UnixMilli(), ID: row.ID, Version: row.Version,
			}); err != nil {
				return err
			}
			row.Version++
			if err := s.auditRole(ctx, q, who, m, audit.UpdateRole, row, diff); err != nil {
				return err
			}
		}
		out, err = roleOf(row)
		return err
	})
	return out, err
}

// DeleteRole deletes an own role; everyone who had it becomes a viewer.
func (s *Service) DeleteRole(ctx context.Context, who *core.Identity, m *core.Membership, roleID string) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := ownRole(ctx, q, m, roleID)
		if err != nil {
			return err
		}
		if err := q.ReplaceMemberRole(ctx, db.ReplaceMemberRoleParams{NewRole: authz.Viewer, OrgID: m.Org.ID, OldRole: row.ID}); err != nil {
			return err
		}
		if err := q.ReplaceInviteRole(ctx, db.ReplaceInviteRoleParams{NewRole: authz.Viewer, OrgID: m.Org.ID, OldRole: row.ID}); err != nil {
			return err
		}
		if err := q.ReplaceMappingRole(ctx, db.ReplaceMappingRoleParams{NewRole: authz.Viewer, OrgID: m.Org.ID, OldRole: row.ID}); err != nil {
			return err
		}
		if err := q.ReplaceDefaultRole(ctx, db.ReplaceDefaultRoleParams{NewRole: authz.Viewer, OrgID: m.Org.ID, OldRole: row.ID}); err != nil {
			return err
		}
		if _, err := q.DeleteRole(ctx, db.DeleteRoleParams{OrgID: &m.Org.ID, ID: row.ID}); err != nil {
			return err
		}
		return s.auditRole(ctx, q, who, m, audit.RemoveRole, row, nil)
	})
}
