// Package smart asks disks about their health. The questions go straight to the disks, without
// smartctl, so nothing is added to the image. It needs privileges, so it is off by default.
package smart

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mihashiradev/kazami/agent/wire"
)

const (
	// Every is how often disks are asked. Their health changes slowly, and the temperature of most
	// disks comes from the sensors of the machine.
	Every = 10 * time.Minute
	// first gives the machine time to start.
	first = 5 * time.Second
)

// Disk is what a disk says about itself.
type Disk struct {
	Name, Model, Serial string
	// Kind is hdd, ssd or nvme.
	Kind string
	// Failing means that the disk itself expects to fail soon or has become read-only.
	Failing bool
	// Known is false when the disk does not say whether it is healthy.
	Known bool
	// Values holds the rest: names of metrics after host_disk_, with the kind of errors after a space.
	Values map[string]float64
}

var (
	// errAsleep means that a disk has stopped to save power, a question would start it.
	errAsleep = errors.New("the disk sleeps")
	// errSilent means that a disk does not speak SMART: a USB stick, a disk behind a RAID controller,
	// a disk of a virtual machine.
	errSilent = errors.New("the disk has no SMART")
)

// Collector asks disks from time to time and remembers the answers.
type Collector struct {
	root string
	log  *slog.Logger
	ask  func(root, name string) (Disk, error)

	disks   map[string]Disk // only Run uses it
	silent  map[string]bool
	samples atomic.Pointer[[]wire.Sample]
	problem atomic.Pointer[string]
}

// New makes a collector for a machine whose root is mounted somewhere.
func New(root string, log *slog.Logger) *Collector {
	return &Collector{root: root, log: log, ask: ask, disks: map[string]Disk{}, silent: map[string]bool{}}
}

// Run asks disks until ctx is done.
func (c *Collector) Run(ctx context.Context) error {
	t := time.NewTimer(first)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
		c.round()
		t.Reset(Every)
	}
}

// Samples returns the last answers.
func (c *Collector) Samples() []wire.Sample {
	if p := c.samples.Load(); p != nil {
		return *p
	}
	return nil
}

// Problem tells what is wrong, empty if nothing.
func (c *Collector) Problem() string {
	if p := c.problem.Load(); p != nil {
		return *p
	}
	return ""
}

var (
	realDisks = regexp.MustCompile(`^(sd[a-z]+|nvme\d+n\d+)$`)
	nvmeName  = regexp.MustCompile(`^(nvme\d+)n\d+$`)
)

// list finds real disks. A disk of NVMe may be cut into several, they have one health.
func (c *Collector) list() ([]string, error) {
	all, err := os.ReadDir(filepath.Join(c.root, "sys/block"))
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for _, e := range all {
		name, key := e.Name(), e.Name()
		if m := nvmeName.FindStringSubmatch(name); m != nil {
			key = m[1]
		}
		if !realDisks.MatchString(name) || seen[key] || line(filepath.Join(c.root, "sys/block", name, "size")) == "0" {
			continue
		}
		seen[key] = true
		out = append(out, name)
	}
	return out, nil
}

func (c *Collector) round() {
	names, err := c.list()
	if err != nil {
		c.report([]string{err.Error()})
		return
	}
	var bad []string
	denied := 0
	for name := range c.disks {
		if !slices.Contains(names, name) {
			delete(c.disks, name)
		}
	}
	for _, name := range names {
		d, err := c.ask(c.root, name)
		switch {
		case err == nil:
			d.Name = name
			c.disks[name] = d
		case errors.Is(err, errAsleep): // the last answer is still true, but it is colder now
			if old, ok := c.disks[name]; ok {
				delete(old.Values, "temperature_celsius")
			}
		case errors.Is(err, errSilent):
			delete(c.disks, name)
			if !c.silent[name] {
				c.silent[name] = true
				c.log.Info("a disk has no SMART", "disk", name)
			}
		case errors.Is(err, fs.ErrPermission):
			denied++
			delete(c.disks, name)
		default:
			delete(c.disks, name)
			bad = append(bad, fmt.Sprintf("%s: %v", name, err))
		}
	}
	if denied > 0 {
		bad = append(bad, fmt.Sprintf("the agent has no right to ask %d of %d disks, see \"Health of disks\" in the help", denied, len(names)))
	}
	c.report(bad)
	var out []wire.Sample
	for _, d := range c.disks {
		out = d.samples(out)
	}
	c.samples.Store(&out)
}

func (c *Collector) report(bad []string) {
	slices.Sort(bad)
	text := strings.Join(bad, "\n")
	if old := c.Problem(); text != old && text != "" {
		c.log.Warn("some disks do not tell about their health", "error", text)
	}
	c.problem.Store(&text)
}

func (d Disk) samples(out []wire.Sample) []wire.Sample {
	add := func(name string, v float64, labels ...string) {
		out = append(out, wire.Sample{Name: "host_" + name, Value: v, Labels: wire.Labels(labels...)})
	}
	add("disk_info", 1, "device", d.Name, "model", d.Model, "serial", d.Serial, "kind", d.Kind)
	if d.Known {
		health := 1.0
		if d.Failing {
			health = 0
		}
		add("storage_health", health, "device", d.Name, "kind", "disk")
	}
	for name, v := range d.Values {
		if what, kind, ok := strings.Cut(name, " "); ok {
			add("disk_"+what, v, "device", d.Name, "kind", kind)
		} else {
			add("disk_"+name, v, "device", d.Name)
		}
	}
	return out
}

// Meta describes the metrics of this package. host_storage_health and host_disk_errors are
// described in hoststat.
var Meta = []wire.Meta{
	{Name: "host_disk_info", Type: wire.Gauge, Help: "Model, serial number and kind of a disk"},
	{Name: "host_disk_temperature_celsius", Type: wire.Gauge, Help: "Temperature of a disk by SMART"},
	{Name: "host_disk_wear_percent", Type: wire.Gauge, Help: "How much of the life of an SSD is used, it may be over 100"},
	{Name: "host_disk_power_on_seconds", Type: wire.Gauge, Help: "How long a disk has worked in its life"},
}

func line(path string) string {
	raw, err := os.ReadFile(path) //nolint:gosec // a file of /sys
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}
