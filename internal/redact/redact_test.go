package redact

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCommand(t *testing.T) {
	for _, c := range []struct {
		program string
		args    []string
		want    string
	}{
		{"mysqld", []string{"mysqld", "--port=3306"}, "mysqld --port=3306"},
		{"mysql", []string{"mysql", "-uroot", "-pS3cret", "shop"}, "mysql -uroot -p*** shop"},
		{"mysqldump", []string{"mysqldump", "--password", "S3cret", "shop"}, "mysqldump --password *** shop"},
		{"redis-cli", []string{"redis-cli", "-a", "S3cret", "ping"}, "redis-cli -a *** ping"},
		{"redis-server", []string{"redis-server", "--requirepass", "S3cret"}, "redis-server --requirepass ***"},
		{"app", []string{"app", "--db-password=S3cret", "--token", "abc", "--verbose"}, "app --db-password=*** --token *** --verbose"},
		{"app", []string{"app", "--auth-token", "--verbose"}, "app --auth-token --verbose"},
		{"app", []string{"app", "postgres://shop:S3cret@db/shop"}, "app postgres://shop:***@db/shop"},
		{"env", []string{"env", "API_KEY=S3cret", "node", "server.js"}, "env API_KEY=*** node server.js"},
		{"agent", []string{"agent", "a8f5f167f44f4964e6c998dee827110c3b"}, "agent ***"},
		{"java", []string{"java", "-Xmx2g", "-jar", "/srv/shop/lib/application-with-a-very-long-name-2.14.jar"}, "java -Xmx2g -jar /srv/shop/lib/application-with-a-very-long-name-2.14.jar"},
		{"curl", []string{"curl", "-u", "me:S3cret", "https://example.com"}, "curl -u *** https://example.com"},
	} {
		require.Equal(t, c.want, Command(c.program, c.args))
	}
}
