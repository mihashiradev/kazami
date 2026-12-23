// Package hoststat reads the state of a machine from /proc and /sys.
package hoststat

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/procfs"
	"github.com/prometheus/procfs/blockdevice"

	"github.com/mihashiradev/kazami/agent/wire"
)

const statTimeout = 3 * time.Second

// Reader reads a machine whose root is mounted somewhere.
type Reader struct {
	root  string
	proc  procfs.FS
	init  procfs.FS // process 1: it is in the network of the machine, unlike a container
	block blockdevice.FS
	usage func(root, mount string) (Usage, error)

	last  procfs.CPUStat // of the previous reading
	stuck map[string]chan struct{}

	now    func() time.Time
	pool   func(device, name string) ([]byte, error)
	spun   map[string]bool   // fans that have worked
	meters map[string]meter  // counters of cards
	names  map[string]string // of cards by their numbers
	smi    smi
}

// Usage is the size of a file system in bytes.
type Usage struct{ Total, Used, Available uint64 }

// New opens /proc and /sys under root.
func New(root string) (*Reader, error) {
	r := &Reader{
		root: root, usage: usage, stuck: map[string]chan struct{}{}, now: time.Now, pool: pool,
		spun: map[string]bool{}, meters: map[string]meter{}, names: map[string]string{}, smi: smi{run: runSMI},
	}
	var err1, err2, err3 error
	r.proc, err1 = procfs.NewFS(r.path("proc"))
	r.init, err2 = procfs.NewFS(r.path("proc/1"))
	r.block, err3 = blockdevice.NewFS(r.path("proc"), r.path("sys"))
	if err := errors.Join(err1, err2, err3); err != nil {
		return nil, fmt.Errorf("the machine is not visible in %s: %w", root, err)
	}
	// CPU load is a difference between two readings.
	if stat, err := r.proc.Stat(); err == nil {
		r.last = stat.CPUTotal
	}
	return r, nil
}

func (r *Reader) path(rel string) string { return filepath.Join(r.root, rel) }

// samples collects metrics of one reading.
type samples []wire.Sample

func (s *samples) add(name string, v float64, labels ...string) {
	*s = append(*s, wire.Sample{Name: "host_" + name, Value: v, Labels: wire.Labels(labels...)})
}

// Collect reads everything. What cannot be read is left out and described by the error.
func (r *Reader) Collect() ([]wire.Sample, error) {
	var out samples
	var errs []error
	for name, read := range map[string]func(*samples) error{
		"cpu": r.cpu, "memory": r.memory, "load": r.load, "disks": r.disks, "disk io": r.diskIO, "network": r.network, "temperature": r.temperature,
		"raid": r.raid, "zfs": r.zfsHealth, "fans": r.fans, "battery": r.battery, "gpu": r.gpus,
	} {
		if err := protect(func() error { return read(&out) }); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}
	slices.SortFunc(errs, func(a, b error) int { return cmp.Compare(a.Error(), b.Error()) })
	return out, errors.Join(errs...)
}

// protect keeps one broken file from stopping the rest.
func protect(read func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return read()
}

func (r *Reader) cpu(out *samples) error {
	stat, err := r.proc.Stat()
	if err != nil {
		return err
	}
	c, last := stat.CPUTotal, r.last
	r.last = c
	busy := func(c procfs.CPUStat) float64 { return c.User + c.Nice + c.System + c.IRQ + c.SoftIRQ + c.Steal }
	total := busy(c) + c.Idle + c.Iowait - busy(last) - last.Idle - last.Iowait
	if total > 0.005 { // the kernel counts hundredths of a second
		out.add("cpu_usage_percent", min(100, max(0, (busy(c)-busy(last))/total*100)))
	}
	for mode, v := range map[string]float64{
		"user": c.User, "nice": c.Nice, "system": c.System, "idle": c.Idle, "iowait": c.Iowait, "irq": c.IRQ, "softirq": c.SoftIRQ, "steal": c.Steal,
	} {
		out.add("cpu_seconds_total", v, "mode", mode)
	}
	out.add("cpu_cores", float64(len(stat.CPU)))
	out.add("processes", float64(stat.ProcessesRunning), "state", "running")
	out.add("processes", float64(stat.ProcessesBlocked), "state", "blocked")
	if stat.BootTime > 0 {
		out.add("boot_time_seconds", float64(stat.BootTime))
	}
	raw, err := os.ReadFile(r.path("proc/uptime"))
	if err != nil {
		return err
	}
	first, _, _ := strings.Cut(string(raw), " ")
	uptime, err := strconv.ParseFloat(first, 64)
	if err != nil {
		return err
	}
	out.add("uptime_seconds", uptime)
	return nil
}

