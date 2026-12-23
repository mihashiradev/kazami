package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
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
	maxSaved     = 200 // queries of a person, and shared ones of an organization
	maxSavedName = 120
)

// SavedInput is a query to save.
type SavedInput struct {
	Name     string    `json:"name" maxLength:"120"`
	Personal bool      `json:"personal" description:"Only its author sees it"`
	Project  *string   `json:"project" description:"Who may read the logs of this project sees it; null means the whole organization. Not used for a personal one"`
	Choice   LogChoice `json:"choice"`
	View     string    `json:"view" maxLength:"20" description:"How the page shows it, a word that the UI knows"`
}

// SavedQuery is a query that somebody has saved.
type SavedQuery struct {
	SavedInput
	ID        string    `json:"id"`
	CreatedBy string    `json:"createdBy"`
	UpdatedAt time.Time `json:"updatedAt"`
	CanEdit   bool      `json:"canEdit"`
}

var reView = regexp.MustCompile(`^[a-z]{0,20}$`)

// choiceText writes a choice as it is stored.
func choiceText(c LogChoice) string {
	raw, _ := json.Marshal(c) // texts always encode
	return string(raw)
}

// owns reports whether a query is a personal one of the caller. A token acts for nobody.
func owns(who *core.Identity, r db.LogQuery) bool {
	return r.UserID != nil && who.Token == nil && *r.UserID == who.User.ID
}

func maySaved(who *core.Identity, m *core.Membership, r db.LogQuery, need authz.Level) bool {
	if r.UserID != nil {
		return owns(who, r)
	}
	return mayPattern(m, r.ProjectID, need)
}

func savedOf(who *core.Identity, m *core.Membership, r db.LogQuery) (SavedQuery, error) {
	out := SavedQuery{
		SavedInput: SavedInput{Name: r.Name, Personal: r.UserID != nil, Project: r.ProjectID, View: r.View},
		ID:         r.ID, CreatedBy: r.CreatedBy, UpdatedAt: core.Millis(r.UpdatedAt), CanEdit: maySaved(who, m, r, authz.Write),
	}
	return out, json.Unmarshal([]byte(r.Choice), &out.Choice)
}

// SavedQueries lists the queries that the caller may see.
func (s *Service) SavedQueries(ctx context.Context, who *core.Identity, m *core.Membership) ([]SavedQuery, error) {
	if _, err := s.places(ctx, m); err != nil {
		return nil, err
	}
	rows, err := s.Store.Read().ListLogQueries(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := []SavedQuery{}
	for _, r := range rows {
		if !maySaved(who, m, r, authz.Read) {
			continue
		}
		one, err := savedOf(who, m, r)
		if err != nil {
			return nil, err
		}
		out = append(out, one)
	}
	return out, nil
}

// checkSaved puts the form in order.
func (s *Service) checkSaved(ctx context.Context, who *core.Identity, m *core.Membership, in *SavedInput) (owner *string, err error) {
	if _, err := s.places(ctx, m); err != nil {
		return nil, err
	}
	f := apperr.Fields{}
	if in.Personal {
		in.Project = nil
		if who.Token != nil {
			f.Add("personal", "err.value")
		}
		owner = &who.User.ID
	} else if err := patternRight(m, in.Project); err != nil {
		return nil, err
	}
	if in.Name = strings.Join(strings.Fields(in.Name), " "); !valid.Text(in.Name, 1, maxSavedName) {
		f.Add("name", "err.name", "n", maxSavedName)
	}
	if !reView.MatchString(in.View) {
		f.Add("view", "err.value")
	}
	checkChoice(f, in.Choice)
	if err := f.Err(); err != nil {
		return nil, err
	}
	_, err = logs.Parse(in.Choice.Query)
	return owner, logError(err)
}

func (s *Service) knownProject(ctx context.Context, q *db.Queries, org string, project *string) error {
	if project == nil {
		return nil
	}
	_, err := q.GetProject(ctx, db.GetProjectParams{OrgID: org, ID: *project})
	if meta.NotFound(err) {
		return apperr.Field("project", "err.value")
	}
	return err
}

// record writes to the audit log about a thing that belongs to logs.
func (s *Service) record(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action, kind, targetID, name string, project *string, diff map[string]audit.Change) error {
	params := map[string]any{}
	if project != nil {
		params["project"] = *project
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: kind, TargetID: targetID, TargetName: name, Params: params, Diff: diff,
	})
}

