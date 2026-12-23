package hoststat

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Health of a disk, an array or a pool.
const (
	Healthy  = 1
	Degraded = 0.5 // it works, but has lost a part of its protection
	Broken   = 0
)

// readNumber reads a file of /sys that holds one number.
func readNumber(path string) (float64, bool) {
	v, err := strconv.ParseFloat(readLine(path), 64)
	return v, err == nil
}

var raidLevels = regexp.MustCompile(`^(raid\d+|linear)$`)

// raid reads software arrays of the kernel (mdadm).
func (r *Reader) raid(out *samples) error {
	dirs, _ := filepath.Glob(r.path("sys/block/md*/md")) // the pattern is right
	for _, dir := range dirs {
		level := readLine(filepath.Join(dir, "level"))
		if !raidLevels.MatchString(level) { // a container of arrays is not an array
			continue
		}
		name := filepath.Base(filepath.Dir(dir))
		missing, _ := readNumber(filepath.Join(dir, "degraded")) // raid0 has no such file
		health := float64(Healthy)
		switch state := readLine(filepath.Join(dir, "array_state")); {
		case state == "inactive" || state == "broken":
			health = Broken
		case missing > 0:
			health = Degraded
		}
		out.add("storage_health", health, "device", name, "kind", "raid")
		out.add("raid_missing_disks", missing, "device", name, "level", level)
		done, all, ok := strings.Cut(readLine(filepath.Join(dir, "sync_completed")), " / ")
		if !ok { // nothing goes on
			continue
		}
		a, err1 := strconv.ParseFloat(done, 64)
		b, err2 := strconv.ParseFloat(all, 64)
		if err1 == nil && err2 == nil && b > 0 {
			out.add("raid_sync_percent", a/b*100, "device", name)
		}
	}
	return nil
}

// zfsHealth reads the state of ZFS pools. It is open to everyone, unlike the rest about pools.
func (r *Reader) zfsHealth(out *samples) error {
	files, _ := filepath.Glob(r.path("proc/spl/kstat/zfs/*/state")) // the pattern is right
	for _, file := range files {
		health := float64(Broken)
		switch readLine(file) {
		case "": // the pool is being exported
			continue
		case "ONLINE":
			health = Healthy
		case "DEGRADED":
			health = Degraded
		}
		out.add("storage_health", health, "device", filepath.Base(filepath.Dir(file)), "kind", "zfs")
	}
	return nil
}

// zfsCache is the memory that ZFS uses as a cache of files. The kernel does not count it as
// available, though ZFS gives it back on demand, all but the minimum.
func (r *Reader) zfsCache() (size, spare float64) {
	raw, err := os.ReadFile(r.path("proc/spl/kstat/zfs/arcstats"))
	if err != nil {
		return 0, 0
	}
	least := 0.0
	for line := range strings.Lines(string(raw)) {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		switch f[0] {
		case "size":
			size, _ = strconv.ParseFloat(f[2], 64)
		case "c_min":
			least, _ = strconv.ParseFloat(f[2], 64)
		}
	}
	return size, max(0, size-least)
}

func (r *Reader) fans(out *samples) error {
	inputs, _ := filepath.Glob(r.path("sys/class/hwmon/hwmon*/fan*_input")) // the pattern is right
	seen := map[string]bool{}
	for _, in := range inputs {
		rpm, ok := readNumber(in)
		base := strings.TrimSuffix(in, "_input")
		label := readLine(base + "_label")
		if label == "" {
			label = filepath.Base(base)
		}
		name := strings.TrimSpace(readLine(filepath.Join(filepath.Dir(in), "name")) + " " + label)
		// Boards show all connectors, also the empty ones. A fan that stopped later is still shown.
		if !ok || seen[name] || rpm <= 0 && !r.spun[name] {
			continue
		}
		seen[name], r.spun[name] = true, true
		out.add("fan_rpm", max(0, rpm), "sensor", name)
	}
	return nil
}

func (r *Reader) battery(out *samples) error {
	dirs, _ := filepath.Glob(r.path("sys/class/power_supply/*")) // the pattern is right
	for _, dir := range dirs {
		get := func(name string) string { return readLine(filepath.Join(dir, name)) }
		if get("type") != "Battery" || get("scope") == "Device" { // of a mouse or a keyboard
			continue
		}
		charge, ok := readNumber(filepath.Join(dir, "capacity"))
		if !ok {
			continue
		}
		away := 0.0
		if get("status") == "Discharging" {
			away = 1
		}
		out.add("battery_percent", charge, "battery", filepath.Base(dir))
		out.add("battery_discharging", away, "battery", filepath.Base(dir))
	}
	return nil
}

// Pool is what a ZFS pool says about itself.
type Pool struct {
	Name                  string
	Size, Used            uint64 // of the disks, as "zpool list" shows them
	Read, Write, Checksum uint64 // errors of all disks
}

// add describes a pool as a disk, with the errors of its disks.
func (p Pool) add(out *samples, mount string) {
	labels := []string{"mount", mount, "device", p.Name, "fstype", "zfs"}
	out.add("disk_total_bytes", float64(p.Size), labels...)
	out.add("disk_used_bytes", float64(p.Used), labels...)
	out.add("disk_usage_percent", float64(p.Used)/float64(p.Size)*100, labels...)
	for kind, n := range map[string]uint64{"read": p.Read, "write": p.Write, "checksum": p.Checksum} {
		out.add("disk_errors", float64(n), "device", p.Name, "kind", kind)
	}
}

// parsePool reads the answer of ZFS_IOC_POOL_STATS.
func parsePool(name string, raw []byte) (Pool, error) {
	conf, err := decodeNV(raw)
	if err != nil {
		return Pool{}, err
	}
	tree, _ := conf["vdev_tree"].(nvList)
	stats, _ := tree["vdev_stats"].([]uint64)
	if len(stats) <= vdevChecksum || stats[vdevSpace] == 0 {
		return Pool{}, errNV
	}
	p := Pool{Name: name, Size: stats[vdevSpace], Used: stats[vdevUsed]}
	p.errors(tree)
	return p, nil
}

// Places in vdev_stat_t: time, state, reason, used, space, …, errors.
const (
	vdevUsed     = 3
	vdevSpace    = 4
	vdevRead     = 20
	vdevWrite    = 21
	vdevChecksum = 22
)

// errors adds up the errors of disks. A mirror counts the errors of its disks too, so only disks matter.
func (p *Pool) errors(vdev nvList) {
	disks, _ := vdev["children"].([]nvList)
	for _, d := range disks {
		p.errors(d)
	}
	stats, _ := vdev["vdev_stats"].([]uint64)
	if len(disks) > 0 || len(stats) <= vdevChecksum {
		return
	}
	p.Read += stats[vdevRead]
	p.Write += stats[vdevWrite]
	p.Checksum += stats[vdevChecksum]
}

// zfsPools asks ZFS about its pools. It is empty when ZFS is absent or does not answer to the
// agent: a container needs a permission for /dev/zfs.
func (r *Reader) zfsPools() map[string]Pool {
	files, _ := filepath.Glob(r.path("proc/spl/kstat/zfs/*/state")) // the pattern is right
	out := map[string]Pool{}
	for _, file := range files {
		name := filepath.Base(filepath.Dir(file))
		raw, err := r.pool(r.path("dev/zfs"), name)
		if err != nil {
			continue
		}
		if p, err := parsePool(name, raw); err == nil {
			out[name] = p
		}
	}
	return out
}

var errNV = errors.New("ZFS answers in an unknown way")
