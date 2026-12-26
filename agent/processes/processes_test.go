package processes

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/agent/wire"
)

const (
	boxDB  = "a111111111111111111111111111111111111111111111111111111111111111"
	boxWeb = "b222222222222222222222222222222222222222222222222222222222222222"
	mb     = 1 << 20
)

// one is a process of a test machine.
type one struct {
	comm, cgroup, cmdline string
	parent, flags         int
	cpu, children         int // hundredths of a second
	started               int
	own, shared           int // MB
	read, wrote           int
	state                 string
}

type machine struct {
	t    *testing.T
	root string
	at   time.Time
	c    *Collector
}

func newMachine(t *testing.T, o Options) *machine {
	t.Helper()
	m := &machine{t: t, root: t.TempDir(), at: time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC)}
	o.Root = m.root
	if o.Containers == nil {
		o.Containers = func() map[string]Place { return map[string]Place{boxDB: {"db", "postgres"}, boxWeb: {"web", "web"}} }
	}
	m.c = New(o)
	m.c.now = func() time.Time { return m.at }
	m.c.disk = false
	return m
}

// scan writes the whole machine anew and reads it 10 seconds later.
func (m *machine) scan(list map[int]one) map[string]float64 {
	m.t.Helper()
	proc := filepath.Join(m.root, "proc")
	require.NoError(m.t, os.RemoveAll(proc))
	page := int(m.c.page)
	for pid, p := range list {
		dir := filepath.Join(proc, strconv.Itoa(pid))
		require.NoError(m.t, os.MkdirAll(dir, 0o755))
		if p.state == "" {
			p.state = "S"
		}
		rss := (p.own + p.shared) * mb / page
		for name, text := range map[string]string{
			"stat":    fmt.Sprintf("%d (%s) %s %d 1 1 0 -1 %d 0 0 0 0 %d 0 %d 0 20 0 1 0 %d 1000 %d 18446744073709551615", pid, p.comm, p.state, p.parent, p.flags, p.cpu, p.children, p.started, rss),
			"statm":   fmt.Sprintf("9999 %d %d 1 0 1 0\n", rss, p.shared*mb/page),
			"cgroup":  p.cgroup,
			"cmdline": strings.ReplaceAll(p.cmdline, " ", "\x00") + "\x00",
			"io":      fmt.Sprintf("rchar: 9\nwchar: 9\nsyscr: 1\nsyscw: 1\nread_bytes: %d\nwrite_bytes: %d\ncancelled_write_bytes: 0\n", p.read, p.wrote),
		} {
			require.NoError(m.t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644))
		}
	}
	require.NoError(m.t, os.WriteFile(filepath.Join(proc, "uptime"), []byte("1 1"), 0o644))
	m.at = m.at.Add(10 * time.Second)
	out, err := m.c.Collect()
	require.NoError(m.t, err)
	return flat(out)
}

func flat(list []wire.Sample) map[string]float64 {
	out := map[string]float64{}
	for _, s := range list {
		name := strings.TrimPrefix(s.Name, "host_process_")
		for _, l := range s.Labels {
			if l.Value != "" {
				name += " " + l.Name + "=" + l.Value
			}
		}
		out[name] = s.Value
	}
	return out
}

func docker(id string) string { return "0::/../docker-" + id + ".scope\n" }

