package httpapi

import (
	"strconv"
	"testing"
	"time"

	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func TestProcesses(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	report := func(state string) {
		h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "db-01", Agent: &agentproto.AgentInfo{Version: "v1", Processes: state}})
	}
	const path = "/orgs/acme/hosts/db-01/processes"
	report("")
	old := b.ok("GET", path, nil)
	require.Equal(t, "", old.at("state"), "the agent is too old")
	require.Empty(t, items(old))
	report("maybe")
	require.Equal(t, "", b.ok("GET", path, nil).at("state"))
	report("on")
	require.Equal(t, "on", b.ok("GET", "/orgs/acme/hosts/db-01", nil).at("processes"))

	// Ten minutes. Postgres works all the time, a backup only for the third and the fourth of them.
	start := h.now()
	send := func(backup bool) {
		var list []prompb.TimeSeries
		add := func(name string, v float64, labels ...string) {
			list = append(list, sample(h.now(), v, append([]string{"__name__", name}, labels...)...))
		}
		add("kazami_agent_collect_duration_seconds", 0.01, "collector", "processes")
		pg := []string{"process", "postgres", "container", "db", "service", "postgres"}
		add("host_process_cpu_percent", 30, pg...)
		add("host_process_memory_bytes", 2e9, pg...)
		add("host_process_count", 41, pg...)
		if backup {
			own := []string{"process", "restic", "service", "backup"}
			add("host_process_cpu_percent", 100, own...)
			add("host_process_memory_bytes", 6e8, own...)
			add("host_process_count", 2, own...)
			add("host_process_disk_read_bytes_per_second", 5e6, own...)
			add("host_process_disk_written_bytes_per_second", 0, own...)
		}
		h.metrics(key, "h1", list...)
	}
	for i := range 40 {
		send(i >= 8 && i < 16)
		h.wait(15 * time.Second)
	}
	ask := func(from, to time.Duration, more string) result {
		at := func(d time.Duration) string { return strconv.FormatInt(start.Add(d).Unix(), 10) }
		return b.ok("GET", path+"?from="+at(from)+"&to="+at(to)+more, nil)
	}
	names := func(r result) (out []string) {
		for _, one := range items(r) {
			out = append(out, one["process"].(string))
		}
		return out
	}

	spike := ask(2*time.Minute, 4*time.Minute-time.Second, "")
	require.Equal(t, []string{"restic", "postgres"}, names(spike), "who made the spike goes first")
	backup := items(spike)[0]
	require.InDelta(t, 100, backup["cpu"], 1)
	require.InDelta(t, 5e6, backup["read"], 1e5)
	require.InDelta(t, 2, backup["count"], 0)
	require.Equal(t, "backup", backup["service"])
	require.Equal(t, "", backup["container"])
	require.Nil(t, items(spike)[1]["read"], "the disk of others is not known")

	whole := ask(0, 10*time.Minute, "")
	require.Equal(t, []string{"postgres", "restic"}, names(whole))
	require.InDelta(t, 20, items(whole)[1]["cpu"], 1.5, "it worked for a fifth of the time")
	require.InDelta(t, 100, items(whole)[1]["cpuMax"], 0.1)

	require.Equal(t, []string{"postgres"}, names(b.ok("GET", path, nil)), "the last five minutes by default")
	require.Equal(t, []string{"postgres"}, names(ask(2*time.Minute, 4*time.Minute, "&container=db")))
	point := ask(3*time.Minute, 3*time.Minute, "")
	require.Equal(t, []string{"restic", "postgres"}, names(point), "a moment is a minute")
	require.Empty(t, items(ask(-3*time.Hour, -2*time.Hour, "")))
	b.do("GET", path+"?from=yesterday", nil).fails(422, "validation_failed")

	// The rights are the same as for the host, and without metrics there is nothing to tell.
	b.do("GET", "/orgs/acme/hosts/nothing/processes", nil).fails(404, "not_found")
	invite(h, b, "nobody@example.com", newRole(b, "Nobody", m{})).do("GET", path, nil).fails(404, "not_found")
	require.Empty(t, items(invite(h, b, "blind@example.com", newRole(b, "Blind", m{"hosts": "read"})).ok("GET", path, nil)))

	report("off")
	require.Equal(t, "off", b.ok("GET", path, nil).at("state"))
}
