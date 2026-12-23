package hoststat

import (
	"net"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// Hostname is what the machine calls itself.
func (r *Reader) Hostname() string {
	if name := readLine(r.path("proc/sys/kernel/hostname")); name != "" && r.root != "/" {
		// In a container /proc shows the name of the container unless it shares it with the machine.
		if own := readLine(r.path("etc/hostname")); own != "" {
			return own
		}
		return name
	}
	name, _ := os.Hostname()
	return name
}

// MachineID is the id that the system got when it was installed, empty if there is none.
func (r *Reader) MachineID() string { return readLine(r.path("etc/machine-id")) }

// Facts describes the machine. What is unknown stays empty.
func (r *Reader) Facts() *agentproto.HostFacts {
	f := &agentproto.HostFacts{
		Os: r.osName(), Kernel: readLine(r.path("proc/sys/kernel/osrelease")), Arch: runtime.GOARCH, CpuModel: r.cpuModel(), Ips: r.addresses(),
	}
	if stat, err := r.proc.Stat(); err == nil {
		f.CpuCores, f.BootTimeMs = uint32(len(stat.CPU)), int64(stat.BootTime)*1000 //nolint:gosec // both are small
	}
	if info, err := r.proc.Meminfo(); err == nil && info.MemTotalBytes != nil {
		f.MemoryBytes = *info.MemTotalBytes
	}
	return f
}

func (r *Reader) osName() string {
	for _, path := range []string{"etc/os-release", "usr/lib/os-release"} {
		raw, err := os.ReadFile(r.path(path))
		if err != nil {
			continue
		}
		for line := range strings.Lines(string(raw)) {
			if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				return strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
	}
	return "Linux"
}

func (r *Reader) cpuModel() string {
	raw, err := os.ReadFile(r.path("proc/cpuinfo"))
	if err != nil {
		return ""
	}
	for _, key := range []string{"model name", "Model", "Hardware"} { // the last two are of ARM boards
		for line := range strings.Lines(string(raw)) {
			name, v, ok := strings.Cut(line, ":")
			if ok && strings.TrimSpace(name) == key {
				return strings.TrimSpace(v)
			}
		}
	}
	return readLine(r.path("proc/device-tree/model"))
}

// addresses lists the addresses of real interfaces. It works because the agent shares the network
// of the machine.
func (r *Reader) addresses() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var v4, v6 []string
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || virtualNets.MatchString(i.Name) {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			switch {
			case !ok || !n.IP.IsGlobalUnicast():
			case n.IP.To4() != nil:
				v4 = append(v4, n.IP.String())
			default:
				v6 = append(v6, n.IP.String())
			}
		}
	}
	return slices.Concat(v4, v6)
}

// Meta describes the metrics of this package.
var Meta = []wire.Meta{
	{Name: "host_cpu_usage_percent", Type: wire.Gauge, Help: "CPU load: the share of time when the processors were busy, without waiting for disks"},
	{Name: "host_cpu_seconds_total", Type: wire.Counter, Help: "Time of all processors by mode"},
	{Name: "host_cpu_cores", Type: wire.Gauge, Help: "Number of logical processors"},
	{Name: "host_load1", Type: wire.Gauge, Help: "Average queue of processes in 1 minute"},
	{Name: "host_load5", Type: wire.Gauge, Help: "Average queue of processes in 5 minutes"},
	{Name: "host_load15", Type: wire.Gauge, Help: "Average queue of processes in 15 minutes"},
	{Name: "host_memory_total_bytes", Type: wire.Gauge, Help: "Memory of the machine"},
	{Name: "host_memory_used_bytes", Type: wire.Gauge, Help: "Memory that programs cannot get: all but the available one"},
	{Name: "host_memory_usage_percent", Type: wire.Gauge, Help: "Share of used memory"},
	{Name: "host_memory_cached_bytes", Type: wire.Gauge, Help: "Memory of the file cache, it is freed on demand"},
	{Name: "host_memory_buffers_bytes", Type: wire.Gauge, Help: "Memory of block device buffers"},
	{Name: "host_memory_apps_bytes", Type: wire.Gauge, Help: "Memory of programs and the kernel, without the cache"},
	{Name: "host_swap_total_bytes", Type: wire.Gauge, Help: "Size of swap"},
	{Name: "host_swap_used_bytes", Type: wire.Gauge, Help: "Used swap"},
	{Name: "host_disk_total_bytes", Type: wire.Gauge, Help: "Size of a file system"},
	{Name: "host_disk_used_bytes", Type: wire.Gauge, Help: "Used space of a file system"},
	{Name: "host_disk_usage_percent", Type: wire.Gauge, Help: "Share of used space, as df shows it"},
	{Name: "host_disk_read_bytes_total", Type: wire.Counter, Help: "Bytes read from a disk"},
	{Name: "host_disk_written_bytes_total", Type: wire.Counter, Help: "Bytes written to a disk"},
	{Name: "host_disk_io_time_seconds_total", Type: wire.Counter, Help: "Time when a disk was busy"},
	{Name: "host_network_receive_bytes_total", Type: wire.Counter, Help: "Bytes received by a network interface"},
	{Name: "host_network_transmit_bytes_total", Type: wire.Counter, Help: "Bytes sent by a network interface"},
	{Name: "host_network_receive_errors_total", Type: wire.Counter, Help: "Errors while receiving"},
	{Name: "host_network_transmit_errors_total", Type: wire.Counter, Help: "Errors while sending"},
	{Name: "host_tcp_connections", Type: wire.Gauge, Help: "TCP connections by state"},
	{Name: "host_processes", Type: wire.Gauge, Help: "Processes that run or wait for a disk"},
	{Name: "host_temperature_celsius", Type: wire.Gauge, Help: "Temperature by sensor, package is the processor"},
	{Name: "host_storage_health", Type: wire.Gauge, Help: "Health of a disk, a RAID array or a ZFS pool: 1 is fine, 0.5 works without a part of its protection, 0 has failed"},
	{Name: "host_disk_errors", Type: wire.Gauge, Help: "Errors that a disk or a ZFS pool counts, by kind"},
	{Name: "host_raid_missing_disks", Type: wire.Gauge, Help: "Disks that a RAID array lacks"},
	{Name: "host_raid_sync_percent", Type: wire.Gauge, Help: "How much of a RAID array is rebuilt or checked, only while it goes on"},
	{Name: "host_zfs_cache_bytes", Type: wire.Gauge, Help: "Memory of the ZFS cache (ARC), most of it is freed on demand"},
	{Name: "host_fan_rpm", Type: wire.Gauge, Help: "Speed of a fan"},
	{Name: "host_battery_percent", Type: wire.Gauge, Help: "Charge of a battery"},
	{Name: "host_battery_discharging", Type: wire.Gauge, Help: "1 when the machine works from the battery"},
	{Name: "host_gpu_usage_percent", Type: wire.Gauge, Help: "Load of a graphics card"},
	{Name: "host_gpu_memory_used_bytes", Type: wire.Gauge, Help: "Used memory of a graphics card"},
	{Name: "host_gpu_memory_total_bytes", Type: wire.Gauge, Help: "Memory of a graphics card"},
	{Name: "host_gpu_temperature_celsius", Type: wire.Gauge, Help: "Temperature of a graphics card"},
	{Name: "host_gpu_power_watts", Type: wire.Gauge, Help: "Power that a graphics card uses"},
	{Name: "host_uptime_seconds", Type: wire.Gauge, Help: "Time since the start of the machine"},
	{Name: "host_boot_time_seconds", Type: wire.Gauge, Help: "When the machine was started"},
}
