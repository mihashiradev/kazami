// Package core holds what all services share: dependencies, the request context
// and the identity of the caller.
package core

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"log/slog"
	"net/netip"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// Core is the set of dependencies of every service.
type Core struct {
	Store     *meta.Store
	Stores    *manager.Manager
	Keys      *crypto.Keys
	Log       *slog.Logger
	Net       safenet.Net
	PublicURL *url.URL
	// OwnPin and OwnRoots belong to a hub that signs its certificate itself: how agents recognize it.
	OwnPin   string
	OwnRoots *x509.CertPool
	// AgentToken is the key of an agent that was installed together with the hub.
	AgentToken string
	Now        func() time.Time
	// Traces tells whether the hub takes traces.
	Traces Switch
	// Checks tells whether the hub and the agents ask addresses.
	Checks Switch
	// Clusters tells whether agents are asked about clusters.
	Clusters Switch
	// Go runs a job in the background; the hub waits for it on shutdown.
	Go func(name string, job func(ctx context.Context) error)
}

// Switch is a setting of the whole hub that is read on every request.
type Switch struct{ on atomic.Bool }

// On reports the state.
func (s *Switch) On() bool { return s.on.Load() }

// Set changes the state.
func (s *Switch) Set(on bool) { s.on.Store(on) }

// Link makes an absolute address of a UI page.
func (c *Core) Link(path string) string { return c.PublicURL.String() + path }

// Client is who sends the request, before any authentication.
type Client struct {
	IP        netip.Addr
	UserAgent string
	Lang      i18n.Lang
}

// Membership is an organization of the caller.
type Membership struct {
	Org      db.Org
	Role     db.Role
	Security db.SecuritySetting
	Perms    authz.Perms
	// Projects holds the roles the caller has in single projects, by project.
	Projects map[string]string
	// Scope narrows everything when the caller is an API token.
	Scope string
	// IPAllowed is false when the address of the caller is not in the allowlist.
	IPAllowed bool
	// SSORequired means that the caller has signed in in a way that this organization does not trust.
	SSORequired bool
	// PasswordBlocked means that the organization lets this person in only through SSO.
	PasswordBlocked bool
	// AI is false when Kazami AI is turned off.
	AI bool
	// Traces is false when the hub takes none.
	Traces bool
	Checks bool
	// Clusters is true when the hub shows them.
	Clusters bool
}

// Closed explains why the caller may not enter the organization now, nil if they may.
func (m *Membership) Closed() error {
	switch {
	case !m.IPAllowed:
		return ErrIP()
	case m.SSORequired:
		return apperr.New(403, "sso_required", "err.ssoRequired")
	}
	return nil
}

// IsOwner reports whether the caller owns the organization.
func (m *Membership) IsOwner() bool { return m.Role.ID == authz.Owner }

// InProject returns what the caller may do with the things of a project: the wider
// of the role in the organization and the role in the project.
func (m *Membership) InProject(project string) authz.Perms {
	own := authz.ProjectRole(m.Projects[project])
	if m.Scope != "" {
		own = own.WithScope(m.Scope)
	}
	return m.Perms.With(own)
}

// OrgInfo is an organization as its member sees it.
type OrgInfo struct {
	ID          string            `json:"id"`
	Slug        string            `json:"slug"`
	Name        string            `json:"name"`
	Tint        string            `json:"tint" enum:"blue,green,orange,ink"`
	Timezone    string            `json:"timezone"`
	WeekStart   int64             `json:"weekStart" enum:"0,1" description:"0 is Sunday, 1 is Monday"`
	TimeFormat  string            `json:"timeFormat" enum:"24,12"`
	Workloads   string            `json:"workloads" enum:"services,containers" description:"What the menu shows; the other list is on the next tab"`
	CreatedAt   time.Time         `json:"createdAt"`
	Role        string            `json:"role" description:"Id of the role of the caller"`
	RoleName    string            `json:"roleName" description:"Name of the role; for built-in roles it is the id"`
	Permissions map[string]string `json:"permissions" description:"Level by area: none, read or write"`
	AI          bool              `json:"ai" description:"Kazami AI is on"`
	Traces      bool              `json:"traces" description:"The hub takes traces"`
	Checks      bool              `json:"checks" description:"The hub and the agents check addresses"`
	Clusters    bool              `json:"clusters" description:"The hub shows clusters such as Docker Swarm"`
}

// Info describes the organization to its member.
func (m *Membership) Info() OrgInfo {
	return OrgInfo{
		ID: m.Org.ID, Slug: m.Org.Slug, Name: m.Org.Name, Tint: m.Org.Tint, Timezone: m.Org.Timezone, WeekStart: m.Org.WeekStart,
		TimeFormat: m.Org.TimeFormat, Workloads: m.Org.Workloads, CreatedAt: Millis(m.Org.CreatedAt), Role: m.Role.ID, RoleName: m.Role.Name, Permissions: m.Perms.Strings(),
		AI: m.AI, Traces: m.Traces, Checks: m.Checks, Clusters: m.Clusters,
	}
}

// ProjectGrant is a role in a project that an invitation gives.
type ProjectGrant struct {
	ID   string `json:"id"`
	Role string `json:"role" enum:"owner,admin,editor,viewer"`
}

