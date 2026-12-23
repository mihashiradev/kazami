package smart

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/agent/wire"
)

func TestNVMe(t *testing.T) {
	page := make([]byte, sector)
	binary.LittleEndian.PutUint16(page[1:], 273+41)
	page[5] = 103
	binary.LittleEndian.PutUint64(page[128:], 1000)
	binary.LittleEndian.PutUint64(page[160:], 7)
	want := Disk{Kind: "nvme", Known: true, Values: map[string]float64{"temperature_celsius": 41, "wear_percent": 103, "power_on_seconds": 3_600_000, "errors media": 7}}
	require.Equal(t, want, parseNVMe(page))
	page[0] = 1 << 1
	require.False(t, parseNVMe(page).Failing, "a hot disk is not a broken one")
	page[0] = 1 << 3
	require.True(t, parseNVMe(page).Failing, "it is read-only")
}

// attributes makes a page of SMART: id, flags, value, raw.
func attributes(list ...[4]uint64) []byte {
	page := make([]byte, sector)
	for i, a := range list {
		at := page[2+i*12:]
		at[0], at[1], at[3] = byte(a[0]), byte(a[1]), byte(a[2])
		for k := range 6 {
			at[5+k] = byte(a[3] >> (8 * k))
		}
	}
	return page
}

func identify(model string, words map[int]uint16) []byte {
	page := make([]byte, sector)
	text := []byte(model + "                                        ")[:40]
	for i := 0; i < len(text); i += 2 {
		page[54+i], page[55+i] = text[i+1], text[i]
	}
	for n, v := range words {
		binary.LittleEndian.PutUint16(page[n*2:], v)
	}
	return page
}

func TestSATA(t *testing.T) {
	id := parseIdentity(identify("WDC WD40EFRX-68N32N0", map[int]uint16{82: 1, 85: 1, 217: 5400}))
	require.Equal(t, identity{model: "WDC WD40EFRX-68N32N0", smart: true}, id)
	require.False(t, parseIdentity(identify("X", map[int]uint16{82: 1})).smart, "it is turned off")
	page := attributes([4]uint64{5, 3, 200, 1<<32 | 12}, [4]uint64{9, 2, 60, 7<<40 | 30000}, [4]uint64{194, 2, 110, 45<<32 | 20<<16 | 38}, [4]uint64{197, 2, 200, 8}, [4]uint64{198, 0, 200, 0}, [4]uint64{177, 0, 50, 0})
	require.Equal(t, Disk{Model: id.model, Kind: "hdd", Values: map[string]float64{
		"errors reallocated": 12, "errors pending": 8, "errors uncorrectable": 0, "power_on_seconds": 30000 * 3600, "temperature_celsius": 38,
	}}, parseATA(id, page), "makers keep other numbers in the high bytes")

	ssd := parseIdentity(identify("Samsung SSD 870", map[int]uint16{82: 1, 85: 1, 84: 1<<14 | 1<<5, 217: 1}))
	require.True(t, ssd.ssd && ssd.statistics)
	require.Equal(t, map[string]float64{"wear_percent": 7, "temperature_celsius": 31}, parseATA(ssd, attributes([4]uint64{177, 0x13, 93, 120}, [4]uint64{190, 0x32, 69, 31})).Values)

	limits := attributes([4]uint64{5, 10}, [4]uint64{197, 0}, [4]uint64{9, 60})
	require.False(t, failed(page, limits), "old age is not a failure")
	require.True(t, failed(attributes([4]uint64{5, 1, 10, 900}), limits))

	stats := make([]byte, sector)
	stats[2], stats[8], stats[15] = 7, 12, 0xc0
	wear, ok := parseWear(stats)
	require.True(t, ok)
	require.Equal(t, 12.0, wear)
	stats[15] = 0x80
	_, ok = parseWear(stats)
	require.False(t, ok, "the disk says that the number is not valid")
}

func TestSense(t *testing.T) {
	long := make([]byte, 22)
	long[0], long[7], long[8], long[9] = 0x72, 14, 0x09, 0x0c
	long[13], long[17], long[19] = 0xff, 0xf4, 0x2c
	r, ok := parseSense(long)
	require.True(t, ok)
	require.Equal(t, registers{0xff, 0xf4, 0x2c}, r)
	failing, known := r.verdict()
	require.True(t, failing && known)

	short := make([]byte, 18)
	short[0], short[6], short[10], short[11], short[13] = 0x70, 0xff, 0x4f, 0xc2, 0x1d
	r, ok = parseSense(short)
	require.True(t, ok)
	failing, known = r.verdict()
	require.True(t, !failing && known)

	for _, b := range [][]byte{nil, make([]byte, 18), long[:10], {0x72, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0}} {
		_, ok = parseSense(b)
		require.False(t, ok)
	}
	_, known = registers{}.verdict()
	require.False(t, known, "an adapter that loses the answer is not a broken disk")
}

func names(list []wire.Sample) map[string]float64 {
	out := map[string]float64{}
	for _, s := range list {
		name := s.Name
		for _, l := range s.Labels {
			name += " " + l.Value
		}
		out[name] = s.Value
	}
	return out
}

func TestRounds(t *testing.T) {
	root := t.TempDir()
	for name, size := range map[string]string{"sda": "9", "sdb": "9", "sdc": "0", "nvme0n1": "9", "nvme0n2": "9", "loop0": "9", "vda": "9", "md0": "9"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, "sys/block", name), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, "sys/block", name, "size"), []byte(size+"\n"), 0o644))
	}
	c := New(root, slog.New(slog.DiscardHandler))
	errs := map[string]error{"sdb": errSilent}
	var asked []string
	c.ask = func(_, name string) (Disk, error) {
		asked = append(asked, name)
		return Disk{Kind: "hdd", Model: "M", Known: name == "sda", Failing: true, Values: map[string]float64{"temperature_celsius": 40, "errors pending": 3}}, errs[name]
	}
	require.Empty(t, c.Samples())
	c.round()
	require.Equal(t, []string{"nvme0n1", "sda", "sdb"}, asked)
	require.Empty(t, c.Problem())
	require.Equal(t, map[string]float64{
		"host_disk_info sda M  hdd": 1, "host_storage_health sda disk": 0, "host_disk_temperature_celsius sda": 40, "host_disk_errors sda pending": 3,
		"host_disk_info nvme0n1 M  hdd": 1, "host_disk_temperature_celsius nvme0n1": 40, "host_disk_errors nvme0n1 pending": 3,
	}, names(c.Samples()))

	errs["sda"], errs["nvme0n1"] = errAsleep, &fs.PathError{Op: "open", Err: fs.ErrPermission}
	c.round()
	require.Equal(t, map[string]float64{"host_disk_info sda M  hdd": 1, "host_storage_health sda disk": 0, "host_disk_errors sda pending": 3}, names(c.Samples()), "a disk that sleeps keeps its health")
	require.Contains(t, c.Problem(), "no right to ask 1 of 3 disks")

	errs["sda"], errs["nvme0n1"] = errors.New("I/O error"), nil
	c.round()
	require.Equal(t, "sda: I/O error", c.Problem())
	require.NoError(t, os.RemoveAll(filepath.Join(root, "sys/block/sda")))
	c.round()
	require.Empty(t, c.Problem())
	require.NotContains(t, names(c.Samples()), "host_disk_info sda M  hdd")
}

func TestMeta(t *testing.T) {
	for _, m := range Meta {
		require.NotEmpty(t, m.Help)
	}
}
