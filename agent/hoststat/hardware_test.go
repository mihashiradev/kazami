package hoststat

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// only keeps the metrics with these beginnings, without "host_".
func only(t *testing.T, r *Reader, names ...string) map[string]float64 {
	t.Helper()
	list, err := r.Collect()
	require.NoError(t, err)
	out := map[string]float64{}
	for name, v := range byName(list) {
		name = strings.TrimPrefix(name, "host_")
		for _, n := range names {
			if strings.HasPrefix(name, n) {
				out[name] = v
			}
		}
	}
	return out
}

func TestRAID(t *testing.T) {
	r := machine(t, map[string]string{
		"sys/block/md0/md/level": "raid1\n", "sys/block/md0/md/array_state": "clean\n", "sys/block/md0/md/degraded": "0\n", "sys/block/md0/md/sync_completed": "none\n",
		"sys/block/md1/md/level": "raid5\n", "sys/block/md1/md/array_state": "active\n", "sys/block/md1/md/degraded": "1\n", "sys/block/md1/md/sync_completed": "250 / 1000\n",
		"sys/block/md2/md/level": "raid0\n", "sys/block/md2/md/array_state": "broken\n", "sys/block/md2/md/sync_completed": "delayed\n",
		"sys/block/md127/md/level": "container\n", "sys/block/md127/md/array_state": "inactive\n",
	})
	require.Equal(t, map[string]float64{
		"storage_health device=md0 kind=raid": 1, "raid_missing_disks device=md0 level=raid1": 0,
		"storage_health device=md1 kind=raid": 0.5, "raid_missing_disks device=md1 level=raid5": 1, "raid_sync_percent device=md1": 25,
		"storage_health device=md2 kind=raid": 0, "raid_missing_disks device=md2 level=raid0": 0,
	}, only(t, r, "storage", "raid"))
}

const datasets = `1 0 8:1 / / rw - ext4 /dev/sda1 rw
2 1 0:40 / /tank rw - zfs tank rw
3 1 0:41 / /tank/photos rw - zfs tank/photos rw
4 1 0:42 / /var/lib/docker/zfs/graph/abc rw - zfs tank/docker/abc rw
`

func TestZFS(t *testing.T) {
	// The answer of a real pool: a mirror where one disk was overwritten and then scrubbed.
	raw, err := os.ReadFile("testdata/zfs-pool.bin")
	require.NoError(t, err)
	files := map[string]string{
		"proc/1/mountinfo": datasets, "proc/spl/kstat/zfs/tank/state": "ONLINE\n", "proc/spl/kstat/zfs/cold/state": "DEGRADED\n", "proc/spl/kstat/zfs/lost/state": "SUSPENDED\n",
		"proc/spl/kstat/zfs/arcstats": "13 1 0x01 147 39984 1 2\nname                            type data\nhits                            4    12\nc_min                           4    50000000\nsize                            4    250000000\n",
	}
	r := machine(t, files)
	r.pool = func(_, _ string) ([]byte, error) { return nil, os.ErrPermission }
	got := only(t, r, "storage", "disk_usage", "zfs", "memory_used", "memory_apps", "memory_total")
	require.Equal(t, 1.0, got["storage_health device=tank kind=zfs"])
	require.Equal(t, 0.5, got["storage_health device=cold kind=zfs"])
	require.Equal(t, 0.0, got["storage_health device=lost kind=zfs"])
	require.Equal(t, 2.5e8, got["zfs_cache_bytes"])
	require.Contains(t, got, "disk_usage_percent mount=/tank/photos device=tank/photos fstype=zfs", "without the pool, at least its parts")
	require.NotContains(t, got, "disk_usage_percent mount=/var/lib/docker/zfs/graph/abc device=tank/docker/abc fstype=zfs")

	delete(files, "proc/spl/kstat/zfs/arcstats")
	plain := only(t, machine(t, files), "memory_used", "memory_apps")
	require.InDelta(t, 2e8, plain["memory_used_bytes"]-got["memory_used_bytes"], 1, "the cache is not used memory, all but its minimum")
	require.InDelta(t, 2.5e8, plain["memory_apps_bytes"]-got["memory_apps_bytes"], 1)

	r.pool = func(device, name string) ([]byte, error) {
		require.Equal(t, r.path("dev/zfs"), device)
		if name == "tank" {
			return raw, nil
		}
		return nil, errors.New("no")
	}
	require.Equal(t, map[string]float64{
		"disk_total_bytes mount=/tank device=tank fstype=zfs": 503316480, "disk_used_bytes mount=/tank device=tank fstype=zfs": 63304704,
		"disk_errors device=tank kind=read": 0, "disk_errors device=tank kind=write": 0, "disk_errors device=tank kind=checksum": 348,
	}, only(t, r, "disk_errors", "disk_total_bytes mount=/tank", "disk_used_bytes mount=/tank"))
	require.InDelta(t, 12.58, only(t, r, "disk_usage_percent mount=/tank")["disk_usage_percent mount=/tank device=tank fstype=zfs"], 0.01, "as zpool list shows it")
}

