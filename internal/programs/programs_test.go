package programs

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/prometheus/prometheus/promql/parser"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func TestTypes(t *testing.T) {
	var ids []string
	for _, one := range All {
		ids = append(ids, one.ID)
		require.Equal(t, strconv.Itoa(one.Port), PortOf(one.Scheme), one.ID)
		require.GreaterOrEqual(t, len(one.Numbers), 2, "two numbers are in the list of services")
		require.Contains(t, one.Rules[0].Expr, one.Up+"{", "the first rule is that the program does not answer")
		var exprs []string
		for _, n := range one.Numbers {
			exprs = append(exprs, n.Expr)
			if n.Max != "" {
				exprs = append(exprs, n.Max)
			}
		}
		for _, c := range one.Charts {
			for _, s := range c.Series {
				exprs = append(exprs, s.Expr)
			}
			if c.Limit != "" {
				exprs = append(exprs, c.Limit)
			}
		}
		for _, r := range one.Rules {
			require.Contains(t, []string{"critical", "warning"}, r.Severity)
			exprs = append(exprs, r.Expr)
		}
		require.True(t, agentproto.ValidLogPath(one.Logs.Folder))
		require.True(t, strings.HasPrefix(one.Logs.Folder, agentproto.LogFolder+"/"), "agents may read it")
		for _, l := range one.Logs.Patterns {
			require.NoError(t, logs.Pattern{Text: l.Pattern}.Check(), l.Pattern)
			for _, text := range regexp.MustCompile("<[^>]+>").Split(l.Pattern, -1) {
				require.Contains(t, l.Example, text)
			}
		}
		p := parser.NewParser(parser.Options{})
		for _, e := range exprs {
			require.Contains(t, e, "$filter", e)
			require.Contains(t, e, "$by", e)
			for _, ready := range []string{Query(e, `job=~"a|b",project="p"`, "by (project, job)", "2m"), Query(e, "", "", "1m")} {
				_, err := p.ParseExpr(ready)
				require.NoError(t, err, ready)
			}
		}
	}
	slices.Sort(ids)
	want := slices.Clone(agentproto.Types)
	slices.Sort(want)
	require.Equal(t, want, ids, "the agent and the hub know the same programs")
}

func TestOfImage(t *testing.T) {
	for image, want := range map[string]string{
		"postgres:18-alpine": "postgres", "docker.io/library/postgres": "postgres", "postgis/postgis:17-3.5": "postgres", "pgvector/pgvector:pg17": "postgres",
		"registry.local:5000/team/redis@sha256:abc": "redis", "valkey/valkey:8": "redis", "mariadb:11": "mysql", "nginxinc/nginx-unprivileged:1": "nginx",
		"quay.io/prometheuscommunity/postgres-exporter": "", "redis/redisinsight:latest": "", "shop-api:1": "", "": "",
	} {
		require.Equal(t, want, OfImage(image), image)
	}
}
