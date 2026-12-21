package org

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const maxTokens = 100

// Token is an API token without its value.
type Token struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Scope      string     `json:"scope" enum:"read,write,admin"`
	Prefix     string     `json:"prefix"`
	CreatedBy  string     `json:"createdBy" description:"Name of the person whose rights the token has"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  *time.Time `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	LastUsedIP string     `json:"lastUsedIp"`
}

func tokenOf(r db.ApiToken, creator string) Token {
	return Token{
		ID: r.ID, Name: r.Name, Scope: r.Scope, Prefix: r.Prefix, CreatedBy: creator, CreatedAt: core.Millis(r.CreatedAt),
		ExpiresAt: core.MillisPtr(r.ExpiresAt), LastUsedAt: core.MillisPtr(r.LastUsedAt), LastUsedIP: r.LastUsedIp,
	}
}

// Tokens lists the tokens of an organization, including expired ones.
func (s *Service) Tokens(ctx context.Context, m *core.Membership) ([]Token, error) {
	rows, err := s.Store.Read().ListAPITokens(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Token, 0, len(rows))
	for _, r := range rows {
		out = append(out, tokenOf(r.ApiToken, r.CreatorName))
	}
	return out, nil
}

// TokenInput is the form of a new token.
type TokenInput struct {
	Name  string `json:"name" maxLength:"60"`
	Scope string `json:"scope" enum:"read,write,admin"`
	Days  int    `json:"days" enum:"0,30,90,365" description:"Lifetime, 0 means no limit"`
}

// NewToken is a token with its value, which is shown only once.
type NewToken struct {
	Token
	Value string `json:"token"`
}

// CreateToken issues a token with the rights of the caller, narrowed by the scope.
func (s *Service) CreateToken(ctx context.Context, who *core.Identity, m *core.Membership, in TokenInput) (NewToken, error) {
	in.Name = strings.TrimSpace(in.Name)
	f := apperr.Fields{}
	if !valid.Text(in.Name, 1, 60) {
		f.Add("name", "err.name", "n", 60)
	}
	if !slices.Contains([]string{authz.ScopeRead, authz.ScopeWrite, authz.ScopeAdmin}, in.Scope) {
		f.Add("scope", "err.value")
	}
	if !slices.Contains([]int{0, 30, 90, 365}, in.Days) {
		f.Add("days", "err.value")
	}
	if err := f.Err(); err != nil {
		return NewToken{}, err
	}
	now := s.Now()
	value := crypto.NewToken(crypto.TokenAPI)
	row := db.ApiToken{
		ID: id.New(), OrgID: m.Org.ID, Name: in.Name, Scope: in.Scope, Prefix: crypto.TokenPrefix(value),
		TokenHash: s.Keys.HashToken(value), KeyID: s.Keys.ID(), CreatedBy: who.User.ID, CreatedAt: now.UnixMilli(),
	}
	if in.Days > 0 {
		row.ExpiresAt = core.Ptr(now.AddDate(0, 0, in.Days).UnixMilli())
	}
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		n, err := q.CountAPITokens(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if n >= maxTokens {
			return apperr.Field("name", "err.tooMany", "n", maxTokens)
		}
		if err := q.CreateAPIToken(ctx, db.CreateAPITokenParams{
			ID: row.ID, OrgID: row.OrgID, Name: row.Name, Scope: row.Scope, Prefix: row.Prefix, TokenHash: row.TokenHash,
			KeyID: row.KeyID, CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt,
		}); err != nil {
			return err
		}
		return audit.Record(ctx, q, now, audit.Entry{
			OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.CreateToken, TargetKind: "apiToken", TargetID: row.ID, TargetName: row.Name,
			Params: map[string]any{"scope": in.Scope, "days": in.Days},
		})
	})
	if err != nil {
		return NewToken{}, err
	}
	return NewToken{Token: tokenOf(row, who.User.Name), Value: value}, nil
}

// RevokeToken makes a token useless at once.
func (s *Service) RevokeToken(ctx context.Context, who *core.Identity, m *core.Membership, tokenID string) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetAPIToken(ctx, db.GetAPITokenParams{OrgID: m.Org.ID, ID: tokenID})
		if meta.NotFound(err) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		now := s.Now().UnixMilli()
		if _, err := q.RevokeAPIToken(ctx, db.RevokeAPITokenParams{RevokedAt: &now, OrgID: m.Org.ID, ID: tokenID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{
			OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.RevokeToken, TargetKind: "apiToken", TargetID: row.ID, TargetName: row.Name,
		})
	})
}
