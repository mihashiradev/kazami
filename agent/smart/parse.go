package smart

import (
	"encoding/binary"
	"strings"
)

const (
	sector = 512
	hour   = 3600
)

// ——— NVMe: the page "SMART / Health Information" ———

// nvmeWarnings are the bits that mean a failure: little spare space, errors, read-only, no memory
// protection. The missing bit is the temperature: it is shown apart.
const nvmeWarnings = 1<<0 | 1<<2 | 1<<3 | 1<<4

func parseNVMe(page []byte) Disk {
	low := func(at int) float64 { return float64(binary.LittleEndian.Uint64(page[at:])) } // the high half of 16 bytes is always empty
	d := Disk{Kind: "nvme", Known: true, Failing: page[0]&nvmeWarnings != 0, Values: map[string]float64{
		"wear_percent": float64(page[5]), "power_on_seconds": low(128) * hour, "errors media": low(160),
	}}
	if kelvin := binary.LittleEndian.Uint16(page[1:]); kelvin > 0 {
		d.Values["temperature_celsius"] = float64(kelvin) - 273
	}
	return d
}

// ——— SATA: IDENTIFY DEVICE and SMART READ DATA ———

type identity struct {
	model, serial string
	ssd           bool
	smart         bool // has SMART, and it is on
	statistics    bool // has the log of statistics
}

func parseIdentity(page []byte) identity {
	word := func(n int) uint16 { return binary.LittleEndian.Uint16(page[n*2:]) }
	text := func(from, to int) string {
		b := make([]byte, 0, (to-from+1)*2)
		for i := from; i <= to; i++ { // letters of each pair are swapped
			b = append(b, page[i*2+1], page[i*2])
		}
		return strings.TrimSpace(strings.Trim(string(b), "\x00"))
	}
	return identity{
		model: text(27, 46), serial: text(10, 19), ssd: word(217) == 1,
		smart: word(82)&1 != 0 && word(85)&1 != 0,
		// General purpose logging, and words 84 and 87 are filled in.
		statistics: word(84)&(1<<5) != 0 && word(84)>>14 == 1,
	}
}

type attribute struct {
	value uint8 // from 253 at best down to 1
	raw   uint64
}

// Attributes that mean the same for all makers.
const (
	attrReallocated   = 5
	attrPowerOn       = 9
	attrAirflow       = 190
	attrTemperature   = 194
	attrPending       = 197
	attrUncorrectable = 198
)

// wearAttributes show in their value how many percent of the life are left.
var wearAttributes = []uint8{
	177, // Samsung: Wear_Leveling_Count
	202, // Crucial, Micron: Percent_Lifetime_Remain
	233, // Intel: Media_Wearout_Indicator
}

func parseAttributes(page []byte) map[uint8]attribute {
	out := map[uint8]attribute{}
	for i := range 30 {
		a := page[2+i*12:]
		if a[0] == 0 {
			continue
		}
		raw := uint64(0)
		for k := range 6 {
			raw |= uint64(a[5+k]) << (8 * k)
		}
		out[a[0]] = attribute{value: a[3], raw: raw}
	}
	return out
}

// failed compares attributes with the thresholds of the disk: those that foretell a failure must
// stay above.
func failed(data, thresholds []byte) bool {
	limits := map[uint8]uint8{}
	for i := range 30 {
		limits[thresholds[2+i*12]] = thresholds[3+i*12]
	}
	for i := range 30 {
		a := data[2+i*12:]
		if limit := limits[a[0]]; a[0] != 0 && a[1]&1 != 0 && limit > 0 && a[3] <= limit {
			return true
		}
	}
	return false
}

func parseATA(id identity, page []byte) Disk {
	d := Disk{Model: id.model, Serial: id.serial, Kind: "hdd", Values: map[string]float64{}}
	if id.ssd {
		d.Kind = "ssd"
	}
	attrs := parseAttributes(page)
	put := func(name string, id uint8, mask uint64, scale float64) {
		if a, ok := attrs[id]; ok {
			d.Values[name] = float64(a.raw&mask) * scale
		}
	}
	// Makers keep other numbers in the high bytes. The masks are the ones of smartctl.
	put("errors reallocated", attrReallocated, 1<<16-1, 1)
	put("errors pending", attrPending, 1<<48-1, 1)
	put("errors uncorrectable", attrUncorrectable, 1<<48-1, 1)
	put("power_on_seconds", attrPowerOn, 1<<24-1, hour)
	for _, id := range []uint8{attrAirflow, attrTemperature} { // the second one is better
		if a, ok := attrs[id]; ok {
			if c := a.raw & 0xff; c > 0 && c < 128 {
				d.Values["temperature_celsius"] = float64(c)
			}
		}
	}
	if id.ssd {
		for _, w := range wearAttributes {
			if a, ok := attrs[w]; ok && a.value <= 100 {
				d.Values["wear_percent"] = float64(100 - a.value)
				break
			}
		}
	}
	return d
}

// parseWear reads the page of statistics about SSD, which has one meaning for all makers.
func parseWear(page []byte) (float64, bool) {
	const pageSSD, supported, valid = 7, 1 << 7, 1 << 6
	if page[2] != pageSSD || page[15]&supported == 0 || page[15]&valid == 0 {
		return 0, false
	}
	return float64(page[8]), true
}

// registers of a disk after a command.
type registers struct{ count, mid, high uint8 }

// parseSense finds the registers in the answer of the kernel: in the new format or in the old one.
func parseSense(b []byte) (registers, bool) {
	if len(b) < 14 {
		return registers{}, false
	}
	switch b[0] & 0x7f {
	case 0x72, 0x73:
		if b[8] == 0x09 && len(b) >= 22 {
			return registers{count: b[13], mid: b[17], high: b[19]}, true
		}
	case 0x70, 0x71:
		// "ATA pass through information available"
		if b[12] == 0 && b[13] == 0x1d {
			return registers{count: b[6], mid: b[10], high: b[11]}, true
		}
	}
	return registers{}, false
}

// verdict is what a disk answers to "are you well?" in its registers.
func (r registers) verdict() (failing, known bool) {
	switch {
	case r.mid == 0x4f && r.high == 0xc2:
		return false, true
	case r.mid == 0xf4 && r.high == 0x2c:
		return true, true
	}
	return false, false
}
