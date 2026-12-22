package meta

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
)

// Snapshot writes a consistent copy of the database to a new file while the hub works.
func (s *Store) Snapshot(ctx context.Context, path string) (err error) {
	// The file holds password hashes. SQLite accepts an empty file here and keeps its rights.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // the path is made by the hub
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// The connections of the store are either busy with writing or refuse to write anything.
	var from string
	if err := s.read.QueryRowContext(ctx, "SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&from); err != nil {
		return err
	}
	src, err := sql.Open("sqlite", dsn(from, false))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, src.Close()) }()
	if _, err := src.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return fmt.Errorf("copy meta.db: %w", err)
	}
	copied, err := sql.Open("sqlite", dsn(path, false)+"&_pragma=journal_mode(DELETE)")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, copied.Close()) }()
	copied.SetMaxOpenConns(1)
	// A session that was closed later must not come back, and the backup itself is not over yet.
	for _, stmt := range []string{
		"DELETE FROM sessions", "DELETE FROM mfa_challenges", "DELETE FROM password_resets", "DELETE FROM setup_tokens",
		"DELETE FROM backups WHERE state = 'running'",
	} {
		if _, err := copied.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("copy meta.db: %w", err)
		}
	}
	return nil
}