func TestTop(t *testing.T) {
	m := newMachine(t, Options{})
	list := map[int]one{
		1:  {comm: "systemd", cgroup: "0::/init.scope", own: 5},
		10: {comm: "postgres", cgroup: docker(boxDB), own: 10, shared: 200, cpu: 100},
		11: {comm: "postgres", cgroup: docker(boxDB), own: 20, shared: 180, cpu: 100},
		20: {comm: "nginx", cgroup: docker(boxWeb), own: 4, cpu: 5000},
		30: {comm: "nginx", cgroup: "12:pids:/system.slice/nginx.service\n1:name=systemd:/system.slice/nginx.service\n0::/", own: 4, cpu: 50},
		40: {comm: "kworker/3:1-eve", cgroup: "0::/", flags: kernelThread},
		41: {comm: "kworker/u8:2", cgroup: "0::/", flags: kernelThread},
		50: {comm: "dead", state: "Z", cpu: 10},
		60: {comm: "backup) S 1 (x", cgroup: "0::/user.slice/user-1000.slice/user@1000.service/app.slice/run-u12.service", own: 60},
	}
	require.Empty(t, m.scan(list), "the load is a difference")

	next := func(pid, cpu int) {
		p := list[pid]
		p.cpu += cpu
		list[pid] = p
	}
	next(10, 300)
	next(11, 200)
	next(30, 20)
	next(40, 60)
	next(41, 60)
	next(50, 5000)
	got := m.scan(list)
	require.Equal(t, map[string]float64{
		"cpu_percent process=postgres container=db service=postgres": 50, "memory_bytes process=postgres container=db service=postgres": 230 * mb, "count process=postgres container=db service=postgres": 2,
		"cpu_percent process=nginx service=nginx": 2, "memory_bytes process=nginx service=nginx": 4 * mb, "count process=nginx service=nginx": 1,
		"cpu_percent process=kworker service=kernel": 12, "memory_bytes process=kworker service=kernel": 0, "count process=kworker service=kernel": 2,
		"cpu_percent process=backup)": 0, "memory_bytes process=backup)": 60 * mb, "count process=backup)": 1,
	}, got, "shared memory is counted once, and what does nothing is not sent")

	// A process that has ended and another one with its number.
	delete(list, 11)
	list[10] = one{comm: "postgres", cgroup: docker(boxDB), own: 10, cpu: 100, started: 5}
	got = m.scan(list)
	require.InDelta(t, 10, got["cpu_percent process=postgres container=db service=postgres"], 0.01, "all of its work is new")
	require.InDelta(t, 0, got["cpu_percent process=kworker service=kernel"], 0.01, "")
}

// Steps of a build live for a second. Their time comes to the one who has started them.
func TestShortProcesses(t *testing.T) {
	m := newMachine(t, Options{})
	list := map[int]one{100: {comm: "make", cpu: 10}, 101: {comm: "cc1", parent: 100, cpu: 200}}
	m.scan(list)
	delete(list, 101)
	list[100] = one{comm: "make", cpu: 10, children: 200 + 50 + 900} // the end of the known one and nine seconds of others
	require.InDelta(t, 95, m.scan(list)["cpu_percent process=make"], 0.01)
	require.Empty(t, m.scan(list))
}

func TestEdgeOfTheList(t *testing.T) {
	m := newMachine(t, Options{})
	list := map[int]one{}
	for i := range 14 {
		list[100+i] = one{comm: "p" + strconv.Itoa(i)}
	}
	work := func(cpu func(i int) int) map[string]float64 {
		for i := range 14 {
			p := list[100+i]
			p.cpu += cpu(i)
			list[100+i] = p
		}
		return m.scan(list)
	}
	work(func(int) int { return 0 })
	got := work(func(i int) int { return 100 - i })
	require.Len(t, got, 30, "ten lines of three numbers")
	require.NotContains(t, got, "count process=p10")
	got = work(func(i int) int { return 50 + i })
	require.Contains(t, got, "count process=p13")
	require.Contains(t, got, "count process=p0", "it was in the list and is still near")
	got = work(func(i int) int { return 9 - i })
	require.Contains(t, got, "count process=p3", "0.6% of a core is not enough to come, but enough to stay")
	require.NotContains(t, got, "count process=p4")
}

func TestManyNames(t *testing.T) {
	m := newMachine(t, Options{})
	scan := func(from int) map[string]float64 {
		list := map[int]one{}
		for i := range 10 {
			list[from+i] = one{comm: "job" + strconv.Itoa(from+i), own: 100}
		}
		return m.scan(list)
	}
	scan(1)
	for i := range 20 {
		require.Len(t, scan(100+10*i), 30)
	}
	got := scan(5000)
	require.Equal(t, map[string]float64{"cpu_percent process=other": 0, "memory_bytes process=other": 1000 * mb, "count process=other": 10}, got)
	m.at = m.at.Add(24 * time.Hour)
	require.Contains(t, scan(6000), "count process=job6000", "every day has its own names")
}

