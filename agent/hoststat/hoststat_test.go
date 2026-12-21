package hoststat

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/agent/wire"
)

// machine copies a snapshot of a real machine, so that a test may change it.
func machine(t *testing.T, files map[string]string) *Reader {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS("testdata/debian13")))
	for name, text := range files {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
	}
	r, err := New(root)
	require.NoError(t, err)
	r.usage = func(_, _ string) (Usage, error) { return Usage{Total: 100, Used: 45, Available: 45}, nil }
	return r
}

func byName(list []wire.Sample) map[string]float64 {
	out := map[string]float64{}
	for _, s := range list {
		name := s.Name
		for _, l := range s.Labels {
			name += " " + l.Name + "=" + l.Value
		}
		out[name] = s.Value
	}
	return out
}

func TestCollect(t *testing.T) {
	r := machine(t, map[string]string{
		"sys/class/hwmon/hwmon0/name": "coretemp\n", "sys/class/hwmon/hwmon0/temp1_label": "Package id 0\n", "sys/class/hwmon/hwmon0/temp1_input": "51000\n",
		"sys/class/hwmon/hwmon0/temp2_label": "Core 0\n", "sys/class/hwmon/hwmon0/temp2_input": "48500\n",
		"sys/class/hwmon/hwmon1/name": "nvme\n", "sys/class/hwmon/hwmon1/temp1_input": "39850\n",
		"sys/class/hwmon/hwmon2/name": "acpitz\n", "sys/class/hwmon/hwmon2/temp1_input": "-274000\n",
		"sys/class/thermal/thermal_zone0/type": "x86_pkg_temp\n", "sys/class/thermal/thermal_zone0/temp": "52000\n",
	})
	list, err := r.Collect()
	require.NoError(t, err)
	got := byName(list)
	require.NotContains(t, got, "host_cpu_usage_percent", "nothing has changed since the first reading")
	require.InDelta(t, 4.11e9, got["host_memory_total_bytes"], 1e8)
	require.InDelta(t, got["host_memory_used_bytes"]/got["host_memory_total_bytes"]*100, got["host_memory_usage_percent"], 0.001)
	require.Equal(t, 4.0, got["host_cpu_cores"])
	require.Equal(t, 50.0, got["host_disk_usage_percent mount=/ device=vda1 fstype=ext4"], "as df counts")
	require.Contains(t, got, "host_disk_total_bytes mount=/boot/efi device=vda15 fstype=vfat")
	require.Equal(t, 303818.0*512, got["host_disk_read_bytes_total device=vda"])
	require.Contains(t, got, "host_network_receive_bytes_total device=ens3")
	require.Contains(t, got, "host_tcp_connections state=established")
	require.Contains(t, got, "host_tcp_connections state=time_wait")
	require.Equal(t, 52.0, got["host_temperature_celsius sensor=package"], "the hottest one")
	require.Equal(t, 48.5, got["host_temperature_celsius sensor=coretemp Core 0"])
	require.Equal(t, 39.85, got["host_temperature_celsius sensor=nvme temp1"])
	require.Positive(t, got["host_uptime_seconds"])
	require.Positive(t, got["host_boot_time_seconds"])
	for name := range got {
		for _, bad := range []string{"device=lo", "docker", "vda14", "vda1 ", "sr0", "acpitz"} {
			if strings.HasPrefix(name, "host_disk_") && strings.Contains(name, "mount=") && bad == "vda1 " {
				continue
			}
			require.NotContains(t, name, bad)
		}
	}
	known := map[string]bool{}
	for _, m := range Meta {
		known[m.Name] = true
	}
	for _, s := range list {
		require.True(t, known[s.Name], "%s has no description", s.Name)
	}
}

