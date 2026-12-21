// Package core holds what all services share: dependencies, the request context
// and the identity of the caller.
package core

import (
	"context"
	"log/slog"
	"net/netip"
	"net/url"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// Core is the set of dependencies of every service.
type Core struct {
	Store     *meta.Store
	Keys      *crypto.Keys
	Log       *slog.Logger
	Net       safenet.Net
	PublicURL *url.URL
	Now       func() time.Time
	// Go runs a job in the background; the hub waits for it on shutdown.
	Go func(name string, job func(ctx context.Context) error)
}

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
	Role     string
	Security db.SecuritySetting
	Perms    authz.Perms
	// IPAllowed is false when the address of the caller is not in the allowlist.
	IPAllowed bool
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
		if !m.IPAllowed {
			return nil, ErrIP()
		}
		if !m.Perms.Allow(area, need) {
			return nil, apperr.Forbidden(string(area) + ":" + need.String())
		}
		return m, nil
	}
	return nil, apperr.NotFound()
}

// Current is the organization the person works in now, nil if there is none.
func (i *Identity) Current() *Membership {
	var first *Membership
	for n := range i.Orgs {
		m := &i.Orgs[n]
		if !m.IPAllowed {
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