func (r *Reader) memory(out *samples) error {
	info, err := r.proc.Meminfo()
	if err != nil {
		return err
	}
	get := func(v *uint64) float64 {
		if v == nil {
			return 0
		}
		return float64(*v)
	}
	if info.MemTotalBytes == nil || info.MemAvailableBytes == nil {
		return errors.New("no MemTotal or MemAvailable")
	}
	total, free := get(info.MemTotalBytes), get(info.MemFreeBytes)
	used := total - get(info.MemAvailableBytes)
	arc, spare := r.zfsCache()
	used = max(0, used-spare)
	cached, buffers := arc+get(info.CachedBytes)+get(info.SReclaimableBytes), get(info.BuffersBytes)
	out.add("memory_total_bytes", total)
	if arc > 0 {
		out.add("zfs_cache_bytes", arc)
	}
	out.add("memory_used_bytes", used)
	if total > 0 {
		out.add("memory_usage_percent", used/total*100)
	}
	out.add("memory_cached_bytes", cached)
	out.add("memory_buffers_bytes", buffers)
	out.add("memory_apps_bytes", max(0, total-free-cached-buffers))
	out.add("swap_total_bytes", get(info.SwapTotalBytes))
	out.add("swap_used_bytes", get(info.SwapTotalBytes)-get(info.SwapFreeBytes))
	return nil
}

func (r *Reader) load(out *samples) error {
	l, err := r.proc.LoadAvg()
	if err != nil {
		return err
	}
	out.add("load1", l.Load1)
	out.add("load5", l.Load5)
	out.add("load15", l.Load15)
	return nil
}

// Local file systems that hold data. Others are virtual, read-only images or live on another machine.
var fileSystems = []string{"ext2", "ext3", "ext4", "xfs", "btrfs", "zfs", "f2fs", "jfs", "reiserfs", "bcachefs", "vfat", "exfat", "ntfs", "ntfs3", "fuseblk"}

var mountEscapes = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)

// mounts lists real disks, each once: Docker and systemd mount the same disk in many places.
func (r *Reader) mounts() ([]*procfs.MountInfo, error) {
	all, err := r.proc.GetProcMounts(1)
	if err != nil {
		return nil, err
	}
	best := map[string]*procfs.MountInfo{}
	for _, m := range all {
		if !slices.Contains(fileSystems, m.FSType) || strings.HasPrefix(m.Source, "/dev/loop") || strings.Contains(m.MountPoint, "/docker/zfs/graph/") { // layers of images
			continue
		}
		m.MountPoint = mountEscapes.Replace(m.MountPoint)
		if old := best[m.MajorMinorVer]; old == nil || len(m.MountPoint) < len(old.MountPoint) {
			best[m.MajorMinorVer] = m
		}
	}
	out := make([]*procfs.MountInfo, 0, len(best))
	for _, m := range best {
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b *procfs.MountInfo) int { return cmp.Compare(a.MountPoint, b.MountPoint) })
	return out, nil
}

func (r *Reader) disks(out *samples) error {
	list, err := r.mounts()
	if err != nil {
		return err
	}
	var errs []error
	pools := r.zfsPools()
	mounted := map[string]bool{}
	for _, m := range list {
		// A dataset knows only its own files, and its neighbours take the same space: the size of the
		// pool tells when the space ends. The list goes from the shortest path.
		name, _, _ := strings.Cut(m.Source, "/")
		if p, ok := pools[name]; ok && m.FSType == "zfs" {
			if !mounted[name] {
				mounted[name] = true
				p.add(out, m.MountPoint)
			}
			continue
		}
		u, err := r.sizeOf(m.MountPoint)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", m.MountPoint, err))
			continue
		}
		if u.Total == 0 {
			continue
		}
		labels := []string{"mount", m.MountPoint, "device", strings.TrimPrefix(m.Source, "/dev/"), "fstype", m.FSType}
		out.add("disk_total_bytes", float64(u.Total), labels...)
		out.add("disk_used_bytes", float64(u.Used), labels...)
		// As df does: the space reserved for root is not free for others.
		if can := u.Used + u.Available; can > 0 {
			out.add("disk_usage_percent", float64(u.Used)/float64(can)*100, labels...)
		}
	}
	for name, p := range pools {
		if !mounted[name] {
			p.add(out, name)
		}
	}
	return errors.Join(errs...)
}

// sizeOf asks a file system for its size. A broken disk may never answer, so nobody waits for it
// long, and it is not asked again until it answers.
func (r *Reader) sizeOf(mount string) (Usage, error) {
	if done := r.stuck[mount]; done != nil {
		select {
		case <-done:
			delete(r.stuck, mount)
		default:
			return Usage{}, errors.New("the disk does not answer")
		}
	}
	var u Usage
	var err error
	done := make(chan struct{})
	go func() { defer close(done); u, err = r.usage(r.root, mount) }()
	select {
	case <-done:
		return u, err
	case <-time.After(statTimeout):
		r.stuck[mount] = done
		return Usage{}, errors.New("the disk does not answer")
	}
}

