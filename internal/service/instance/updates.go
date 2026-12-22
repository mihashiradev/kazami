package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/version"
)

const (
	checkEvery    = 24 * time.Hour
	maxReleaseDoc = 1 << 20
)

// Release is a published version of the hub.
type Release struct {
	Version     string    `json:"version" description:"Without the leading v"`
	URL         string    `json:"url" description:"Page with the list of changes"`
	PublishedAt time.Time `json:"publishedAt"`
}

// Updates is what the hub knows about newer versions of itself.
type Updates struct {
	Enabled   bool       `json:"enabled" description:"False when the hub runs with --no-update-check"`
	CheckedAt *time.Time `json:"checkedAt" description:"Last attempt, null if there was none"`
	Latest    *Release   `json:"latest" description:"Null when it is not known or nothing is published yet"`
	Available bool       `json:"available" description:"The latest version is newer than this hub"`
	Failed    bool       `json:"failed" description:"The last attempt did not work"`
}

// Updates returns the result of the last check.
func (s *Service) Updates() Updates {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.updates
	out.Enabled = !s.o.NoUpdateCheck
	return out
}

// CheckUpdates asks GitHub for the latest release now. The request says nothing about this hub.
func (s *Service) CheckUpdates(ctx context.Context) (Updates, error) {
	if s.o.NoUpdateCheck {
		return Updates{}, apperr.New(http.StatusConflict, "update_check_off", "updates.off")
	}
	latest, err := s.latest(ctx)
	if ctx.Err() != nil {
		return Updates{}, ctx.Err()
	}
	now := s.Now().UTC()
	s.mu.Lock()
	s.updates.CheckedAt, s.updates.Failed = &now, err != nil
	if err == nil { // after a failure the previous answer is still true
		s.updates.Latest, s.updates.Available = latest, latest != nil && newer(latest.Version, s.o.Version)
	}
	s.mu.Unlock()
	if err != nil {
		s.Log.InfoContext(ctx, "the check for a new version failed", "error", err)
	}
	return s.Updates(), nil
}

// newer compares versions. A hub built from the sources has no number to compare.
func newer(latest, current string) bool {
	latest, current = "v"+strings.TrimPrefix(latest, "v"), "v"+strings.TrimPrefix(current, "v")
	return semver.IsValid(latest) && semver.IsValid(current) && semver.Compare(latest, current) > 0
}

// latest returns nil if nothing is published.
func (s *Service) latest(ctx context.Context) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.o.Releases, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "kazami-hub")
	resp, err := s.Net.Client().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil //nolint:nilnil // no releases is a normal answer
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var doc struct {
		Tag         string    `json:"tag_name"`
		URL         string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxReleaseDoc)).Decode(&doc); err != nil {
		return nil, err
	}
	// The address becomes a link on the page of the owner.
	if !semver.IsValid(doc.Tag) || !strings.HasPrefix(doc.URL, version.Repository+"/") {
		return nil, errors.New("unexpected answer")
	}
	return &Release{Version: strings.TrimPrefix(doc.Tag, "v"), URL: doc.URL, PublishedAt: doc.PublishedAt.UTC()}, nil
}

// RunUpdates checks for a new version once a day.
func (s *Service) RunUpdates(ctx context.Context) error {
	if s.o.NoUpdateCheck {
		return nil
	}
	// Hubs that start together, for example after a power cut, do not ask together.
	wait := time.Minute + rand.N(10*time.Minute) //nolint:gosec // not a secret
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		if _, err := s.CheckUpdates(ctx); err != nil && ctx.Err() == nil {
			return err
		}
		wait = checkEvery
	}
}

var levels = map[string]slog.Level{"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError}

// SetLogLevel changes how much the hub writes to its log until it is restarted.
func (s *Service) SetLogLevel(ctx context.Context, who *core.Identity, m *core.Membership, name string) error {
	level, ok := levels[name]
	if !ok {
		return apperr.BadRequest()
	}
	from := s.o.LogLevel.Level()
	if from == level {
		return nil
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return s.note(ctx, q, who, m, audit.Entry{Action: audit.LogLevelChanged, Diff: map[string]audit.Change{"level": {From: levelName(from), To: levelName(level)}}})
	}); err != nil {
		return err
	}
	s.o.LogLevel.Set(level)
	s.Log.WarnContext(ctx, "log level changed", "from", levelName(from), "to", levelName(level))
	return nil
}

func levelName(l slog.Level) string { return strings.ToLower(l.String()) }