// ParseGrants reads the stored projects of an invitation.
func ParseGrants(raw string) ([]ProjectGrant, error) {
	list := []ProjectGrant{}
	err := json.Unmarshal([]byte(raw), &list)
	return list, err
}

// Identity is an authenticated caller: a person with a session or an API token.
type Identity struct {
	Client
	User    db.User
	Session *db.Session
	Token   *db.ApiToken
	Orgs    []Membership
	// MFASetupRequired means that a policy demands a second factor that is not set up.
	// Until then only the profile works.
	MFASetupRequired bool
}

// Actor describes the caller for the audit log.
func (i *Identity) Actor() audit.Actor {
	if i.Token != nil {
		return audit.Actor{Kind: audit.ActorToken, ID: i.Token.ID, Name: i.Token.Name, IP: i.IP.String()}
	}
	return UserActor(i.User, i.Client)
}

// UserActor describes a person who may not have a session yet.
func UserActor(u db.User, c Client) audit.Actor {
	return audit.Actor{Kind: audit.ActorUser, ID: u.ID, Name: u.Name, IP: c.IP.String()}
}

// Org finds an organization by its short name and checks the permission. An
// organization the caller does not belong to looks as if it did not exist.
func (i *Identity) Org(slug string, area authz.Area, need authz.Level) (*Membership, error) {
	for n := range i.Orgs {
		m := &i.Orgs[n]
		if m.Org.Slug != slug {
			continue
		}
		if err := m.Closed(); err != nil {
			return nil, err
		}
		if !m.Perms.Allow(area, need) {
			return nil, apperr.Forbidden(string(area) + ":" + need.String())
		}
		return m, nil
	}
	return nil, apperr.NotFound()
}

// Project finds an organization and checks the permission in one of its projects. A project
// the caller may not even look at seems not to exist.
func (i *Identity) Project(slug, project string, area authz.Area, need authz.Level) (*Membership, error) {
	m, err := i.Org(slug, area, authz.None)
	if err != nil {
		return nil, err
	}
	p := m.InProject(project)
	if !p.Allow(authz.Projects, authz.Read) {
		return nil, apperr.NotFound()
	}
	if !p.Allow(area, need) {
		return nil, apperr.Forbidden(string(area) + ":" + need.String())
	}
	return m, nil
}

// Current is the organization the person works in now, nil if there is none.
func (i *Identity) Current() *Membership {
	var first *Membership
	for n := range i.Orgs {
		m := &i.Orgs[n]
		if m.Closed() != nil {
			continue
		}
		if i.User.CurrentOrgID != nil && m.Org.ID == *i.User.CurrentOrgID {
			return m
		}
		if first == nil {
			first = m
		}
	}
	return first
}

// ErrIP means the allowlist of the organization does not contain the caller.
func ErrIP() error { return apperr.New(403, "ip_not_allowed", "err.ip") }

// MailServer reads and decrypts the SMTP settings. ok is false when mail is off.
func (c *Core) MailServer(ctx context.Context, orgID string) (s mail.Server, ok bool, err error) {
	var row db.MailSetting
	if orgID == "" {
		row, err = c.Store.Read().GetInstanceMailSettings(ctx)
	} else {
		row, err = c.Store.Read().GetMailSettings(ctx, orgID)
	}
	if meta.NotFound(err) || err == nil && !row.Enabled {
		return mail.Server{}, false, nil
	}
	if err != nil {
		return mail.Server{}, false, err
	}
	s = mail.Server{Host: row.Host, Port: int(row.Port), Security: row.Security, User: row.Username, From: row.FromAddress}
	if !row.Password.IsZero() {
		if s.Password, err = c.Keys.Open(crypto.AAD("mail_settings", "password", row.OrgID), row.Password); err != nil {
			return mail.Server{}, false, err
		}
	}
	return s, true, nil
}

// SecretSet tells about a stored secret without showing it.
type SecretSet struct {
	Last4 string     `json:"last4"`
	SetAt *time.Time `json:"setAt" description:"Null when there is no secret"`
}

// HubOwner returns the organization whose owners take care of the hub itself, which is the first
// one, or nil if the caller is not one of them.
func (c *Core) HubOwner(ctx context.Context, who *Identity) (*Membership, error) {
	if who.Token != nil {
		return nil, nil
	}
	first, err := c.Store.Read().FirstOrg(ctx)
	if meta.NotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for n := range who.Orgs {
		if m := &who.Orgs[n]; m.Org.ID == first && m.IsOwner() && m.Closed() == nil {
			return m, nil
		}
	}
	return nil, nil
}

// Audit records an action in every given organization.
func (c *Core) Audit(ctx context.Context, q *db.Queries, orgs []Membership, e audit.Entry) error {
	for _, m := range orgs {
		e.OrgID = m.Org.ID
		if err := audit.Record(ctx, q, c.Now(), e); err != nil {
			return err
		}
	}
	return nil
}

// Millis converts database time to API time.
func Millis(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

// MillisPtr does the same for optional time.
func MillisPtr(ms *int64) *time.Time {
	if ms == nil {
		return nil
	}
	t := Millis(*ms)
	return &t
}

// Ptr returns a pointer to a copy of v.
func Ptr[T any](v T) *T { return &v }
