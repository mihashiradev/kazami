package meta

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

func testKeys(t *testing.T, fill string) *crypto.Keys {
	t.Helper()
	k, err := crypto.Derive([]byte(strings.Repeat(fill, 32)))
	require.NoError(t, err)
	return k
}

func TestBindKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meta.db")
	s := openTest(t, path)
	require.NoError(t, s.BindKey(t.Context(), testKeys(t, "a")))
	require.NoError(t, s.Close(t.Context()))

	s = openTest(t, path)
	defer func() { require.NoError(t, s.Close(t.Context())) }()
	require.NoError(t, s.BindKey(t.Context(), testKeys(t, "a")))
	require.ErrorIs(t, s.BindKey(t.Context(), testKeys(t, "b")), ErrWrongKey)
}

func TestRotateKey(t *testing.T) {
	ctx := t.Context()
	s := openTest(t, filepath.Join(t.TempDir(), "meta.db"))
	defer func() { require.NoError(t, s.Close(ctx)) }()
	first, second, third := testKeys(t, "a"), testKeys(t, "b"), testKeys(t, "c")
	require.NoError(t, s.BindKey(ctx, first))

	aad := crypto.AAD("mail_settings", "password", "o1")
	require.NoError(t, s.Tx(ctx, func(q *db.Queries) error {
		require.NoError(t, q.CreateOrg(ctx, db.CreateOrgParams{ID: "o1", Slug: "acme", Name: "Acme", Tint: "blue", Timezone: "UTC", TimeFormat: "24", Workloads: "services"}))
		require.NoError(t, q.CreateUser(ctx, db.CreateUserParams{ID: "u1", Email: "a@b.c", Name: "A", Lang: "en", Auth: "password"}))
		require.NoError(t, q.CreateSession(ctx, db.CreateSessionParams{ID: "s1", UserID: "u1", TokenHash: []byte("h"), Method: "password"}))
		return q.CreateMailSettings(ctx, db.CreateMailSettingsParams{
			OrgID: "o1", Port: 25, Security: "tls", Password: first.Seal(aad, "smtp-password"),
		})
	}))
	apiHash := first.HashToken("kz_api_1")

	_, err := s.RotateKey(ctx, second, third)
	require.ErrorIs(t, err, ErrWrongKey)
	_, err = s.RotateKey(ctx, first, testKeys(t, "a"))
	require.Error(t, err)

	n, err := s.RotateKey(ctx, first, second)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	n, err = s.RotateKey(ctx, second, third)
	require.NoError(t, err)
	require.Equal(t, 2, n, "the mail password and the retired token key")

	require.ErrorIs(t, s.BindKey(ctx, testKeys(t, "b")), ErrWrongKey)
	keys := testKeys(t, "c")
	require.NoError(t, s.BindKey(ctx, keys))
	mail, err := s.Read().GetMailSettings(ctx, "o1")
	require.NoError(t, err)
	got, err := keys.Open(aad, mail.Password)
	require.NoError(t, err)
	require.Equal(t, "smtp-password", got)
	require.Contains(t, keys.TokenHashes("kz_api_1"), apiHash, "API tokens survive two rotations")
	_, err = s.Read().GetSessionByHash(ctx, []byte("h"))
	require.True(t, NotFound(err), "sessions do not survive")
}

// Every BLOB column must be either a hash or picture, or be known to the key rotation.
func TestSealedColumnsAreComplete(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "meta.db"))
	defer func() { require.NoError(t, s.Close(t.Context())) }()
	rows, err := s.read.QueryContext(t.Context(), `
		SELECT m.name, c.name FROM sqlite_schema m, pragma_table_info(m.name) c
		WHERE m.type = 'table' AND c.type = 'BLOB' AND c.name NOT LIKE '%\_hash' ESCAPE '\'
		  AND c.name NOT IN ('key_check', 'avatar')`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var inSchema, known []string
	for rows.Next() {
		var table, column string
		require.NoError(t, rows.Scan(&table, &column))
		inSchema = append(inSchema, table+"."+column)
	}
	require.NoError(t, rows.Err())
	for _, c := range sealedColumns {
		known = append(known, c.table+"."+c.column)
	}
	require.ElementsMatch(t, inSchema, known)
}

func TestTxRollsBack(t *testing.T) {
	ctx := t.Context()
	s := openTest(t, filepath.Join(t.TempDir(), "meta.db"))
	defer func() { require.NoError(t, s.Close(ctx)) }()
	require.ErrorIs(t, s.Tx(ctx, func(q *db.Queries) error {
		require.NoError(t, q.CreateOrg(ctx, db.CreateOrgParams{ID: "o1", Slug: "acme", Name: "Acme", Tint: "blue", Timezone: "UTC", TimeFormat: "24", Workloads: "services"}))
		return ErrWrongKey
	}), ErrWrongKey)
	_, err := s.Read().GetOrg(ctx, "o1")
	require.True(t, NotFound(err))
}
