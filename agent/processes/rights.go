package processes

import (
	"os"
	"strconv"
	"strings"
)

const capSysPtrace = 19

// traces reports whether the agent has the right to look into other processes. The kernel tells only
// those who have it what a process reads and writes.
func traces() bool {
	raw, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return false
	}
	for l := range strings.Lines(string(raw)) {
		if v, ok := strings.CutPrefix(l, "CapEff:"); ok {
			caps, err := strconv.ParseUint(strings.TrimSpace(v), 16, 64)
			return err == nil && caps&(1<<capSysPtrace) != 0
		}
	}
	return false
}
