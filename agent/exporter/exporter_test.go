package exporter

import (
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReasons(t *testing.T) {
	for words, want := range map[string]error{
		`pq: password authentication failed for user "kazami" (28P01)`:                       ErrPassword,
		`Error 1045 (28000): Access denied for user 'kazami'@'10.0.0.1'`:                     ErrPassword,
		`WRONGPASS invalid username-password pair or user is disabled.`:                      ErrPassword,
		`pq: permission denied for function pg_ls_waldir (42501)`:                            ErrGrant,
		`NOPERM User weak has no permissions to run the 'info' command`:                      ErrGrant,
		`pq: no pg_hba.conf entry for host "10.0.0.1", user "kazami", no encryption (28000)`: ErrDenied,
		`Error 1130: Host '10.0.0.1' is not allowed to connect to this MySQL server`:         ErrDenied,
		`pq: database "nothing" does not exist (3D000)`:                                      ErrDatabase,
		`Error 1040: Too many connections`:                                                   ErrFull,
		`pq: SSL is not enabled on the server`:                                               ErrTLS,
		`dial tcp 10.0.0.1:5432: i/o timeout`:                                                ErrTimeout,
		`dial tcp 10.0.0.1:5432: connect: connection refused`:                                ErrRefused,
		`something else`: ErrFailed,
	} {
		require.ErrorIs(t, reason(words), want, words)
	}
}

// The log of an exporter is read on the way: long lines are cut, words about a database are kept.
func TestListen(t *testing.T) {
	p := newProcess()
	at := time.Now()
	p.listen(strings.NewReader(`{"level":"ERROR","target":"db:5432","err":"password authentication failed (28P01)"}`+"\n"+
		strings.Repeat("x", 3*maxLine)+"\nfatal: bad\n"), slog.New(slog.DiscardHandler))
	require.Equal(t, "fatal: bad", p.lastWords())
	require.ErrorIs(t, p.why("db:5432", at, 0), ErrPassword)
	require.NoError(t, p.why("db:5432", time.Now().Add(time.Minute), 0), "words of a former reading")
	require.NoError(t, p.why("other:5432", at, 0))
}

// A password never gets into arguments, addresses or names of sections.
func TestSecretsOnlyInFile(t *testing.T) {
	one := Target{Addr: "10.0.0.1:5432", User: "kazami", Password: "s3cret", Database: "shop"}
	for name, k := range kinds {
		require.NotContains(t, strings.Join(k.args, " ")+k.path(one)+k.target(one), "s3cret", name)
		require.Contains(t, string(k.config([]Target{one})), "s3cret", name)
	}
	other := one
	other.User = "somebody"
	require.NotEqual(t, section(one), section(other), "one database may have two users")
	var got struct {
		Modules map[string]any `json:"auth_modules"`
	}
	require.NoError(t, json.Unmarshal(kinds[Postgres].config([]Target{one, other}), &got))
	require.Len(t, got.Modules, 2)
}

func TestSetWithoutExporters(t *testing.T) {
	s := New(nil, slog.New(slog.DiscardHandler))
	defer s.Close()
	require.Empty(t, s.Types())
	_, err := s.Read(t.Context(), Postgres, Target{}, 1)
	require.ErrorIs(t, err, ErrMissing)
	s.Use("unknown", "s", nil)
}
