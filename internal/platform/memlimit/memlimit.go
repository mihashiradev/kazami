// Package memlimit finds how much memory the hub may use. The Go runtime does not look at the
// limit of a container by itself and would be killed before it cleans up.
package memlimit

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// Limit is a share of the available memory or a number of bytes.
type Limit struct {
	Percent int
	Bytes   int64
}

// String implements flag.Value.
func (l Limit) String() string {
	if l.Percent > 0 {
		return strconv.Itoa(l.Percent) + "%"
	}
	return strconv.FormatInt(l.Bytes, 10)
}

// Set implements flag.Value.
func (l *Limit) Set(s string) error {
	s = strings.TrimSpace(s)
	if p, ok := strings.CutSuffix(s, "%"); ok {
		n, err := strconv.Atoi(p)
		if err != nil || n < 10 || n > 95 {
			return fmt.Errorf("%q is not a share from 10%% to 95%%", s)
		}
		*l = Limit{Percent: n}
		return nil
	}
	if s == "0" {
		*l = Limit{}
		return nil
	}
	unit := int64(1)
	for suffix, size := range map[string]int64{"MiB": 1 << 20, "GiB": 1 << 30, "MB": 1e6, "GB": 1e9} {
		if n, ok := strings.CutSuffix(s, suffix); ok {
			s, unit = n, size
			break
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 || n > math.MaxInt64/unit || n*unit < 128<<20 {
		return fmt.Errorf("expected a share like 80%%, a size like 2GiB (at least 128MiB), or 0 for no limit")
	}
	*l = Limit{Bytes: n * unit}
	return nil
}

// Resolve returns bytes, 0 if there is no limit or the amount of memory is unknown.
func (l Limit) Resolve() int64 {
	if l.Percent == 0 {
		return l.Bytes
	}
	return available("/") / 100 * int64(l.Percent)
}

// available is the limit of the container or the memory of the machine, whichever is smaller.
// It works on Linux, where the hub runs; elsewhere it returns 0.
func available(root string) int64 {
	total := memTotal(root + "proc/meminfo")
	for _, file := range []string{"sys/fs/cgroup/memory.max", "sys/fs/cgroup/memory/memory.limit_in_bytes"} {
		raw, err := os.ReadFile(root + file) //nolint:gosec // fixed names, the root is changed only by tests
		if err != nil {
			continue
		}
		// "max" and very large numbers mean that there is no limit
		if n, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64); err == nil && n > 0 && (total == 0 && n < 1<<50 || n < total) {
			return n
		}
	}
	return total
}

func memTotal(file string) int64 {
	f, err := os.Open(file) //nolint:gosec // see available
	if err != nil {
		return 0
	}
	defer func() { _ = f.Close() }()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		if fields := strings.Fields(lines.Text()); len(fields) == 3 && fields[0] == "MemTotal:" {
			kb, _ := strconv.ParseInt(fields[1], 10, 64)
			return kb << 10
		}
	}
	return 0
}
