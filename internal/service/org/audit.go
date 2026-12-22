package org

import (
	"context"
	"encoding/json"
	"math"
	"time"

	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// AuditRecord is one entry of the change log.
type AuditRecord struct {
	ID         string                  `json:"id"`
	At         time.Time               `json:"at"`
	ActorKind  string                  `json:"actorKind" enum:"user,token,system"`
	ActorID    *string                 `json:"actorId"`
	ActorName  string                  `json:"actorName"`
	IP         string                  `json:"ip"`
	Action     string                  `json:"action"`
	TargetKind string                  `json:"targetKind"`
	TargetID   string                  `json:"targetId"`
	TargetName string                  `json:"targetName"`
	Params     json.RawMessage         `json:"params"`
	Diff       map[string]audit.Change `json:"diff,omitempty"`
}

const exportPage = 500

// AuditFilter selects records. Zero values do not limit anything.
type AuditFilter struct {
	Actor    string // id of a person or a token, or "system"
	Actions  string // separated by commas
	From, To int64  // unix milliseconds, To is exclusive
	Cursor   string
	Limit    int64
}

// AuditPage is a part of the log, the newest records first.
type AuditPage struct {
	Items      []AuditRecord `json:"items"`
	NextCursor string        `json:"nextCursor" description:"Empty on the last page"`
}

// ListAudit reads the change log.
func (s *Service) ListAudit(ctx context.Context, m *core.Membership, in AuditFilter) (AuditPage, error) {
	if in.Cursor == "" {
		in.Cursor = id.Max
	}
	if in.To == 0 {
		in.To = math.MaxInt64
	}
	rows, err := s.Store.Read().ListAudit(ctx, db.ListAuditParams{
		OrgID: m.Org.ID, BeforeID: in.Cursor, Actor: in.Actor, Actions: in.Actions, FromMs: in.From, ToMs: in.To, MaxRows: in.Limit + 1,
	})
	if err != nil {
		return AuditPage{}, err
	}
	page := AuditPage{Items: []AuditRecord{}}
	if int64(len(rows)) > in.Limit {
		rows = rows[:in.Limit]
		page.NextCursor = rows[len(rows)-1].ID
	}
	for _, r := range rows {
		rec := AuditRecord{
			ID: r.ID, At: core.Millis(r.At), ActorKind: r.ActorKind, ActorID: r.ActorID, ActorName: r.ActorName, IP: r.Ip,
			Action: r.Action, TargetKind: r.TargetKind, TargetID: r.TargetID, TargetName: r.TargetName, Params: json.RawMessage(r.Params),
		}
		if r.Diff != nil {
			if err := json.Unmarshal([]byte(*r.Diff), &rec.Diff); err != nil {
				return AuditPage{}, err
			}
		}
		page.Items = append(page.Items, rec)
	}
	return page, nil
}

// ExportAudit calls fn for every record of the filter, the newest first.
func (s *Service) ExportAudit(ctx context.Context, m *core.Membership, in AuditFilter, fn func(AuditRecord) error) error {
	in.Limit = exportPage
	for {
		page, err := s.ListAudit(ctx, m, in)
		if err != nil {
			return err
		}
		for _, r := range page.Items {
			if err := fn(r); err != nil {
				return err
			}
		}
		if in.Cursor = page.NextCursor; in.Cursor == "" {
			return nil
		}
	}
}
