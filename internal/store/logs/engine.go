package logs

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/VictoriaMetrics/VictoriaMetrics/lib/logger"
)

const (
	minCache = 32 << 20
	// cacheShare is the part of the memory of the hub that the engine may use for its caches and
	// for sorting in queries.
	cacheShare = 6
	// unlimited is used when the hub does not know how much memory there is.
	unlimited = 512 << 20
)

// Setup tells the engine about the limits of the hub. The engine has only global settings, so it
// is called once, before the first store is opened. memory is the limit of the hub in bytes, 0 if
// there is none.
func Setup(log *slog.Logger, memory int64) error {
	cache := int64(unlimited)
	if memory > 0 {
		cache = max(minCache, memory/cacheShare)
	}
	// The engine reads its settings from the flags of the process, the hub has its own set of flags.
	for name, value := range map[string]string{
		"memory.allowedBytes": strconv.FormatInt(cache, 10), "loggerLevel": "WARN", "loggerDisableTimestamps": "true", "loggerMaxArgLen": "300",
	} {
		if err := flag.Set(name, value); err != nil {
			return fmt.Errorf("set up the storage of logs: %w", err)
		}
	}
	if !flag.Parsed() {
		if err := flag.CommandLine.Parse(nil); err != nil {
			return fmt.Errorf("set up the storage of logs: %w", err)
		}
	}
	logger.SetOutputForTests(journal{log}) // there is no other way to set the output
	return nil
}

// journal passes messages of the engine to the log of the hub.
type journal struct{ log *slog.Logger }

// Write gets lines like "warn\tfile.go:12\ttext".
func (j journal) Write(line []byte) (int, error) {
	parts := strings.SplitN(string(bytes.TrimSpace(line)), "\t", 3)
	if len(parts) < 3 {
		return len(line), nil
	}
	level := slog.LevelError
	if parts[0] == "warn" {
		level = slog.LevelWarn
	}
	j.log.Log(context.Background(), level, "storage of logs: "+parts[2], "at", parts[1])
	return len(line), nil
}
