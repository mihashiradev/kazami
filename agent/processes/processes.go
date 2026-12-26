// Package processes finds what loads a machine: which programs take its processor and memory.
//
// A machine has hundreds of processes and most of them do nothing. Processes with the same name in the
// same container are one line, and only the lines at the top leave the machine.
package processes

import (
	"bytes"
	"cmp"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/internal/redact"
)

const (
	top = 10 // of every kind
	// Who is in the list stays there until it is clearly out of it: otherwise lines at the edge blink.
	topStays   = 15
	stays      = 0.6
	leastCPU   = 1        // percent of one core
	leastBytes = 50 << 20 // of memory
	leastDisk  = 1 << 20  // bytes per second

	maxNames   = 200 // different lines in a day, the others are together
	maxName    = 60
	maxCommand = 200
	maxScan    = 32_768 // processes

	// ticks of the processor in a second. It is the same on every system that the agent works on.
	hertz = 100
	// kernelThread is a flag of a process, PF_KTHREAD.
	kernelThread = 0x00200000
	// A machine with very many processes is read less often, so that it takes no more than 2% of a core.
	duty = 50

	kernel = "kernel"
	others = "other"
)

// Options of a collector.
type Options struct {
	Root string // where the root of the machine is
	Args bool   // send the arguments of programs too
	// Containers tells the names of containers and of their services by their ids.
	Containers func() map[string]Place
}

// Place is where a process works.
type Place struct{ Container, Service string }

type line struct {
	process, command string
	Place
}

type process struct {
	parent   uint64
	children uint64 // the time of children that have ended, as the kernel adds it to the parent
	fresh    uint64 // what has come there since the last time
	at       *usage // of this round
	started  uint64 // tells apart two processes with the same number
	cpu, io  uint64
	wrote    uint64
	comm     string
	name     string
	command  string
	box      string // id of a container
	unit     string
	settled  bool // the place is read twice: a process is born in the place of its parent
	seen     uint32
}

type usage struct {
	cpu, read, wrote float64
	own, shared      uint64
	count            int
	disk             bool
}

func (u *usage) memory() float64 { return float64(u.own + u.shared) }

// Collector reads the processes of a machine.
type Collector struct {
	o     Options
	proc  string
	disk  bool // the agent may read what processes write
	page  uint64
	now   func() time.Time
	known map[int]*process
	round uint32
	last  time.Time
	next  time.Time // it rests until then
	out   []wire.Sample
	shown [3]map[line]bool // by processor, memory and disk
	names map[line]bool
	day   int
	buf   []byte
}

// New makes a collector and remembers what works now: the load is a difference between two readings.
func New(o Options) *Collector {
	c := &Collector{
		o: o, proc: filepath.Join(o.Root, "proc"), disk: traces(), page: uint64(os.Getpagesize()), now: time.Now, //nolint:gosec // a page is small
		known: map[int]*process{}, names: map[line]bool{}, buf: make([]byte, 8<<10),
	}
	_, _ = c.Collect() // if it does not work, the next reading tells why
	c.next = time.Time{}
	return c
}

// Collect reads all processes and returns the ones at the top.
func (c *Collector) Collect() ([]wire.Sample, error) {
	at := c.now()
	if at.Before(c.next) {
		return c.out, nil
	}
	dir, err := os.Open(c.proc)
	if err != nil {
		return nil, err
	}
	files, err := dir.Readdirnames(-1)
	_ = dir.Close()
	if err != nil {
		return nil, err
	}
	first, took := c.last.IsZero(), at.Sub(c.last).Seconds()
	c.last = at
	c.round++
	places := c.o.Containers()
	lines := map[line]*usage{}
	n := 0
	for _, file := range files {
		pid, err := strconv.Atoi(file)
		if err != nil {
			continue
		}
		if n++; n > maxScan {
			break
		}
		c.read(pid, first, took, places, lines)
	}
	c.short(took)
	c.out = nil
	if !first && took > 0 {
		c.out = c.samples(lines)
	}
	c.next = at.Add(min(c.now().Sub(at)*duty, 5*time.Minute))
	return c.out, nil
}

