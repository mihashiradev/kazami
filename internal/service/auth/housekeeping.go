package auth

import (
	"context"
	"errors"
	"time"

	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

const (
	cleanEvery = time.Hour
	// chatDays is how long a chat with Kazami AI lives after its last question.
	chatDays = 90
)

// Housekeeping deletes expired sessions, one-time tokens and old audit records and chats.
func (s *Service) Housekeeping(ctx context.Context) error {
	tick := time.NewTicker(cleanEvery)
	defer tick.Stop()
	for {
		if err := s.Clean(ctx); err != nil && ctx.Err() == nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// Clean does one round of Housekeeping.
func (s *Service) Clean(ctx context.Context) error {
	now := s.Now().UnixMilli()
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		_, err := q.DeleteOldAudit(ctx, now)
		return errors.Join(err,
			q.DeleteExpiredSessions(ctx, now),
			q.DeleteExpiredMFAChallenges(ctx, now),
			q.DeleteExpiredPasswordResets(ctx, now),
			q.DeleteExpiredSetupTokens(ctx, now),
			q.DeleteExpiredUsed(ctx, now),
			q.DeleteOldAIChats(ctx, now-chatDays*24*time.Hour.Milliseconds()),
		)
	})
}
