package account

import (
	"context"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// SessionInfo is one signed-in device.
type SessionInfo struct {
	ID         string    `json:"id"`
	Device     string    `json:"device" description:"Browser and system, empty if unknown"`
	IP         string    `json:"ip"`
	Method     string    `json:"method" enum:"password,sso"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Current    bool      `json:"current"`
}

func sessionInfo(s db.Session, current string) SessionInfo {
	return SessionInfo{
		ID: s.ID, Device: s.Device, IP: s.Ip, Method: s.Method, CreatedAt: core.Millis(s.CreatedAt),
		LastSeenAt: core.Millis(s.LastSeenAt), ExpiresAt: core.Millis(s.ExpiresAt), Current: s.ID == current,
	}
}

// Sessions lists the devices of the person.
func (s *Service) Sessions(ctx context.Context, who *core.Identity) ([]SessionInfo, error) {
	rows, err := s.Store.Read().ListSessions(ctx, db.ListSessionsParams{UserID: who.User.ID, Now: s.Now().UnixMilli()})
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, sessionInfo(r, who.Session.ID))
	}
	return out, nil
}

// EndSession signs out one device.
func (s *Service) EndSession(ctx context.Context, who *core.Identity, id string) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		n, err := q.DeleteSession(ctx, db.DeleteSessionParams{ID: id, UserID: who.User.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.NotFound()
		}
		if err := q.DeletePushOfSession(ctx, db.DeletePushOfSessionParams{SessionID: id, UserID: who.User.ID}); err != nil {
			return err
		}
		return s.Audit(ctx, q, who.Orgs, audit.Entry{Actor: who.Actor(), Action: audit.SessionRevoked})
	})
}

// EndOtherSessions signs out every device except this one.
func (s *Service) EndOtherSessions(ctx context.Context, who *core.Identity) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		n, err := q.DeleteOtherSessions(ctx, db.DeleteOtherSessionsParams{UserID: who.User.ID, KeepID: who.Session.ID})
		if err != nil {
			return err
		}
		if err := q.DeletePushOfOtherSessions(ctx, db.DeletePushOfOtherSessionsParams{UserID: who.User.ID, KeepID: who.Session.ID}); err != nil || n == 0 {
			return err
		}
		return s.Audit(ctx, q, who.Orgs, audit.Entry{Actor: who.Actor(), Action: audit.SessionRevoked, Params: map[string]any{"count": n}})
	})
}