// short adds the time of processes that were born and ended between two readings, such as the steps of
// a build. Nobody has seen them, but the kernel gives their time to the parent. What was counted
// before they ended is there too, so it is taken away.
func (c *Collector) short(took float64) {
	counted := map[uint64]uint64{}
	for pid, p := range c.known {
		if p.seen != c.round {
			counted[p.parent] += p.cpu + p.children
			delete(c.known, pid)
		}
	}
	if took <= 0 {
		return
	}
	for pid, p := range c.known {
		if was := counted[uint64(pid)]; p.fresh > was { //nolint:gosec // numbers of processes are positive
			p.at.cpu += float64(p.fresh-was) / hertz / took * 100
		}
	}
}

// file reads a small file of a process into the same memory every time.
func (c *Collector) file(pid int, name string) []byte {
	f, err := os.Open(c.proc + "/" + strconv.Itoa(pid) + "/" + name) //nolint:gosec // a file of /proc
	if err != nil {
		return nil // it has just ended, or it is not for us
	}
	defer func() { _ = f.Close() }()
	n, err := io.ReadFull(f, c.buf)
	if err != nil && n == 0 {
		return nil
	}
	return c.buf[:n]
}

func number(b []byte) uint64 {
	var n uint64
	for _, d := range b {
		if d < '0' || d > '9' {
			return n
		}
		n = n*10 + uint64(d-'0')
	}
	return n
}

// stat is a part of /proc/<pid>/stat.
type stat struct {
	comm                                        string
	state                                       byte
	parent, flags, cpu, children, started, size uint64
}

func parseStat(raw []byte) (s stat, ok bool) {
	open, end := bytes.IndexByte(raw, '('), bytes.LastIndexByte(raw, ')') // a name may have any characters
	if open < 0 || end < open {
		return s, false
	}
	s.comm = string(raw[open+1 : end])
	i := 0
	for f := range bytes.FieldsSeq(raw[end+1:]) {
		switch i { // fields 3 and on
		case 0:
			s.state = f[0]
		case 1:
			s.parent = number(f)
		case 6:
			s.flags = number(f)
		case 11, 12:
			s.cpu += number(f)
		case 13, 14:
			s.children += number(f)
		case 19:
			s.started = number(f)
		case 21:
			s.size = number(f)
		}
		i++
	}
	return s, i > 21
}

func (c *Collector) read(pid int, first bool, took float64, places map[string]Place, lines map[line]*usage) {
	s, ok := parseStat(c.file(pid, "stat"))
	if !ok || s.state == 'Z' {
		return
	}
	p := c.known[pid]
	fresh := p == nil || p.started != s.started
	if fresh {
		p = &process{started: s.started}
		c.known[pid] = p
	}
	if fresh || !p.settled || p.comm != s.comm {
		c.describe(pid, p, s)
		p.settled = !fresh
	}
	p.seen = c.round
	// A process that was not here the last time has done all of its work since then.
	var spent uint64
	p.fresh = 0
	if known := !fresh || !first; known && s.cpu >= p.cpu && s.children >= p.children {
		spent, p.fresh = s.cpu-p.cpu, s.children-p.children
	}
	p.cpu, p.children, p.parent = s.cpu, s.children, s.parent

	key := line{p.name, p.command, Place{Service: p.unit}}
	if p.box != "" {
		key.Place = places[p.box]
	}
	u := lines[key]
	if u == nil {
		u = &usage{}
		lines[key] = u
	}
	u.count++
	p.at = u
	if took > 0 {
		u.cpu += float64(spent) / hertz / took * 100
	}
	// Processes of one program share memory: the buffers of Postgres are in every one of its processes.
	// They are counted once, by the process that has most of them.
	own, shared := s.size*c.page, uint64(0)
	if own > 0 { // threads of the kernel have none
		var parts [3]uint64
		i := 0
		for f := range bytes.FieldsSeq(c.file(pid, "statm")) {
			if i < len(parts) {
				parts[i] = number(f)
			}
			i++
		}
		if i > 2 && parts[2] <= parts[1] {
			own, shared = (parts[1]-parts[2])*c.page, parts[2]*c.page
		}
	}
	u.own += own
	u.shared = max(u.shared, shared)
	if c.disk {
		c.readDisk(pid, p, fresh && first, took, u)
	}
}

