package ai

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/llm"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// zone is the time zone of an organization.
func zone(m *core.Membership) *time.Location {
	loc, err := time.LoadLocation(m.Org.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

func (s *Service) today(m *core.Membership) string { return s.Now().In(zone(m)).Format(time.DateOnly) }

func monthStart(day string) string { return day[:len("2006-01-")] + "01" }

func errLimit(key string, kv ...any) error {
	return apperr.New(http.StatusTooManyRequests, "ai_limit", key, kv...)
}

// take counts a question. The budget of the month does not stop owners and administrators; the
// number of questions a day is the same for everybody.
func (s *Service) take(ctx context.Context, who *core.Identity, m *core.Membership, row db.AiSetting) error {
	day := s.today(m)
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		if !authz.IsAdmin(m.Role.ID) {
			month, err := q.GetAIMonth(ctx, db.GetAIMonthParams{OrgID: m.Org.ID, FromDay: monthStart(day)})
			if err != nil {
				return err
			}
			// A model of one's own costs nothing.
			if row.ModelProvider != llm.Local && month.Usd >= float64(row.MonthlyUsd) {
				return errLimit("ai.budget", "usd", row.MonthlyUsd)
			}
		}
		used, err := q.GetAIDay(ctx, db.GetAIDayParams{OrgID: m.Org.ID, UserID: who.User.ID, Day: day})
		if err != nil && !meta.NotFound(err) {
			return err
		}
		if used >= row.PerUserDaily {
			return errLimit("ai.daily", "n", row.PerUserDaily)
		}
		return q.AddAIRequest(ctx, db.AddAIRequestParams{OrgID: m.Org.ID, UserID: who.User.ID, Day: day})
	})
}

// spend adds the price of a request to a model.
func (s *Service) spend(ctx context.Context, r *run, usd float64) error {
	if usd <= 0 || math.IsNaN(usd) {
		return nil
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.AddAISpending(ctx, db.AddAISpendingParams{OrgID: r.m.Org.ID, UserID: r.who.User.ID, Day: s.today(r.m), Usd: usd})
	})
}

// Status is what the page of the chat has to know.
type Status struct {
	Enabled bool       `json:"enabled"`
	Model   *llm.Model `json:"model" description:"null if no model is connected"`
	Left    int64      `json:"left" description:"How many questions the caller may ask today"`
	Budget  bool       `json:"budget" description:"false if the money of the month is spent and the caller may not ask"`
}

// Status describes Kazami AI to a person who may not read the settings.
func (s *Service) Status(ctx context.Context, who *core.Identity, m *core.Membership) (out Status, err error) {
	q := s.Store.Read()
	row, err := q.GetAISettings(ctx, m.Org.ID)
	if err != nil {
		return out, err
	}
	out = Status{Enabled: row.Enabled, Left: row.PerUserDaily, Budget: true}
	if row.ModelID != "" {
		if known, ok := llm.Known(row.ModelProvider, row.ModelID); ok {
			out.Model = &known
		} else {
			out.Model = core.Ptr(llm.LocalModel(row.ModelID))
		}
	}
	day := s.today(m)
	used, err := q.GetAIDay(ctx, db.GetAIDayParams{OrgID: m.Org.ID, UserID: who.User.ID, Day: day})
	if err != nil && !meta.NotFound(err) {
		return out, err
	}
	out.Left = max(0, out.Left-used)
	if !authz.IsAdmin(m.Role.ID) && row.ModelProvider != llm.Local {
		month, err := q.GetAIMonth(ctx, db.GetAIMonthParams{OrgID: m.Org.ID, FromDay: monthStart(day)})
		if err != nil {
			return out, err
		}
		out.Budget = month.Usd < float64(row.MonthlyUsd)
	}
	return out, nil
}
