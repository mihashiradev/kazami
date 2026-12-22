package meta

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// ErrWrongKey means the database was encrypted with another master key.
var ErrWrongKey = errors.New("the key does not match the data: this database was created with another KAZAMI_SECRET_KEY; " +
	"set the original key, or use the rotate-key command to change it")

// sealedColumn is a column with crypto.Secret values. id is the column used in the AAD.
type sealedColumn struct{ table, column, id string }

// sealedColumns must list every encrypted column, otherwise a key rotation would lose it.
var sealedColumns = []sealedColumn{
	{"users", "mfa_secret", "id"},
	{"users", "mfa_pending_secret", "id"},
	{"sso_settings", "secret", "org_id"},
	{"mail_settings", "password", "org_id"},
	{"backup_settings", "secret", "id"},
	{"ai_providers", "api_key", "id"},
	{"channels", "secret", "id"},
	{"instance", "push_key", "id"},
	{"push_devices", "subscription", "id"},
	{"scrape_targets", "secret", "source_id"},
	{"retired_keys", "token_key", "key_id"},
}

func retiredAAD(id crypto.KeyID) string {
	return crypto.AAD("retired_keys", "token_key", fmt.Sprint(int64(id)))
}

// BindKey ties a new database to the master key, or checks that an existing one
// belongs to it. It also loads token keys from before key rotations.
func (s *Store) BindKey(ctx context.Context, keys *crypto.Keys) error {
	err := s.Tx(ctx, func(q *db.Queries) error {
		inst, err := q.GetInstance(ctx)
		if err != nil {
			return err
		}
		if inst.KeyCheck == nil {
			return q.SetInstanceKey(ctx, db.SetInstanceKeyParams{
				KeyCheck: keys.CheckValue(), KeyID: keys.ID(), UpdatedAt: time.Now().UnixMilli(),
			})
		}
		if !keys.CheckMatches(inst.KeyCheck) {
			return ErrWrongKey
		}
		return nil
	})
	if err != nil {
		return err
	}
	retired, err := s.Read().ListRetiredKeys(ctx)
	if err != nil {
		return err
	}
	for _, r := range retired {
		raw, err := keys.Open(retiredAAD(r.KeyID), r.TokenKey)
		if err != nil {
			return fmt.Errorf("retired token key %d: %w", r.KeyID, err)
		}
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return fmt.Errorf("retired token key %d: %w", r.KeyID, err)
		}
		keys.Retire(key)
	}
	return nil
}

// RotateKey encrypts every secret again with a new master key, in one transaction.
// Hashes of tokens cannot be recomputed, so the old token key is kept, sealed with
// the new one, and API tokens keep working. Everyone has to sign in again.
func (s *Store) RotateKey(ctx context.Context, from, to *crypto.Keys) (secrets int, err error) {
	if from.ID() == to.ID() {
		return 0, errors.New("the new key is the same as the old one")
	}
	tx, err := s.write.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }() // a no-op after Commit
	q := db.New(tx)

	inst, err := q.GetInstance(ctx)
	if err != nil {
		return 0, err
	}
	if !from.CheckMatches(inst.KeyCheck) {
		return 0, ErrWrongKey
	}
	for _, c := range sealedColumns {
		n, err := reseal(ctx, tx, c, from, to)
		if err != nil {
			return 0, fmt.Errorf("%s.%s: %w", c.table, c.column, err)
		}
		secrets += n
	}
	now := time.Now().UnixMilli()
	if err := errors.Join(
		q.AddRetiredKey(ctx, db.AddRetiredKeyParams{
			KeyID:     from.ID(),
			TokenKey:  to.Seal(retiredAAD(from.ID()), base64.StdEncoding.EncodeToString(from.TokenKey())),
			RetiredAt: now,
		}),
		q.DeleteAllSessions(ctx),
		q.DeleteAllMFAChallenges(ctx),
		q.DeleteAllPasswordResets(ctx),
		q.DeleteSetupTokens(ctx),
		q.SetInstanceKey(ctx, db.SetInstanceKeyParams{KeyCheck: to.CheckValue(), KeyID: to.ID(), UpdatedAt: now}),
	); err != nil {
		return 0, err
	}
	return secrets, tx.Commit()
}

func reseal(ctx context.Context, tx db.DBTX, c sealedColumn, from, to *crypto.Keys) (int, error) {
	type row struct {
		id     string
		secret crypto.Secret
	}
	// The names come from the list above, never from a request.
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("SELECT CAST(%s AS TEXT), %s FROM %s WHERE %s IS NOT NULL", c.id, c.column, c.table, c.column))
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.secret); err != nil {
			return 0, err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	update := fmt.Sprintf("UPDATE %s SET %s = ? WHERE CAST(%s AS TEXT) = ?", c.table, c.column, c.id)
	for _, r := range all {
		aad := crypto.AAD(c.table, c.column, r.id)
		plain, err := from.Open(aad, r.secret)
		if err != nil {
			return 0, fmt.Errorf("row %s: %w", r.id, err)
		}
		if _, err := tx.ExecContext(ctx, update, to.Seal(aad, plain), r.id); err != nil {
			return 0, err
		}
	}
	return len(all), nil
}
