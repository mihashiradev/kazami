package httpapi

import (
	"context"

	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/org"
)

func (a *api) orgs(ctx context.Context, c *call, _ none) (list[org.Summary], error) {
	items, err := a.Org.Orgs(ctx, c.who)
	return list[org.Summary]{items}, err
}

func (a *api) createOrg(ctx context.Context, c *call, in org.CreateInput) (core.OrgInfo, error) {
	return a.Org.Create(ctx, c.who, in)
}

func (a *api) getOrg(_ context.Context, c *call, _ orgPath) (org.Details, error) {
	return a.Org.Get(c.org), nil
}

type updateOrgIn struct {
	orgPath
	ifMatch
	org.Patch
}

func (a *api) updateOrg(ctx context.Context, c *call, in updateOrgIn) (org.Details, error) {
	return a.Org.Update(ctx, c.who, c.org, in.IfMatch, in.Patch)
}

// confirmName is the name typed by the person who deletes something for good.
type confirmName struct {
	Name string `json:"name" description:"Exact name of what is deleted"`
}

// ForceRequestBody tells the OpenAPI generator that this DELETE has a body.
func (confirmName) ForceRequestBody() {}

type deleteOrgIn struct {
	orgPath
	confirmName
}

func (a *api) deleteOrg(ctx context.Context, c *call, in deleteOrgIn) (empty, error) {
	return empty{}, a.Org.Delete(ctx, c.who, c.org, in.Name)
}

func (a *api) switchOrg(ctx context.Context, c *call, _ orgPath) (empty, error) {
	return empty{}, a.Org.Switch(ctx, c.who, c.org)
}

func (a *api) leaveOrg(ctx context.Context, c *call, _ orgPath) (empty, error) {
	return empty{}, a.Org.Leave(ctx, c.who, c.org)
}

// ——— People and roles ———

func (a *api) users(ctx context.Context, c *call, _ orgPath) (list[org.User], error) {
	items, err := a.Org.Users(ctx, c.org)
	return list[org.User]{items}, err
}

type updateUserIn struct {
	orgItemPath
	org.UserPatch
}

func (a *api) updateUser(ctx context.Context, c *call, in updateUserIn) (org.User, error) {
	return a.Org.UpdateUser(ctx, c.who, c.org, in.ID, in.UserPatch)
}

func (a *api) removeUser(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Org.RemoveUser(ctx, c.who, c.org, in.ID)
}

func (a *api) resetMFA(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Org.ResetMFA(ctx, c.who, c.org, in.ID)
}

func (a *api) roles(ctx context.Context, c *call, _ orgPath) (list[org.Role], error) {
	items, err := a.Org.Roles(ctx, c.org)
	return list[org.Role]{items}, err
}

type createRoleIn struct {
	orgPath
	org.RoleInput
}

func (a *api) createRole(ctx context.Context, c *call, in createRoleIn) (org.Role, error) {
	return a.Org.CreateRole(ctx, c.who, c.org, in.RoleInput)
}

type updateRoleIn struct {
	orgItemPath
	ifMatch
	org.RolePatch
}

func (a *api) updateRole(ctx context.Context, c *call, in updateRoleIn) (org.Role, error) {
	return a.Org.UpdateRole(ctx, c.who, c.org, in.IfMatch, in.ID, in.RolePatch)
}

func (a *api) deleteRole(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Org.DeleteRole(ctx, c.who, c.org, in.ID)
}

// ——— Projects ———

func (a *api) projects(ctx context.Context, c *call, _ orgPath) (list[org.Project], error) {
	items, err := a.Org.Projects(ctx, c.who, c.org)
	return list[org.Project]{items}, err
}

type createProjectIn struct {
	orgPath
	org.ProjectInput
}

func (a *api) createProject(ctx context.Context, c *call, in createProjectIn) (org.Project, error) {
	return a.Org.CreateProject(ctx, c.who, c.org, in.ProjectInput)
}

func (a *api) project(ctx context.Context, c *call, in orgItemPath) (org.Project, error) {
	return a.Org.Project(ctx, c.org, in.ID)
}

type updateProjectIn struct {
	orgItemPath
	ifMatch
	org.ProjectPatch
}

func (a *api) updateProject(ctx context.Context, c *call, in updateProjectIn) (org.Project, error) {
	return a.Org.UpdateProject(ctx, c.who, c.org, in.IfMatch, in.ID, in.ProjectPatch)
}

type deleteProjectIn struct {
	orgItemPath
	confirmName
}

func (a *api) deleteProject(ctx context.Context, c *call, in deleteProjectIn) (empty, error) {
	return empty{}, a.Org.DeleteProject(ctx, c.who, c.org, in.ID, in.Name)
}

type addMemberIn struct {
	orgItemPath
	org.MemberInput
}

func (a *api) addMember(ctx context.Context, c *call, in addMemberIn) (org.NewMember, error) {
	out, err := a.Org.AddMember(ctx, c.who, c.org, in.ID, in.MemberInput)
	if out.Invite != nil {
		inv := translated(c, *out.Invite)
		out.Invite = &inv
	}
	return out, err
}

type memberPath struct {
	orgItemPath
	UserID string `path:"userId" json:"-" description:"Id of a person or of an invitation"`
}

type updateMemberIn struct {
	memberPath
	org.MemberPatch
}

func (a *api) updateMember(ctx context.Context, c *call, in updateMemberIn) (org.Member, error) {
	return a.Org.UpdateMember(ctx, c.who, c.org, in.ID, in.UserID, in.Role)
}

func (a *api) removeMember(ctx context.Context, c *call, in memberPath) (empty, error) {
	return empty{}, a.Org.RemoveMember(ctx, c.who, c.org, in.ID, in.UserID)
}