func FuzzDecodeNV(f *testing.F) {
	raw, err := os.ReadFile("testdata/zfs-pool.bin")
	require.NoError(f, err)
	f.Add(raw)
	f.Add(raw[:100])
	f.Fuzz(func(_ *testing.T, b []byte) { _, _ = parsePool("tank", b) })
}

func TestFansAndBattery(t *testing.T) {
	r := machine(t, map[string]string{
		"sys/class/hwmon/hwmon3/name": "nct6798\n", "sys/class/hwmon/hwmon3/fan1_input": "1240\n", "sys/class/hwmon/hwmon3/fan2_input": "0\n",
		"sys/class/hwmon/hwmon3/fan7_input": "800\n", "sys/class/hwmon/hwmon3/fan7_label": "CPU fan\n",
		"sys/class/power_supply/AC/type": "Mains\n", "sys/class/power_supply/BAT0/type": "Battery\n", "sys/class/power_supply/BAT0/capacity": "81\n", "sys/class/power_supply/BAT0/status": "Discharging\n",
		"sys/class/power_supply/mouse/type": "Battery\n", "sys/class/power_supply/mouse/scope": "Device\n", "sys/class/power_supply/mouse/capacity": "5\n",
	})
	require.Equal(t, map[string]float64{
		"fan_rpm sensor=nct6798 fan1": 1240, "fan_rpm sensor=nct6798 CPU fan": 800, "battery_percent battery=BAT0": 81, "battery_discharging battery=BAT0": 1,
	}, only(t, r, "fan", "battery"), "a connector without a fan is not a stopped fan")
	require.NoError(t, os.WriteFile(r.path("sys/class/hwmon/hwmon3/fan1_input"), []byte("0\n"), 0o644))
	require.Equal(t, 0.0, only(t, r, "fan")["fan_rpm sensor=nct6798 fan1"], "and this one has stopped")
}

const pciIDs = "# list\n1002  Advanced Micro Devices, Inc. [AMD/ATI]\n\t7550  Navi 48 [Radeon RX 9070/9070 XT/9070 GRE]\n\t\t1002 1234  A board\n8086  Intel Corporation\n\t56a0  DG2 [Arc A770]\n\ta780  Raptor Lake-S GT1\n"

func TestGraphicsCards(t *testing.T) {
	r := machine(t, map[string]string{
		"usr/share/misc/pci.ids":                      pciIDs,
		"sys/class/drm/card0/device/vendor":           "0x8086\n",
		"sys/class/drm/card0/device/device":           "0xa780\n",
		"sys/class/drm/card0/device/uevent":           "DRIVER=i915\nPCI_SLOT_NAME=0000:00:02.0\n",
		"sys/class/drm/card0/gt/gt0/rc6_residency_ms": "1000\n",
		"sys/class/drm/card1/device/vendor":           "0x1002\n", "sys/class/drm/card1/device/device": "0x7550\n", "sys/class/drm/card1/device/uevent": "DRIVER=amdgpu\nPCI_SLOT_NAME=0000:03:00.0\n",
		"sys/class/drm/card1/device/gpu_busy_percent": "37\n", "sys/class/drm/card1/device/mem_info_vram_used": "2147483648\n", "sys/class/drm/card1/device/mem_info_vram_total": "17179869184\n",
		"sys/class/drm/card1/device/hwmon/hwmon5/temp1_input": "54000\n", "sys/class/drm/card1/device/hwmon/hwmon5/power1_average": "98000000\n",
		"sys/class/drm/card1-DP-1/device/vendor": "0x1002\n",
		"sys/class/drm/card2/device/vendor":      "0x1002\n", "sys/class/drm/card2/device/device": "0x7550\n", "sys/class/drm/card2/device/uevent": "DRIVER=amdgpu\nPCI_SLOT_NAME=0000:0A:00.0\n",
		"sys/class/drm/card2/device/power/runtime_status": "suspended\n", "sys/class/drm/card2/device/gpu_busy_percent": "99\n",
		"sys/class/drm/card3/device/vendor": "0x1a03\n",
	})
	now := time.Now()
	r.now = func() time.Time { return now }
	const first, second = "gpu=Radeon RX 9070/9070 XT/9070 GRE 03:00.0", "gpu=Radeon RX 9070/9070 XT/9070 GRE 0a:00.0"
	amds := map[string]float64{
		"gpu_usage_percent " + first: 37, "gpu_memory_used_bytes " + first: 2 << 30, "gpu_memory_total_bytes " + first: 16 << 30, "gpu_temperature_celsius " + first: 54, "gpu_power_watts " + first: 98,
		"gpu_usage_percent " + second: 0, // it sleeps, and nobody wakes it up
	}
	require.Equal(t, amds, only(t, r, "gpu"), "the load of Intel is a difference of two readings")

	now = now.Add(10 * time.Second)
	require.NoError(t, os.WriteFile(r.path("sys/class/drm/card0/gt/gt0/rc6_residency_ms"), []byte("8500\n"), 0o644))
	require.InDelta(t, 25, only(t, r, "gpu")["gpu_usage_percent gpu=Raptor Lake-S GT1"], 0.001)
}

