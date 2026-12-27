//go:build integration && linux && (amd64 || arm64 || arm)

package exporter

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/platform/dockertest"
)

// The passwords have everything that a file of settings could understand in its own way.
const (
	hard = "p\"'#;$HOME`\\ %s=x"
	easy = "pw"
)

// exporters are the files that "make exporters" has built.
func exporters(t *testing.T) map[string]string {
	dir := os.Getenv("KAZAMI_TEST_EXPORTERS")
	if dir == "" {
		dir = "../../bin/exporters"
	}
	dir, err := filepath.Abs(dir)
	require.NoError(t, err)
	out := map[string]string{}
	for _, name := range []string{Postgres, MySQL, Redis} {
		file := map[string]string{Postgres: "postgres_exporter", MySQL: "mysqld_exporter", Redis: "redis_exporter"}[name]
		out[name] = filepath.Join(dir, file)
		require.FileExists(t, out[name], "run make exporters")
	}
	return out
}

type database struct {
	kind, image, port string
	env               []string
	// setup makes the users kazami, hard and weak. It is repeated until the database is ready.
	setup []string
	has   []string // metrics that the pages need
}

func sql(tool string, lines ...string) []string {
	return append(strings.Fields(tool), strings.Join(lines, ";")+";")
}

var pgText = strings.ReplaceAll(hard, "'", "''")
var myText = strings.NewReplacer(`\`, `\\`, "'", `\'`).Replace(hard)

var databases = []database{
	{
		Postgres, "postgres:18-alpine", "5432/tcp", []string{"POSTGRES_PASSWORD=root"},
		sql("psql -h 127.0.0.1 -U postgres -v ON_ERROR_STOP=1 -c", "CREATE USER kazami WITH PASSWORD 'pw'", "GRANT pg_monitor TO kazami", "CREATE TABLE IF NOT EXISTS orders (id int)", "CREATE USER weak WITH PASSWORD 'pw'", "CREATE USER hard WITH PASSWORD '"+pgText+"'", "GRANT pg_monitor TO hard"),
		[]string{"pg_stat_activity_count", "pg_stat_activity_max_tx_duration", "pg_settings_max_connections", "pg_stat_database_xact_commit", "pg_stat_database_blks_hit", "pg_stat_database_tup_fetched", "pg_stat_database_deadlocks", "pg_database_size_bytes"},
	},
	{
		MySQL, "mysql:8.4", "3306/tcp", []string{"MYSQL_ROOT_PASSWORD=root"},
		sql("mysql -h 127.0.0.1 -uroot -proot -e", "CREATE USER 'kazami'@'%' IDENTIFIED BY 'pw' WITH MAX_USER_CONNECTIONS 3", "GRANT PROCESS, REPLICATION CLIENT ON *.* TO 'kazami'@'%'", "CREATE USER 'hard'@'%' IDENTIFIED BY '"+myText+"'"),
		mysqlMetrics,
	},
	{
		MySQL, "mariadb:11", "3306/tcp", []string{"MARIADB_ROOT_PASSWORD=root"},
		sql("mariadb -h 127.0.0.1 -uroot -proot -e", "CREATE USER 'kazami'@'%' IDENTIFIED BY 'pw' WITH MAX_USER_CONNECTIONS 3", "GRANT PROCESS, REPLICATION CLIENT ON *.* TO 'kazami'@'%'", "CREATE USER 'hard'@'%' IDENTIFIED BY '"+myText+"'"),
		mysqlMetrics,
	},
	{Redis, "redis:7-alpine", "6379/tcp", nil, redisSetup("redis-cli"), redisMetrics},
	{Redis, "valkey/valkey:8-alpine", "6379/tcp", nil, redisSetup("valkey-cli"), redisMetrics},
}

var mysqlMetrics = []string{"mysql_global_status_threads_connected", "mysql_global_variables_max_connections", "mysql_global_status_questions", "mysql_global_status_commands_total", "mysql_global_status_slow_queries", "mysql_global_status_innodb_buffer_pool_read_requests", "mysql_global_status_bytes_sent"}
var redisMetrics = []string{"redis_memory_used_bytes", "redis_memory_max_bytes", "redis_commands_processed_total", "redis_commands_total", "redis_keyspace_hits_total", "redis_db_keys", "redis_connected_clients", "redis_evicted_keys_total", "redis_expired_keys_total"}

func redisSetup(cli string) []string {
	rights := "-@all +ping +info '+config|get' +slowlog +latency" // quoted: | is a pipe for the shell
	return []string{"sh", "-c", fmt.Sprintf(`%[1]s ACL SETUSER kazami on '>pw' %[2]s && %[1]s ACL SETUSER weak on '>pw' -@all +ping && %[1]s ACL SETUSER hard on "$1" %[2]s`, cli, rights), "sh", ">" + hard}
}

// run starts a database with its users, or takes one that is there already: KAZAMI_TEST_DATABASES is a list like postgres:18-alpine=10.0.0.2:5432.
func (d database) run(t *testing.T) string {
	for _, one := range strings.Fields(os.Getenv("KAZAMI_TEST_DATABASES")) {
		if addr, ok := strings.CutPrefix(one, d.image+"="); ok {
			return addr
		}
	}
	options := []string{"-p", "127.0.0.1::" + d.port}
	for _, e := range d.env {
		options = append(options, "-e", e)
	}
	id := dockertest.Start(t, d.image, options)
	require.Eventually(t, func() bool {
		_, err := dockertest.Exec(t, id, d.setup...)
		return err == nil
	}, 2*time.Minute, time.Second)
	return dockertest.Address(t, id, d.port)
}

// TestDatabases reads real databases with the real exporters under the guard.
func TestDatabases(t *testing.T) {
	require.True(t, Supported(), "the kernel of this machine has no Landlock")
	files := exporters(t)
	sockets := func() []string {
		found, err := filepath.Glob(sharedFS + "/kazami-agent-*")
		require.NoError(t, err)
		return found
	}
	before := sockets()
	t.Cleanup(func() { require.Subset(t, before, sockets(), "the folders of the sockets are removed") }) // after all the databases
	for _, d := range databases {
		t.Run(d.image, func(t *testing.T) {
			t.Parallel()
			s := New(files, slog.New(slog.NewTextHandler(t.Output(), nil)))
			t.Cleanup(s.Close)
			addr := d.run(t)
			read := func(target Target) ([]byte, error) {
				target.Addr = addr
				s.Use(d.kind, "one", []Target{target})
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				defer cancel()
				return s.Read(ctx, d.kind, target, 5<<20)
			}
			raw, err := read(Target{User: "kazami", Password: easy})
			require.NoError(t, err)
			for _, name := range d.has {
				require.True(t, strings.Contains(string(raw), "\n"+name+" ") || strings.Contains(string(raw), "\n"+name+"{"), name)
			}
			require.NotContains(t, string(raw), "orders", "there are no series of single tables")
			first := s.all[d.kind].now.pid
			_, err = read(Target{User: "kazami", Password: easy})
			require.NoError(t, err)
			require.Equal(t, first, s.all[d.kind].now.pid, "one exporter reads again and again")

			_, err = read(Target{User: "hard", Password: hard})
			require.NoError(t, err)
			_, err = read(Target{User: "kazami", Password: "wrong"})
			require.ErrorIs(t, err, ErrPassword)
			if d.kind != MySQL { // it shows its status to everybody
				_, err = read(Target{User: "weak", Password: easy})
				require.ErrorIs(t, err, ErrGrant)
			}
			if d.kind == Postgres {
				_, err = read(Target{User: "kazami", Password: easy, Database: "nothing"})
				require.ErrorIs(t, err, ErrDatabase)
			}
			_, err = read(Target{User: "kazami", Password: easy, TLS: true})
			if strings.HasPrefix(d.image, "mysql") || strings.HasPrefix(d.image, "mariadb") {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}

			// A crash: it starts again after a pause, and nothing is left when nobody needs it.
			_, err = read(Target{User: "kazami", Password: easy})
			require.NoError(t, err)
			k := s.all[d.kind]
			k.now.kill(syscall.SIGKILL)
			<-k.now.done
			_, err = read(Target{User: "kazami", Password: easy})
			require.ErrorIs(t, err, ErrDown)
			require.Eventually(t, func() bool { _, err := read(Target{User: "kazami", Password: easy}); return err == nil }, 10*time.Second, 200*time.Millisecond)
			pid := k.now.pid
			s.Use(d.kind, "one", nil)
			require.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }, 5*time.Second, 50*time.Millisecond)
		})
	}
}
