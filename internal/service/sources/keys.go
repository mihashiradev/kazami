// Package sources manages programs that send data to the hub, targets that the hub reads, and
// ingest keys.
package sources

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/ingest"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/platform/limiter"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	maxKeys = 500
	nameMax = 60
)

// Kinds of keys.
const (
	kindSource = "source"
	kindAgent  = "agent"
)

// Gate is the part of the hub that accepts data.
type Gate interface {
	// Forget makes it read the keys of an organization again.
	Forget(org string)
	// LastRejection tells what was refused from a key, points is 0 if nothing was.
	LastRejection(keyID string) (at time.Time, points int, reason string)
	// ForgetSources makes it read the sources of an organization again.
	ForgetSources(org string)
	// ForgetSenders makes it read the networks of syslog sources again.
	ForgetSenders()
	// WakeScrapes makes it read the list of targets again.
	WakeScrapes()
	// CheckTarget reads a target without writing anything.
	CheckTarget(ctx context.Context, t ingest.Target, lang i18n.Lang) ingest.ScrapeResult
	// ScrapeNow reads a target of a source and writes the result.
	ScrapeNow(ctx context.Context, t ingest.Target, lang i18n.Lang) (ingest.ScrapeResult, error)
}

// Service manages ingest keys.
type Service struct {
	*core.Core
	gate  Gate
	bus   *live.Bus
	tests *limiter.Limiter
}

const checksPerMinute = 20

// New makes the service.
func New(c *core.Core, gate Gate, bus *live.Bus) *Service {
	return &Service{Core: c, gate: gate, bus: bus, tests: limiter.New(checksPerMinute, time.Minute, c.Now)}
}

func (s *Service) publish(org string) {
	if s.bus != nil {
		s.bus.Publish(org, live.Event{Topic: live.Sources})
	}
}