func TestNames(t *testing.T) {
	for _, c := range []struct{ comm, cmdline, want string }{
		{"nginx", "", "nginx"},
		{"containerd-shim", "/usr/bin/containerd-shim-runc-v2 -id x", "containerd-shim-runc-v2"},
		{"gunicorn: maste", "gunicorn: master [shop]", "gunicorn"},
		{"puma 6.4 (tcp:/", "puma 6.4 (tcp://0.0.0.0:3000)", "puma"},
		{"MainThread", "/usr/local/bin/node server.js", "node"},
		{"MainThread", "", "MainThread"},
		{"systemd-journal", "/usr/lib/systemd/systemd-journald", "systemd-journald"},
		{"(sd-pam)", "(sd-pam)", "(sd-pam)"},
		{"\x01\x02", "", "?"},
	} {
		var args []string
		if c.cmdline != "" {
			args = strings.Split(c.cmdline, " ")
		}
		require.Equal(t, c.want, nameOf(c.comm, args), c.comm)
	}
}

func TestPlace(t *testing.T) {
	for raw, want := range map[string][2]string{
		"0::/system.slice/docker-" + boxDB + ".scope":                             {boxDB, ""},
		"12:cpu:/docker/" + boxDB + "\n1:name=systemd:/docker/" + boxDB + "\n":    {boxDB, ""},
		"0::/machine.slice/libpod-" + boxDB + ".scope/container":                  {boxDB, ""},
		"0::/docker/" + boxDB + "/docker/" + boxWeb:                               {boxWeb, ""}, // Docker in Docker
		"0::/system.slice/system-postgresql.slice/postgresql@16-main.service\n":   {"", "postgresql@16-main"},
		"0::/user.slice/user-1000.slice/session-3.scope":                          {"", ""},
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/sync.service": {"", "sync"},
		"0::/system.slice/dbus-:1.2-org.x@0.service":                              {"", ""},
		"": {"", ""}, "broken": {"", ""},
	} {
		box, unit := place([]byte(raw))
		require.Equal(t, want, [2]string{box, unit}, raw)
	}
}

func TestArgumentsAndDisk(t *testing.T) {
	m := newMachine(t, Options{Args: true})
	m.c.disk = true
	list := map[int]one{7: {comm: "app", cmdline: "/srv/app --token S3cret --port 80", own: 60, read: 5 * mb}}
	m.scan(list)
	list[7] = one{comm: "app", cmdline: "/srv/app --token S3cret --port 80", own: 60, read: 25 * mb, wrote: 10 * mb}
	got := m.scan(list)
	const name = " process=app command=/srv/app --token *** --port 80"
	require.InDelta(t, 2*mb, got["disk_read_bytes_per_second"+name], 1)
	require.InDelta(t, 1*mb, got["disk_written_bytes_per_second"+name], 1)

	quiet := newMachine(t, Options{})
	quiet.scan(list)
	require.Contains(t, quiet.scan(list), "count process=app", "without a permission there are only names")
}

// Many small programs share almost all of their memory.
func TestSmallProcesses(t *testing.T) {
	m := newMachine(t, Options{})
	list := map[int]one{}
	for i := range 100 {
		list[100+i] = one{comm: "sleep", shared: 1}
	}
	list[1] = one{comm: "app", own: 60}
	m.scan(list)
	got := m.scan(list)
	require.Contains(t, got, "count process=app")
	require.NotContains(t, got, "count process=sleep", "1 MB and not 100")
}

// A machine with very many processes is not read every time.
func TestRest(t *testing.T) {
	m := newMachine(t, Options{})
	list := map[int]one{7: {comm: "app", own: 60}}
	m.scan(list)
	m.scan(list)
	slow := m.at
	m.c.now = func() time.Time { slow = slow.Add(500 * time.Millisecond); return slow }
	before, err := m.c.Collect()
	require.NoError(t, err)
	require.NotEmpty(t, before)
	rounds := m.c.round
	again, err := m.c.Collect()
	require.NoError(t, err)
	require.Equal(t, before, again)
	require.Equal(t, rounds, m.c.round)
}
