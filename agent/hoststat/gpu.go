package hoststat

import (
	"cmp"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Vendors of PCI devices.
const (
	amd    = "0x1002"
	intel  = "0x8086"
	nvidia = "0x10de"
)

// card is a graphics card at one moment. What is unknown is not in values.
type card struct {
	name, bus string
	values    map[string]float64 // names of metrics after host_gpu_
}

// meter remembers a counter to find how fast it grows.
type meter struct {
	at    time.Time
	value float64
}

// growth is how much a counter grows in a second.
func (r *Reader) growth(key string, value float64) (float64, bool) {
	now := r.now()
	last, ok := r.meters[key]
	r.meters[key] = meter{now, value}
	passed := now.Sub(last.at).Seconds()
	if !ok || passed <= 0 || value < last.value {
		return 0, false
	}
	return (value - last.value) / passed, true
}

var cardDir = regexp.MustCompile(`card\d+$`)

func (r *Reader) gpus(out *samples) error {
	var list []card
	dirs, _ := filepath.Glob(r.path("sys/class/drm/card*")) // the pattern is right
	for _, dir := range dirs {
		if !cardDir.MatchString(dir) { // card0-HDMI-A-1 is a monitor
			continue
		}
		device := filepath.Join(dir, "device")
		vendor := readLine(filepath.Join(device, "vendor"))
		if vendor != amd && vendor != intel {
			continue
		}
		c := card{name: r.cardName(device, vendor), bus: busOf(device), values: map[string]float64{}}
		// A card that sleeps would wake up from a question.
		switch asleep := readLine(filepath.Join(device, "power/runtime_status")) == "suspended"; {
		case asleep:
			c.values["usage_percent"] = 0
		case vendor == amd:
			readAMD(device, c.values)
		default:
			r.readIntel(dir, c.bus, c.values)
		}
		if len(c.values) > 0 {
			list = append(list, c)
		}
	}
	more, err := r.nvidia()
	list = append(list, more...)
	slices.SortFunc(list, func(a, b card) int { return cmp.Compare(a.bus, b.bus) })
	same := map[string]int{}
	for _, c := range list {
		same[c.name]++
	}
	for _, c := range list {
		name := c.name
		if same[name] > 1 {
			name += " " + strings.TrimPrefix(c.bus, "0000:")
		}
		for what, v := range c.values {
			out.add("gpu_"+what, v, "gpu", name)
		}
	}
	return err
}

// busOf is the address of a card, it stays the same after a restart, unlike its number.
func busOf(device string) string {
	raw, _ := os.ReadFile(filepath.Join(device, "uevent")) //nolint:gosec // a file of /sys
	for line := range strings.Lines(string(raw)) {
		if v, ok := strings.CutPrefix(line, "PCI_SLOT_NAME="); ok {
			return strings.ToLower(strings.TrimSpace(v))
		}
	}
	return ""
}

func readAMD(device string, to map[string]float64) {
	put := func(name, file string, scale float64) bool {
		v, ok := readNumber(filepath.Join(device, file))
		if ok {
			to[name] = v * scale
		}
		return ok
	}
	if !put("usage_percent", "gpu_busy_percent", 1) {
		return // too old, or not a graphics card
	}
	put("memory_used_bytes", "mem_info_vram_used", 1)
	put("memory_total_bytes", "mem_info_vram_total", 1)
	readSensors(device, to)
}

// readSensors reads the temperature in thousandths of a degree and the power in millionths of a watt.
func readSensors(device string, to map[string]float64) {
	first := func(name, pattern string, scale float64) {
		files, _ := filepath.Glob(filepath.Join(device, "hwmon/hwmon*", pattern)) // the patterns are right
		for _, f := range files {
			if v, ok := readNumber(f); ok {
				to[name] = v / scale
				return
			}
		}
	}
	first("temperature_celsius", "temp*_input", 1e3)
	first("power_watts", "power1_input", 1e6)
	first("power_watts", "power1_average", 1e6)
}

// readIntel counts the time when no part of the card slept: Intel shows the exact load only to
// those who may trace the whole machine.
func (r *Reader) readIntel(dir, bus string, to map[string]float64) {
	for _, pattern := range []string{"gt/gt*/rc6_residency_ms", "device/tile*/gt*/gtidle/idle_residency_ms", "power/rc6_residency_ms"} {
		files, _ := filepath.Glob(filepath.Join(dir, pattern)) // the patterns are right
		for _, f := range files {
			ms, ok := readNumber(f)
			if !ok {
				continue
			}
			if slept, ok := r.growth(f, ms/1000); ok {
				to["usage_percent"] = max(to["usage_percent"], min(100, max(0, 100-slept*100)))
			}
		}
		if len(files) > 0 {
			break
		}
	}
	device := filepath.Join(dir, "device")
	readSensors(device, to)
	files, _ := filepath.Glob(filepath.Join(device, "hwmon/hwmon*/energy*_input")) // the pattern is right
	if len(files) == 0 {
		return
	}
	if joules, ok := readNumber(files[0]); ok {
		if watts, ok := r.growth("energy "+bus, joules/1e6); ok {
			to["power_watts"] = watts
		}
	}
}

// cardName is what people call a card.
func (r *Reader) cardName(device, vendor string) string {
	if name := readLine(filepath.Join(device, "product_name")); name != "" {
		return name
	}
	id := readLine(filepath.Join(device, "device"))
	key := vendor + id
	if name, ok := r.names[key]; ok {
		return name
	}
	name := r.pciName(strings.TrimPrefix(vendor, "0x"), strings.TrimPrefix(id, "0x"))
	if name == "" {
		name = map[string]string{amd: "AMD ", intel: "Intel "}[vendor] + strings.TrimPrefix(id, "0x")
	}
	r.names[key] = name
	return name
}

// pciName looks into the list of devices that most systems have.
func (r *Reader) pciName(vendor, device string) string {
	for _, path := range []string{"usr/share/misc/pci.ids", "usr/share/hwdata/pci.ids"} {
		raw, err := os.ReadFile(r.path(path))
		if err != nil {
			continue
		}
		_, own, ok := strings.Cut(string(raw), "\n"+vendor+"  ")
		if !ok {
			continue
		}
		for line := range strings.Lines(own[strings.IndexByte(own, '\n')+1:]) {
			switch {
			case strings.HasPrefix(line, "#"):
			case !strings.HasPrefix(line, "\t"):
				return "" // the next vendor
			case strings.HasPrefix(line, "\t"+device+"  "):
				name := strings.TrimSpace(line[len(device)+3:])
				// "Navi 48 [Radeon RX 9070/9070 XT/9070 GRE]": people know the second name.
				if from, to := strings.LastIndexByte(name, '['), strings.LastIndexByte(name, ']'); from >= 0 && to > from+1 {
					name = name[from+1 : to]
				}
				return name
			}
		}
	}
	return ""
}

// ——— NVIDIA ———

const (
	nvidiaLimit = 20 * time.Second
	// nvidiaFresh is how old an answer of nvidia-smi may be.
	nvidiaFresh = 2 * time.Minute
)

var nvidiaColumns = []string{"pci.bus_id", "name", "utilization.gpu", "memory.used", "memory.total", "temperature.gpu", "power.draw"}

// smi runs nvidia-smi next to the other collectors: it may think for seconds.
type smi struct {
	busy   atomic.Bool
	answer atomic.Pointer[smiAnswer]
	run    func(ctx context.Context, args ...string) ([]byte, error)
}

type smiAnswer struct {
	at   time.Time
	list []card
	err  error
}

// errNoSMI is not a problem of the machine: perhaps nobody wants to watch the card.
var errNoSMI = errors.New("nvidia-smi is not found")

func runSMI(ctx context.Context, args ...string) ([]byte, error) {
	path, err := exec.LookPath("nvidia-smi")
	if err != nil {
		return nil, errNoSMI
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // the arguments are constant
	cmd.WaitDelay = time.Second
	raw, err := cmd.Output()
	if err != nil {
		text, _, _ := strings.Cut(strings.TrimSpace(string(raw)), "\n") // it complains to stdout
		return nil, fmt.Errorf("nvidia-smi: %w %s", err, text)
	}
	return raw, nil
}

// nvidia returns the answer to the previous question and asks the next one.
func (r *Reader) nvidia() ([]card, error) {
	if _, err := os.Stat(r.path("proc/driver/nvidia/version")); err != nil {
		return nil, nil //nolint:nilerr // there is no driver, so there is nothing to ask
	}
	last := r.smi.answer.Load()
	if last != nil && errors.Is(last.err, errNoSMI) {
		return nil, nil // it does not appear while the agent works
	}
	if r.nvidiaSleeps() {
		if last == nil {
			return nil, nil
		}
		var cards []card
		// The memory and the temperature of a card that sleeps are not known.
		for _, c := range last.list {
			cards = append(cards, card{name: c.name, bus: c.bus, values: map[string]float64{"usage_percent": 0}})
		}
		return cards, nil
	}
	if r.smi.busy.CompareAndSwap(false, true) {
		go func() {
			defer r.smi.busy.Store(false)
			ctx, cancel := context.WithTimeout(context.Background(), nvidiaLimit)
			defer cancel()
			raw, err := r.smi.run(ctx, "--query-gpu="+strings.Join(nvidiaColumns, ","), "--format=csv,noheader,nounits")
			a := &smiAnswer{at: r.now(), err: err}
			if err == nil {
				a.list, a.err = parseSMI(raw)
			}
			r.smi.answer.Store(a)
		}()
	}
	if last == nil || r.now().Sub(last.at) > nvidiaFresh {
		return nil, nil
	}
	return last.list, last.err
}

// nvidiaSleeps reports whether all cards sleep: nvidia-smi would wake them up.
func (r *Reader) nvidiaSleeps() bool {
	files, _ := filepath.Glob(r.path("sys/bus/pci/drivers/nvidia/*/power/runtime_status")) // the pattern is right
	for _, f := range files {
		if readLine(f) != "suspended" {
			return false
		}
	}
	return len(files) > 0
}

func parseSMI(raw []byte) ([]card, error) {
	in := csv.NewReader(strings.NewReader(string(raw)))
	in.TrimLeadingSpace = true
	in.FieldsPerRecord = len(nvidiaColumns)
	rows, err := in.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("nvidia-smi: %w", err)
	}
	const mb = 1 << 20
	var out []card
	for _, row := range rows {
		c := card{bus: nvidiaBus(row[0]), name: row[1], values: map[string]float64{}}
		for i, to := range []struct {
			name  string
			scale float64
		}{{"usage_percent", 1}, {"memory_used_bytes", mb}, {"memory_total_bytes", mb}, {"temperature_celsius", 1}, {"power_watts", 1}} {
			// "[N/A]" and "[Not Supported]" are what the card cannot say.
			if v, err := strconv.ParseFloat(row[i+2], 64); err == nil {
				c.values[to.name] = v * to.scale
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// nvidiaBus makes "0000:01:00.0" of "00000000:01:00.0".
func nvidiaBus(s string) string {
	s = strings.ToLower(s)
	if domain, rest, ok := strings.Cut(s, ":"); ok && len(domain) == 8 {
		return domain[4:] + ":" + rest
	}
	return s
}
