package logs

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRename(t *testing.T) {
	fn := func(field, value string) string {
		return map[string]string{Host + " web": "db", Host + " old": "", Name + " api": "my api"}[field+" "+value] + map[bool]string{true: value}[value == "x" || value == "$host"]
	}
	for _, c := range []struct{ text, want string }{
		{`error  host:web  "host:web"  | count by host`, `error  host:db  "host:web" | count by host`},
		{`host:x error`, `host:x error`},
		{`host:=web,x`, `host:db,x`},
		{`Host:"web" /host:web/ path:=web`, `Host:db /host:web/ path:=web`},
		{`host:old`, ``},
		{`a host:x,old b`, `a b`},
		{`host:old | p95(ms) by host`, `| p95(ms) by host`},
		{`-host:old container:api`, `-host:old container:"my api"`},
		{`host:$host status:>=500`, `host:$host status:>=500`},
	} {
		require.Equal(t, c.want, Rename(c.text, fn), c.text)
	}
}
