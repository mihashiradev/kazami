package meta

import (
	"context"
	"database/sql"
	"errors"

	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// Read returns queries that only read. They see everything committed before the call.
func (s *Store) Read() *db.Queries { return db.New(s.read) }

// Tx runs fn in a write transaction. There is one writer, so what fn reads cannot
// change before the commit. fn must use only the given queries and must not wait
// for the network: all other writes stand in line meanwhile.
func (s *Store) Tx(ctx context.Context, fn func(q *db.Queries) error) (err error) {
	tx, err := s.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			err = errors.Join(err, rbErr)
		}
	}()
	if err := fn(db.New(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// NotFound reports whether a query returned no rows.
func NotFound(err error) bool { return errors.Is(err, sql.ErrNoRows) }