func (c *Collector) readDisk(pid int, p *process, skip bool, took float64, u *usage) {
	raw := c.file(pid, "io")
	if raw == nil {
		return
	}
	var read, wrote uint64
	for l := range bytes.Lines(raw) {
		if v, ok := bytes.CutPrefix(l, []byte("read_bytes: ")); ok {
			read = number(v)
		} else if v, ok := bytes.CutPrefix(l, []byte("write_bytes: ")); ok {
			wrote = number(v)
		}
	}
	if !skip && took > 0 && read >= p.io && wrote >= p.wrote {
		u.disk = true
		u.read += float64(read-p.io) / took
		u.wrote += float64(wrote-p.wrote) / took
	}
	p.io, p.wrote = read, wrote
}

// describe finds what a process is called and where it works.
func (c *Collector) describe(pid int, p *process, s stat) {
	p.comm = s.comm
	p.box, p.unit = place(c.file(pid, "cgroup"))
	if s.flags&kernelThread != 0 {
		// kworker/u8:3-events and thousands of others are one thing.
		name, _, _ := strings.Cut(s.comm, "/")
		name, _, _ = strings.Cut(name, ":")
		p.name, p.command, p.box, p.unit = clean(name, maxName), "", "", kernel
		return
	}
	var args []string
	if c.o.Args || len(s.comm) >= 15 || slices.Contains(vague, s.comm) {
		args = strings.Split(strings.TrimRight(string(c.file(pid, "cmdline")), "\x00"), "\x00")
	}
	p.name = nameOf(s.comm, args)
	if c.o.Args && len(args) > 0 {
		p.command = clean(redact.Command(p.name, args), maxCommand)
	}
}

// vague are names that the main thread gets from a language and not from the program.
var vague = []string{"MainThread", "main", "exe"}

// nameOf makes a name from what the kernel keeps: it is cut to 15 characters, and some programs write
// their state there, like "gunicorn: maste".
func nameOf(comm string, args []string) string {
	name := comm
	if len(args) > 0 {
		full, _, _ := strings.Cut(args[0], " ")
		full = strings.TrimSuffix(full[strings.LastIndexByte(full, '/')+1:], ":")
		if full != "" && (slices.Contains(vague, comm) || len(full) > len(comm) && strings.HasPrefix(full, comm)) {
			name = full
		}
	}
	if i := strings.IndexAny(name, ": "); i > 0 {
		name = name[:i]
	}
	return cmp.Or(clean(name, maxName), "?")
}

func clean(text string, most int) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, ""))
	return wire.Clip(strings.TrimSpace(text), most)
}

var containerID = regexp.MustCompile(`[0-9a-f]{64}`)

// place finds the container or the unit of systemd in the control groups of a process.
func place(raw []byte) (box, unit string) {
	for l := range bytes.Lines(raw) {
		parts := bytes.SplitN(bytes.TrimSpace(l), []byte(":"), 3)
		if len(parts) != 3 {
			continue
		}
		if ids := containerID.FindAll(parts[2], -1); ids != nil {
			return string(ids[len(ids)-1]), ""
		}
		if len(parts[1]) != 0 && !bytes.Equal(parts[1], []byte("name=systemd")) {
			continue
		}
		for part := range strings.SplitSeq(string(parts[2]), "/") {
			name, ok := strings.CutSuffix(part, ".service")
			// user@1000 is a session of a person, and names with run- are made for one start.
			if ok && !strings.HasPrefix(name, "user@") && !strings.HasPrefix(name, "run-") && !strings.Contains(name, ":") {
				unit = clean(name, maxName)
			}
		}
	}
	return "", unit
}