// recordSaved leaves personal queries out: they change nothing for others.
func (s *Service) recordSaved(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action string, r db.LogQuery) error {
	if r.UserID != nil {
		return nil
	}
	return s.record(ctx, q, who, m, action, "logQuery", r.ID, r.Name, r.ProjectID, nil)
}

// SaveQuery saves a new query.
func (s *Service) SaveQuery(ctx context.Context, who *core.Identity, m *core.Membership, in SavedInput) (SavedQuery, error) {
	owner, err := s.checkSaved(ctx, who, m, &in)
	if err != nil {
		return SavedQuery{}, err
	}
	now := s.Now().UnixMilli()
	row := db.LogQuery{
		OrgID: m.Org.ID, ID: id.New(), UserID: owner, ProjectID: in.Project, Name: in.Name, Choice: choiceText(in.Choice), View: in.View,
		CreatedBy: who.Actor().Name, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := s.knownProject(ctx, q, m.Org.ID, in.Project); err != nil {
			return err
		}
		if err := roomForSaved(ctx, q, row); err != nil {
			return err
		}
		return errors.Join(q.CreateLogQuery(ctx, db.CreateLogQueryParams(row)), s.recordSaved(ctx, q, who, m, audit.CreateLogQuery, row))
	}); err != nil {
		return SavedQuery{}, err
	}
	return savedOf(who, m, row)
}

// roomForSaved keeps a person, or all of them together, from saving without an end.
func roomForSaved(ctx context.Context, q *db.Queries, row db.LogQuery) error {
	rows, err := q.ListLogQueries(ctx, row.OrgID)
	if err != nil {
		return err
	}
	same := slices.DeleteFunc(rows, func(r db.LogQuery) bool { return r.ID == row.ID || deref(r.UserID) != deref(row.UserID) })
	if len(same) >= maxSaved {
		return apperr.Field("name", "err.tooMany", "n", maxSaved)
	}
	return nil
}

func findSaved(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, queryID string) (db.LogQuery, error) {
	r, err := q.GetLogQuery(ctx, db.GetLogQueryParams{OrgID: m.Org.ID, ID: queryID})
	if meta.NotFound(err) || err == nil && !maySaved(who, m, r, authz.Read) {
		return r, apperr.NotFound()
	}
	if err == nil && r.UserID == nil {
		err = patternRight(m, r.ProjectID)
	}
	return r, err
}

// UpdateQuery changes a saved query.
func (s *Service) UpdateQuery(ctx context.Context, who *core.Identity, m *core.Membership, queryID string, in SavedInput) (SavedQuery, error) {
	owner, err := s.checkSaved(ctx, who, m, &in)
	if err != nil {
		return SavedQuery{}, err
	}
	var row db.LogQuery
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if row, err = findSaved(ctx, q, who, m, queryID); err != nil {
			return err
		}
		was := row
		row.UserID, row.ProjectID, row.Name, row.Choice, row.View, row.UpdatedAt = owner, in.Project, in.Name, choiceText(in.Choice), in.View, s.Now().UnixMilli()
		if row.UserID == nil {
			was.UserID = nil // it has become a common one, everybody may know
		}
		return errors.Join(
			s.knownProject(ctx, q, m.Org.ID, in.Project), roomForSaved(ctx, q, row),
			q.UpdateLogQuery(ctx, db.UpdateLogQueryParams{
				UserID: row.UserID, ProjectID: row.ProjectID, Name: row.Name, Choice: row.Choice, View: row.View, UpdatedAt: row.UpdatedAt, OrgID: row.OrgID, ID: row.ID,
			}),
			s.recordSaved(ctx, q, who, m, audit.UpdateLogQuery, was),
		)
	}); err != nil {
		return SavedQuery{}, err
	}
	return savedOf(who, m, row)
}

// DeleteQuery deletes a saved query.
func (s *Service) DeleteQuery(ctx context.Context, who *core.Identity, m *core.Membership, queryID string) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := findSaved(ctx, q, who, m, queryID)
		if err != nil {
			return err
		}
		return errors.Join(q.DeleteLogQuery(ctx, db.DeleteLogQueryParams{OrgID: m.Org.ID, ID: queryID}), s.recordSaved(ctx, q, who, m, audit.RemoveLogQuery, row))
	})
}
