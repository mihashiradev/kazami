// Package meta is the metadata store of the hub: a SQLite database in WAL mode
// with one writing connection and a pool of readers.
package meta

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // database/sql driver
)

const (
	maxReaders    = 8
	optimizeEvery = 24 * time.Hour
)

//go:embed migrations/*.sql
var embedded embed.FS

// ErrNewerSchema means the database was written by a newer hub.
var ErrNewerSchema = errors.New("database schema is newer than this kazami-hub version, downgrade is not supported")

// Store is the metadata database.
type Store struct {
	write *sql.DB
	read  *sql.DB
}

// Open opens the database, creating it if needed, and applies migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	migrations, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return nil, err
	}
	return open(ctx, path, migrations)
}

func open(ctx context.Context, path string, migrations fs.FS) (_ *Store, err error) {
	// SQLite would create the file with the default umask, but it holds password hashes.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // the path comes from the operator
	if err != nil {
		return nil, fmt.Errorf("open meta.db: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("open meta.db: %w", err)
	}

	s := &Store{}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.closePools())
		}
	}()
	if s.write, err = sql.Open("sqlite", dsn(path, false)); err != nil {
		return nil, fmt.Errorf("open meta.db: %w", err)
	}
	s.write.SetMaxOpenConns(1)
	if err = migrate(ctx, s.write, migrations); err != nil {
		return nil, fmt.Errorf("migrate meta.db: %w", err)
	}
	if s.read, err = sql.Open("sqlite", dsn(path, true)); err != nil {
		return nil, fmt.Errorf("open meta.db: %w", err)
	}
	s.read.SetMaxOpenConns(maxReaders)
	s.read.SetMaxIdleConns(maxReaders)
	if err = s.Ping(ctx); err != nil {
		return nil, fmt.Errorf("open meta.db: %w", err)
	}
	return s, nil
}

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	return s.read.QueryRowContext(ctx, "SELECT 1 FROM instance").Scan(&one)
}

// Maintain keeps the query planner statistics fresh until ctx is done.
func (s *Store) Maintain(ctx context.Context) error {
	tick := time.NewTicker(optimizeEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			if err := s.optimize(ctx); err != nil {
				return err
			}
		}
	}
}

// Close optimizes and closes the database.
func (s *Store) Close(ctx context.Context) error {
	return errors.Join(s.optimize(ctx), s.closePools())
}

func (s *Store) optimize(ctx context.Context) error {
	if _, err := s.write.ExecContext(ctx, "PRAGMA optimize"); err != nil {
		return fmt.Errorf("optimize meta.db: %w", err)
	}
	return nil
}

// closePools closes readers first: the last connection to close, the writer,
// can then merge the WAL into the main file.
func (s *Store) closePools() error {
	var errs []error
	for _, db := range []*sql.DB{s.read, s.write} {
		if db != nil {
			errs = append(errs, db.Close())
		}
	}
	return errors.Join(errs...)
}

func dsn(path string, readOnly bool) string {
	// The address has no relative paths: ./data would become /data.
	if full, err := filepath.Abs(path); err == nil {
		path = full
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // file:///C:/...
	}
	q := url.Values{"_pragma": {
		"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(NORMAL)", "foreign_keys(ON)",
	}}
	if readOnly {
		q.Add("_pragma", "query_only(ON)")
	} else {
		// Take the write lock at BEGIN, so a transaction never fails halfway.
		q.Set("_txlock", "immediate")
	}
	return (&url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}).String()
}

func migrate(ctx context.Context, db *sql.DB, migrations fs.FS) error {
	p, err := goose.NewProvider(goose.DialectSQLite3, db, migrations)
	if err != nil {
		return err
	}
	current, err := p.GetDBVersion(ctx)
	if err != nil {
		return err
	}
	sources := p.ListSources()
	if latest := sources[len(sources)-1].Version; current > latest {
		return fmt.Errorf("%w (database %d, supported %d)", ErrNewerSchema, current, latest)
	}
	_, err = p.Up(ctx)
	return err
}
