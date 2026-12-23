package telemetry

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	maxPatterns       = 500 // of an organization
	maxSourcePatterns = 5
	maxSourceName     = 255
)

// LogPattern says how to read fields from the lines of a container or a service.
type LogPattern struct {
	ID        string    `json:"id"`
	Project   *string   `json:"project" description:"null for data without a project"`
	Type      string    `json:"type" enum:"container,system,service"`
	Name      string    `json:"name" description:"Of the container or the service, on any host"`
	Pattern   string    `json:"pattern"`
	Fields    []string  `json:"fields" description:"Names of the parts"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	CanEdit   bool      `json:"canEdit"`
}

// PatternInput is a new pattern.
type PatternInput struct {
	Project *string `json:"project" description:"null for data without a project"`
	Type    string  `json:"type" enum:"container,system,service"`
	Name    string  `json:"name" maxLength:"255"`
	Pattern string  `json:"pattern" maxLength:"1000" description:"Text of a line with named parts: <ip> - \"<method> <path>\" <status>. <_> is a part without a name"`
}

func mayPattern(m *core.Membership, project *string, need authz.Level) bool {
	if project == nil {
		return m.Perms.Allow(authz.Telemetry, need)
	}
	return m.InProject(*project).Allow(authz.Telemetry, need)
}

func patternOf(r db.LogPattern) logs.Pattern {
	return logs.Pattern{Type: r.Type, Name: r.Name, Text: r.Pattern}
}

func logPatternOf(m *core.Membership, r db.LogPattern) LogPattern {
	return LogPattern{
		ID: r.ID, Project: r.ProjectID, Type: r.Type, Name: r.Name, Pattern: r.Pattern, Fields: patternOf(r).Fields(),
		CreatedBy: r.CreatedBy, CreatedAt: core.Millis(r.CreatedAt), CanEdit: mayPattern(m, r.ProjectID, authz.Write),
	}
}

func checkPattern(f apperr.Fields, p logs.Pattern) {
	switch err := p.Check(); {
	case err == nil:
	case errors.Is(err, logs.ErrPatternFields):
		f.Add("pattern", "err.patternFields")
	case errors.Is(err, logs.ErrPatternNear):
		f.Add("pattern", "err.patternNear")
	case errors.Is(err, logs.ErrPatternName):
		f.Add("pattern", "err.patternName")
	default:
		f.Add("pattern", "err.value")
	}
}

// addPatterns gives the stores of a query their patterns.
func (s *Service) addPatterns(ctx context.Context, m *core.Membership, q *logSearch) error {
	rows, err := s.Store.Read().ListLogPatterns(ctx, m.Org.ID)
	if err != nil {
		return err
	}
	fits := func(list []string, v string) bool { return len(list) == 0 || slices.Contains(list, v) }
	for _, r := range rows {
		if !fits(q.filter.Types, r.Type) || !fits(q.filter.Names, r.Name) {
			continue
		}
		for i := range q.stores {
			if q.stores[i].project == deref(r.ProjectID) {
				q.stores[i].patterns = append(q.stores[i].patterns, patternOf(r))
			}
		}
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// LogPatterns lists the patterns of the data that the caller may read.
func (s *Service) LogPatterns(ctx context.Context, m *core.Membership) ([]LogPattern, error) {
	if _, err := s.places(ctx, m); err != nil {
		return nil, err
	}
	rows, err := s.Store.Read().ListLogPatterns(ctx, m.Org.ID)
	out := []LogPattern{}
	for _, r := range rows {
		if mayPattern(m, r.ProjectID, authz.Read) {
			out = append(out, logPatternOf(m, r))
		}
	}
	return out, err
}

func (s *Service) recordPattern(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action string, r db.LogPattern, diff map[string]audit.Change) error {
	params := map[string]any{}
	if r.ProjectID != nil {
		params["project"] = *r.ProjectID
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: "logPattern", TargetID: r.ID, TargetName: r.Name, Params: params, Diff: diff,
	})
}

func patternRight(m *core.Membership, project *string) error {
	if !mayPattern(m, project, authz.Write) {
		return apperr.Forbidden(string(authz.Telemetry) + ":" + authz.Write.String())
	}
	return nil
}

// CreateLogPattern saves a pattern.
func (s *Service) CreateLogPattern(ctx context.Context, who *core.Identity, m *core.Membership, in PatternInput) (LogPattern, error) {
	if err := patternRight(m, in.Project); err != nil {
		return LogPattern{}, err
	}
	f := apperr.Fields{}
	in.Pattern = strings.TrimSpace(in.Pattern)
	checkPattern(f, logs.Pattern{Type: in.Type, Name: in.Name, Text: in.Pattern})
	if !valid.Text(in.Name, 1, maxSourceName) {
		f.Add("name", "err.value")
	}
	if !slices.Contains([]string{logs.Container, logs.System, logs.Program}, in.Type) {
		f.Add("type", "err.value")
	}
	if err := f.Err(); err != nil {
		return LogPattern{}, err
	}
	row := db.LogPattern{
		OrgID: m.Org.ID, ID: id.New(), ProjectID: in.Project, Type: in.Type, Name: in.Name, Pattern: in.Pattern, CreatedBy: who.Actor().Name, CreatedAt: s.Now().UnixMilli(),
	}
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if in.Project != nil {
			if _, err := q.GetProject(ctx, db.GetProjectParams{OrgID: m.Org.ID, ID: *in.Project}); meta.NotFound(err) {
				return apperr.Field("project", "err.value")
			} else if err != nil {
				return err
			}
		}
		rows, err := q.ListLogPatterns(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		own := 0
		for _, r := range rows {
			if r.Type == in.Type && r.Name == in.Name && deref(r.ProjectID) == deref(in.Project) {
				own++
			}
		}
		if own >= maxSourcePatterns || len(rows) >= maxPatterns {
			return apperr.Field("pattern", "err.tooMany", "n", maxSourcePatterns)
		}
		return errors.Join(q.CreateLogPattern(ctx, db.CreateLogPatternParams(row)), s.recordPattern(ctx, q, who, m, audit.CreatePattern, row, nil))
	})
	return logPatternOf(m, row), err
}

// findPattern reads a pattern that the caller may change.
func findPattern(ctx context.Context, q *db.Queries, m *core.Membership, patternID string) (db.LogPattern, error) {
	r, err := q.GetLogPattern(ctx, db.GetLogPatternParams{OrgID: m.Org.ID, ID: patternID})
	if meta.NotFound(err) || err == nil && !mayPattern(m, r.ProjectID, authz.Read) {
		return r, apperr.NotFound()
	}
	if err == nil {
		err = patternRight(m, r.ProjectID)
	}
	return r, err
}

// UpdateLogPattern changes the text of a pattern.
func (s *Service) UpdateLogPattern(ctx context.Context, who *core.Identity, m *core.Membership, patternID, text string) (LogPattern, error) {
	text = strings.TrimSpace(text)
	var row db.LogPattern
	err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		if row, err = findPattern(ctx, q, m, patternID); err != nil {
			return err
		}
		f := apperr.Fields{}
		checkPattern(f, logs.Pattern{Type: row.Type, Name: row.Name, Text: text})
		if err := f.Err(); err != nil || text == row.Pattern {
			return err
		}
		diff := map[string]audit.Change{"pattern": {From: row.Pattern, To: text}}
		row.Pattern = text
		return errors.Join(q.UpdateLogPattern(ctx, db.UpdateLogPatternParams{OrgID: m.Org.ID, ID: patternID, Pattern: text}), s.recordPattern(ctx, q, who, m, audit.UpdatePattern, row, diff))
	})
	return logPatternOf(m, row), err
}

// DeleteLogPattern deletes a pattern.
func (s *Service) DeleteLogPattern(ctx context.Context, who *core.Identity, m *core.Membership, patternID string) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := findPattern(ctx, q, m, patternID)
		if err != nil {
			return err
		}
		return errors.Join(q.DeleteLogPattern(ctx, db.DeleteLogPatternParams{OrgID: m.Org.ID, ID: patternID}), s.recordPattern(ctx, q, who, m, audit.RemovePattern, row, nil))
	})
}