func TestCPUUsage(t *testing.T) {
	r := machine(t, map[string]string{"proc/stat": "cpu  100 0 100 800 0 0 0 0 0 0\ncpu0 100 0 100 800 0 0 0 0 0 0\nbtime 1\n"})
	require.NoError(t, os.WriteFile(r.path("proc/stat"), []byte("cpu  150 0 110 830 10 0 0 0 0 0\ncpu0 150 0 110 830 10 0 0 0 0 0\nbtime 1\n"), 0o644))
	list, err := r.Collect()
	require.NoError(t, err)
	got := byName(list)
	require.InDelta(t, 60, got["host_cpu_usage_percent"], 0.001, "waiting for a disk is not a load")
	require.InDelta(t, 1.5, got["host_cpu_seconds_total mode=user"], 0.001)
}

func TestMounts(t *testing.T) {
	r := machine(t, map[string]string{"proc/1/mountinfo": `1 0 8:1 / / rw - ext4 /dev/sda1 rw
2 1 8:1 /var/lib/docker/volumes/x /var/lib/docker/volumes/y rw - ext4 /dev/sda1 rw
3 1 0:30 / /run rw - tmpfs tmpfs rw
4 1 0:40 / /data/my\040disk rw - zfs tank/data rw
5 1 7:1 / /snap/core/1 ro - squashfs /dev/loop1 ro
6 1 0:50 / /mnt/nas rw - nfs4 nas:/x rw
7 1 0:22 /@home /home rw - btrfs /dev/nvme0n1p2 rw
8 1 0:22 /@ /srv rw - btrfs /dev/nvme0n1p2 rw
`})
	list, err := r.mounts()
	require.NoError(t, err)
	var got []string
	for _, m := range list {
		got = append(got, m.MountPoint)
	}
	require.Equal(t, []string{"/", "/data/my disk", "/srv"}, got)
}

func TestBrokenPartsDoNotStopOthers(t *testing.T) {
	r := machine(t, map[string]string{"proc/meminfo": "", "proc/loadavg": "x"})
	hang := make(chan struct{})
	r.usage = func(_, path string) (Usage, error) {
		if strings.HasSuffix(path, "efi") {
			<-hang
		}
		return Usage{Total: 100, Used: 45, Available: 45}, nil
	}
	list, err := r.Collect()
	require.ErrorContains(t, err, "memory: ")
	require.ErrorContains(t, err, "load: ")
	require.ErrorContains(t, err, "/boot/efi: the disk does not answer")
	require.Contains(t, byName(list), "host_disk_usage_percent mount=/ device=vda1 fstype=ext4")

	started := time.Now()
	_, err = r.Collect()
	require.ErrorContains(t, err, "/boot/efi")
	require.Less(t, time.Since(started), time.Second, "it is not asked again")
	close(hang)
	require.Eventually(t, func() bool { _, err := r.sizeOf("/boot/efi"); return err == nil }, 5*time.Second, 10*time.Millisecond)

	r.usage = func(_, _ string) (Usage, error) { return Usage{}, errors.New("no access") }
	_, err = r.Collect()
	require.ErrorContains(t, err, "/: no access")
}

func TestFacts(t *testing.T) {
	r := machine(t, map[string]string{"etc/hostname": "web-01\n", "etc/machine-id": "abc\n"})
	f := r.Facts()
	require.Contains(t, f.GetOs(), "Debian GNU/Linux 13")
	require.Contains(t, f.GetKernel(), "6.12")
	require.EqualValues(t, 4, f.GetCpuCores())
	require.NotEmpty(t, f.GetCpuModel())
	require.Positive(t, f.GetBootTimeMs())
	require.Equal(t, "web-01", r.Hostname())
	require.Equal(t, "abc", r.MachineID())

	board := machine(t, map[string]string{"proc/cpuinfo": "processor\t: 0\nBogoMIPS\t: 108.00\n\nRevision\t: c03115\nModel\t\t: Raspberry Pi 4 Model B Rev 1.5\n"})
	require.Equal(t, "Raspberry Pi 4 Model B Rev 1.5", board.Facts().GetCpuModel())
	_, err := New(t.TempDir())
	require.ErrorContains(t, err, "not visible")
}