var virtualDisks = regexp.MustCompile(`^(loop|ram|zram|fd|sr|dm-|md\d|nbd)`)

func (r *Reader) diskIO(out *samples) error {
	// Partitions are counted in their disks, and only disks are in /sys/block.
	disks, err := r.block.SysBlockDevices()
	if err != nil {
		return err
	}
	stats, err := r.block.ProcDiskstats()
	if err != nil {
		return err
	}
	const sector = 512
	for _, s := range stats {
		if virtualDisks.MatchString(s.DeviceName) || !slices.Contains(disks, s.DeviceName) {
			continue
		}
		out.add("disk_read_bytes_total", float64(s.ReadSectors)*sector, "device", s.DeviceName)
		out.add("disk_written_bytes_total", float64(s.WriteSectors)*sector, "device", s.DeviceName)
		out.add("disk_io_time_seconds_total", float64(s.IOsTotalTicks)/1000, "device", s.DeviceName)
	}
	return nil
}

// Interfaces of containers and virtual machines: their traffic is counted elsewhere.
var virtualNets = regexp.MustCompile(`^(lo|veth.*|docker.*|br-.*|virbr.*|vnet.*|cali.*|cni.*|flannel.*|cilium.*|lxc.*|kube.*|nodelocaldns|dummy.*|ifb.*|tunl0|sit0|ip6tnl0|gre0|gretap0|erspan0|podman.*)$`)

func (r *Reader) network(out *samples) error {
	devs, err := r.init.NetDev()
	if err != nil {
		return err
	}
	for name, d := range devs {
		if virtualNets.MatchString(name) {
			continue
		}
		out.add("network_receive_bytes_total", float64(d.RxBytes), "device", name)
		out.add("network_transmit_bytes_total", float64(d.TxBytes), "device", name)
		out.add("network_receive_errors_total", float64(d.RxErrors), "device", name)
		out.add("network_transmit_errors_total", float64(d.TxErrors), "device", name)
	}
	// Counters of the kernel are enough here. Reading the list of connections is slow when there are many.
	p, err := r.proc.Proc(1)
	if err != nil {
		return err
	}
	snmp, err := p.Snmp()
	if err != nil {
		return err
	}
	if n := snmp.CurrEstab; n != nil {
		out.add("tcp_connections", *n, "state", "established")
	}
	socks, err := r.init.NetSockstat()
	if err != nil {
		return err
	}
	for _, one := range socks.Protocols {
		if one.Protocol == "TCP" && one.TW != nil {
			out.add("tcp_connections", float64(*one.TW), "state", "time_wait")
		}
	}
	return nil
}

func readLine(path string) string {
	raw, err := os.ReadFile(path) //nolint:gosec // a file of /sys or /etc of the machine
	if err != nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(string(raw)), "\x00")
}

// packageSensor is the name of the sensor that the page of a host shows.
const packageSensor = "package"

var cpuSensors = regexp.MustCompile(`(?i)^(coretemp package id \d+|k10temp (tctl|tdie)|zenpower (tctl|tdie)|x86_pkg_temp|cpu[-_]?thermal.*|cpu\d*-thermal|soc[-_]thermal|cpu_thermal temp1)$`)

func (r *Reader) temperature(out *samples) error {
	found := map[string]float64{}
	add := func(name, raw string) {
		milli, err := strconv.ParseFloat(raw, 64)
		celsius := milli / 1000
		if err != nil || celsius <= -50 || celsius >= 200 { // a sensor that is not connected
			return
		}
		if cpuSensors.MatchString(name) {
			name = packageSensor
		}
		if old, ok := found[name]; !ok || celsius > old {
			found[name] = celsius
		}
	}
	inputs, _ := filepath.Glob(r.path("sys/class/hwmon/hwmon*/temp*_input")) // the pattern is right
	for _, in := range inputs {
		chip, base := readLine(filepath.Join(filepath.Dir(in), "name")), strings.TrimSuffix(in, "_input")
		label := readLine(base + "_label")
		if label == "" {
			label = filepath.Base(base)
		}
		add(chip+" "+label, readLine(in))
	}
	zones, _ := filepath.Glob(r.path("sys/class/thermal/thermal_zone*/temp"))
	for _, in := range zones {
		add(readLine(filepath.Join(filepath.Dir(in), "type")), readLine(in))
	}
	for name, v := range found {
		out.add("temperature_celsius", v, "sensor", name)
	}
	return nil // most virtual machines have no sensors
}