// samples chooses the lines that are worth to be sent.
func (c *Collector) samples(lines map[line]*usage) []wire.Sample {
	chosen := map[line]bool{}
	list := make([]line, 0, len(lines))
	for l := range lines {
		list = append(list, l)
	}
	for kind, by := range []struct {
		least float64
		get   func(*usage) float64
	}{
		{leastCPU, func(u *usage) float64 { return u.cpu }},
		{leastBytes, (*usage).memory},
		{leastDisk, func(u *usage) float64 { return u.read + u.wrote }},
	} {
		slices.SortFunc(list, func(a, b line) int {
			return cmp.Or(cmp.Compare(by.get(lines[b]), by.get(lines[a])), cmp.Compare(a.process, b.process), cmp.Compare(a.Container, b.Container))
		})
		now := map[line]bool{}
		for i, l := range list[:min(len(list), topStays)] {
			if v := by.get(lines[l]); i < top && v >= by.least || c.shown[kind][l] && v >= by.least*stays {
				now[l], chosen[l] = true, true
			}
		}
		c.shown[kind] = now
	}
	if day := c.now().YearDay(); day != c.day {
		c.day = day
		clear(c.names)
	}
	rest := usage{}
	var out []wire.Sample
	for _, l := range list {
		if !chosen[l] {
			continue
		}
		u := lines[l]
		if !c.names[l] {
			if len(c.names) >= maxNames {
				rest.cpu, rest.read, rest.wrote = rest.cpu+u.cpu, rest.read+u.read, rest.wrote+u.wrote
				rest.own, rest.count, rest.disk = rest.own+u.own+u.shared, rest.count+u.count, rest.disk || u.disk
				continue
			}
			c.names[l] = true
		}
		out = add(out, l, u)
	}
	if rest.count > 0 {
		out = add(out, line{process: others}, &rest)
	}
	return out
}

func add(out []wire.Sample, l line, u *usage) []wire.Sample {
	labels := wire.Labels("process", l.process, "command", l.command, "container", l.Container, "service", l.Service)
	out = append(out,
		wire.Sample{Name: "host_process_cpu_percent", Value: u.cpu, Labels: labels},
		wire.Sample{Name: "host_process_memory_bytes", Value: u.memory(), Labels: labels},
		wire.Sample{Name: "host_process_count", Value: float64(u.count), Labels: labels})
	if u.disk {
		out = append(out,
			wire.Sample{Name: "host_process_disk_read_bytes_per_second", Value: u.read, Labels: labels},
			wire.Sample{Name: "host_process_disk_written_bytes_per_second", Value: u.wrote, Labels: labels})
	}
	return out
}

// Meta describes the metrics of this package.
var Meta = []wire.Meta{
	{Name: "host_process_cpu_percent", Type: wire.Gauge, Help: "CPU load of processes with the same name, 100 is one whole processor. Only the ones at the top"},
	{Name: "host_process_memory_bytes", Type: wire.Gauge, Help: "Memory of processes with the same name, what they share is counted once"},
	{Name: "host_process_count", Type: wire.Gauge, Help: "How many processes have the same name"},
	{Name: "host_process_disk_read_bytes_per_second", Type: wire.Gauge, Help: "What processes with the same name read from disks, if the agent has the right SYS_PTRACE"},
	{Name: "host_process_disk_written_bytes_per_second", Type: wire.Gauge, Help: "What processes with the same name write to disks, if the agent has the right SYS_PTRACE"},
}