func TestIntelXe(t *testing.T) {
	const device = "sys/class/drm/card0/device/"
	files := map[string]string{
		device + "vendor": "0x8086\n", device + "device": "0x56a0\n", device + "uevent": "PCI_SLOT_NAME=0000:03:00.0\n",
		device + "tile0/gt0/gtidle/idle_residency_ms": "0\n", device + "tile0/gt1/gtidle/idle_residency_ms": "0\n",
		device + "hwmon/hwmon2/energy1_input": "5000000\n", device + "hwmon/hwmon2/temp2_input": "47000\n",
	}
	r := machine(t, files)
	now := time.Now()
	r.now = func() time.Time { return now }
	require.Equal(t, map[string]float64{"gpu_temperature_celsius gpu=Intel 56a0": 47}, only(t, r, "gpu"))
	now = now.Add(10 * time.Second)
	for name, text := range map[string]string{"tile0/gt0/gtidle/idle_residency_ms": "10000", "tile0/gt1/gtidle/idle_residency_ms": "4000", "hwmon/hwmon2/energy1_input": "305000000"} {
		require.NoError(t, os.WriteFile(r.path(device+name), []byte(text), 0o644))
	}
	require.Equal(t, map[string]float64{
		"gpu_temperature_celsius gpu=Intel 56a0": 47, "gpu_usage_percent gpu=Intel 56a0": 60, "gpu_power_watts gpu=Intel 56a0": 30,
	}, only(t, r, "gpu"), "the busiest part counts")
}

func TestNVIDIA(t *testing.T) {
	r := machine(t, map[string]string{"proc/driver/nvidia/version": "NVRM version", "sys/bus/pci/drivers/nvidia/0000-01-00.0/power/runtime_status": "active\n"})
	asked := make(chan string, 9)
	answer := "00000000:01:00.0, NVIDIA RTX 4000 SFF Ada Generation, 35, 1024, 20475, 51, 38.25\n00000000:02:00.0, Tesla P4, [N/A], 0, 7680, 40, [Not Supported]\n"
	var fail error
	r.smi.run = func(_ context.Context, args ...string) ([]byte, error) {
		asked <- strings.Join(args, " ")
		return []byte(answer), fail
	}
	collect := func() (map[string]float64, error) {
		t.Helper()
		list, err := r.Collect()
		require.Eventually(t, func() bool { return !r.smi.busy.Load() }, 5*time.Second, time.Millisecond)
		out := map[string]float64{}
		for name, v := range byName(list) {
			if strings.HasPrefix(name, "host_gpu_") {
				out[strings.TrimPrefix(name, "host_gpu_")] = v
			}
		}
		return out, err
	}
	got, err := collect()
	require.NoError(t, err)
	require.Empty(t, got, "the answer comes to the next reading: nvidia-smi may be slow")
	require.Equal(t, "--query-gpu=pci.bus_id,name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw --format=csv,noheader,nounits", <-asked)
	got, err = collect()
	require.NoError(t, err)
	const rtx, tesla = " gpu=NVIDIA RTX 4000 SFF Ada Generation", " gpu=Tesla P4"
	require.Equal(t, map[string]float64{
		"usage_percent" + rtx: 35, "memory_used_bytes" + rtx: 1 << 30, "memory_total_bytes" + rtx: 20475 << 20, "temperature_celsius" + rtx: 51, "power_watts" + rtx: 38.25,
		"memory_used_bytes" + tesla: 0, "memory_total_bytes" + tesla: 7680 << 20, "temperature_celsius" + tesla: 40,
	}, got)
	<-asked

	require.NoError(t, os.WriteFile(r.path("sys/bus/pci/drivers/nvidia/0000-01-00.0/power/runtime_status"), []byte("suspended\n"), 0o644))
	got, err = collect()
	require.NoError(t, err)
	require.Equal(t, map[string]float64{"usage_percent" + rtx: 0, "usage_percent" + tesla: 0}, got)
	require.Empty(t, asked, "a card that sleeps is not woken up")

	require.NoError(t, os.WriteFile(r.path("sys/bus/pci/drivers/nvidia/0000-01-00.0/power/runtime_status"), []byte("active\n"), 0o644))
	fail = errors.New("nvidia-smi: exit status 9")
	_, _ = collect()
	_, err = collect()
	require.ErrorContains(t, err, "gpu: nvidia-smi: exit status 9")

	fail = errNoSMI
	_, _ = collect()
	for len(asked) > 0 {
		<-asked
	}
	_, err = collect()
	require.NoError(t, err, "nobody has to watch the card")
	require.Empty(t, asked)

	_, err = parseSMI([]byte("Unable to determine the device handle for GPU"))
	require.Error(t, err)
}