// Key is an ingest key without its value.
type Key struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind" enum:"source,agent"`
	Name       string     `json:"name"`
	Project    *string    `json:"project" description:"null means that the data belongs to no project"`
	Prefix     string     `json:"prefix"`
	CreatedBy  string     `json:"createdBy" description:"Name of the person, empty if the account is deleted"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	LastUsedIP string     `json:"lastUsedIp"`
	RevokedAt  *time.Time `json:"revokedAt"`
	Rejected   *Rejected  `json:"rejected" description:"The last refusal of data since the start of the hub"`
}

// Rejected tells about points that were not written.
type Rejected struct {
	At     time.Time `json:"at"`
	Points int       `json:"points"`
	Reason string    `json:"reason" enum:"too_old,too_new,series_limit,org_series_limit,labels,too_many_buckets,invalid,native_histogram,delta,no_source,too_many_sources"`
}

func (s *Service) keyOf(r db.IngestKey, creator string) Key {
	k := Key{
		ID: r.ID, Kind: r.Kind, Name: r.Name, Project: r.ProjectID, Prefix: r.Prefix, CreatedBy: creator, CreatedAt: core.Millis(r.CreatedAt),
		LastUsedAt: core.MillisPtr(r.LastUsedAt), LastUsedIP: r.LastUsedIp, RevokedAt: core.MillisPtr(r.RevokedAt),
	}
	if at, points, reason := s.gate.LastRejection(r.ID); points > 0 {
		k.Rejected = &Rejected{at, points, reason}
	}
	return k
}

// areaOf returns the area of rights: those who manage hosts issue keys for agents.
func areaOf(kind string) authz.Area {
	if kind == kindAgent {
		return authz.Hosts
	}
	return authz.Sources
}

// may reports whether the caller has a right on the keys of a project, or on those without one.
func may(m *core.Membership, kind string, project *string, need authz.Level) bool {
	if project == nil {
		return m.Perms.Allow(areaOf(kind), need)
	}
	return m.InProject(*project).Allow(areaOf(kind), need)
}

func forbidden(kind string, need authz.Level) error {
	return apperr.Forbidden(string(areaOf(kind)) + ":" + need.String())
}

// Keys lists the keys that the caller may see, including revoked ones.
func (s *Service) Keys(ctx context.Context, m *core.Membership) ([]Key, error) {
	rows, err := s.Store.Read().ListIngestKeys(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	allowed := false
	for _, kind := range []string{kindSource, kindAgent} {
		allowed = allowed || may(m, kind, nil, authz.Read)
		for project := range m.Projects {
			allowed = allowed || may(m, kind, &project, authz.Read)
		}
	}
	if !allowed {
		return nil, forbidden(kindSource, authz.Read)
	}
	out := []Key{}
	for _, r := range rows {
		if may(m, r.IngestKey.Kind, r.IngestKey.ProjectID, authz.Read) {
			out = append(out, s.keyOf(r.IngestKey, r.CreatorName))
		}
	}
	return out, nil
}

// Input is the form of a new key.
type Input struct {
	Kind    string  `json:"kind,omitempty" enum:"source,agent" default:"source" description:"Agents need a key of their own kind"`
	Name    string  `json:"name" maxLength:"60"`
	Project *string `json:"project,omitempty" description:"null or no value means that the data belongs to no project"`
}

// NewKey is a key with its value, which is shown only once.
type NewKey struct {
	Key
	Value string `json:"token"`
}

// Create issues a key.
func (s *Service) Create(ctx context.Context, who *core.Identity, m *core.Membership, in Input) (NewKey, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !valid.Text(in.Name, 1, nameMax) {
		return NewKey{}, apperr.Field("name", "err.name", "n", nameMax)
	}
	if in.Kind == "" {
		in.Kind = kindSource
	}
	if in.Kind != kindSource && in.Kind != kindAgent {
		return NewKey{}, apperr.Field("kind", "err.value")
	}
	if !may(m, in.Kind, in.Project, authz.Write) {
		return NewKey{}, forbidden(in.Kind, authz.Write)
	}
	now := s.Now()
	value := crypto.NewToken(crypto.TokenIngest)
	row := db.IngestKey{
		ID: id.New(), OrgID: m.Org.ID, ProjectID: in.Project, Kind: in.Kind, Name: in.Name, Prefix: crypto.TokenPrefix(value),
		CreatedBy: &who.User.ID, CreatedAt: now.UnixMilli(),
	}
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if in.Project != nil {
			_, err := q.GetProject(ctx, db.GetProjectParams{OrgID: m.Org.ID, ID: *in.Project})
			if meta.NotFound(err) {
				return apperr.Field("project", "err.value")
			}
			if err != nil {
				return err
			}
		}
		n, err := q.CountIngestKeys(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if n >= maxKeys {
			return apperr.Field("name", "err.tooMany", "n", maxKeys)
		}
		if err := q.CreateIngestKey(ctx, db.CreateIngestKeyParams{
			ID: row.ID, OrgID: row.OrgID, ProjectID: row.ProjectID, Kind: row.Kind, Name: row.Name, Prefix: row.Prefix,
			TokenHash: s.Core.Keys.HashToken(value), KeyID: s.Core.Keys.ID(), CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt,
		}); err != nil {
			return err
		}
		return s.record(ctx, q, who, row, audit.CreateIngestKey)
	})
	if err != nil {
		return NewKey{}, err
	}
	return NewKey{Key: s.keyOf(row, who.User.Name), Value: value}, nil
}

func (s *Service) record(ctx context.Context, q *db.Queries, who *core.Identity, k db.IngestKey, action string) error {
	params := map[string]any{}
	if k.ProjectID != nil {
		params["project"] = *k.ProjectID
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: k.OrgID, Actor: who.Actor(), Action: action, TargetKind: "ingestKey", TargetID: k.ID, TargetName: k.Name, Params: params,
	})
}

// see finds a key that the caller may look at.
func see(ctx context.Context, q *db.Queries, m *core.Membership, keyID string) (db.IngestKey, error) {
	k, err := q.GetIngestKey(ctx, db.GetIngestKeyParams{OrgID: m.Org.ID, ID: keyID})
	if meta.NotFound(err) || err == nil && !may(m, k.Kind, k.ProjectID, authz.Read) {
		return k, apperr.NotFound()
	}
	return k, err
}

func (s *Service) find(ctx context.Context, q *db.Queries, m *core.Membership, keyID string) (db.IngestKey, error) {
	k, err := see(ctx, q, m, keyID)
	switch {
	case err != nil:
		return k, err
	case !may(m, k.Kind, k.ProjectID, authz.Write):
		return k, forbidden(k.Kind, authz.Write)
	}
	return k, nil
}

// Revoke stops accepting data with a key.
func (s *Service) Revoke(ctx context.Context, who *core.Identity, m *core.Membership, keyID string) error {
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		k, err := s.find(ctx, q, m, keyID)
		if err != nil {
			return err
		}
		now := s.Now().UnixMilli()
		n, err := q.RevokeIngestKey(ctx, db.RevokeIngestKeyParams{RevokedAt: &now, OrgID: m.Org.ID, ID: keyID})
		if err != nil || n == 0 {
			return err // it is already revoked
		}
		return s.record(ctx, q, who, k, audit.RevokeIngestKey)
	})
	if err == nil {
		s.gate.Forget(m.Org.ID)
	}
	return err
}

// Delete takes a revoked key off the list.
func (s *Service) Delete(ctx context.Context, who *core.Identity, m *core.Membership, keyID string) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		k, err := s.find(ctx, q, m, keyID)
		if err != nil {
			return err
		}
		n, err := q.DeleteIngestKey(ctx, db.DeleteIngestKeyParams{OrgID: m.Org.ID, ID: keyID})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.New(http.StatusConflict, "key_active", "err.keyActive")
		}
		return s.record(ctx, q, who, k, audit.RemoveIngestKey)
	})
}

// FirstSeen tells whether data has come with a key. The page that shows how to connect a program
// asks for it.
type FirstSeen struct {
	UsedAt    *time.Time `json:"usedAt" description:"null until the first data"`
	Host      *string    `json:"host" description:"Name of the first host with this key, only for keys of agents"`
	MetricsAt *time.Time `json:"metricsAt" description:"When the last metrics of this host came"`
}

// FirstSeen looks for the first data of a key.
func (s *Service) FirstSeen(ctx context.Context, m *core.Membership, keyID string) (FirstSeen, error) {
	q := s.Store.Read()
	k, err := see(ctx, q, m, keyID)
	if err != nil {
		return FirstSeen{}, err
	}
	out := FirstSeen{UsedAt: core.MillisPtr(k.LastUsedAt)}
	h, err := q.FirstHostOfKey(ctx, db.FirstHostOfKeyParams{OrgID: m.Org.ID, IngestKeyID: &k.ID})
	if meta.NotFound(err) {
		return out, nil
	}
	out.Host, out.MetricsAt = &h.Name, core.MillisPtr(h.LastSampleAt)
	return out, err
}
