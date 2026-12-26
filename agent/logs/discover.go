package logs

import (
	"cmp"
	"context"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	discoverEvery = 10 * time.Minute
	discoverDeep  = 4 // folders
	discoverLook  = 5000
	discoverMax   = 50
	// A log that nobody has written to for so long is not worth showing.
	discoverLiving = 7 * 24 * time.Hour
)

var (
	// access.log.1, app.log-20260102, app-2026-01-02.log, app.old
	oldLog = regexp.MustCompile(`(?i)(\.\d+|\.old|\.bak|[-_.]\d{4}-?\d\d-?\d\d([-_.]\d+)?)(\.log|\.txt)?$`)
	// These come from the journal already, or they are not texts.
	systemLogs = map[string]bool{
		"syslog": true, "messages": true, "kern.log": true, "auth.log": true, "secure": true, "daemon.log": true, "user.log": true, "debug": true, "cron": true, "cron.log": true,
		"wtmp": true, "btmp": true, "lastlog": true, "faillog": true, "tallylog": true, "dmesg": true, "kazami-agent.log": true,
	}
	systemFolders = map[string]bool{"journal": true, "pods": true, "containers": true, "sa": true, "sysstat": true, "installer": true}
)

// discover looks for files that people may want to choose.
func (c *Collector) discover(ctx context.Context) {
	for {
		found := c.lookAround(ctx)
		if ctx.Err() != nil {
			return
		}
		c.mu.Lock()
		news := !slices.Equal(c.found, found)
		c.found = found
		c.mu.Unlock()
		if news && c.Changed != nil {
			c.Changed()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(discoverEvery):
		}
	}
}

func (c *Collector) lookAround(ctx context.Context) []string {
	type file struct {
		path    string
		changed time.Time
	}
	var all []file
	left := discoverLook
	for _, dir := range c.Folders {
		root, err := os.OpenRoot(onHost(c.HostRoot, dir))
		if err != nil {
			continue
		}
		_ = fs.WalkDir(root.FS(), ".", func(p string, e fs.DirEntry, err error) error {
			if left--; left < 0 || ctx.Err() != nil {
				return fs.SkipAll
			}
			if err != nil {
				return nil //nolint:nilerr // another folder may be readable
			}
			name := e.Name()
			if e.IsDir() {
				if p != "." && (strings.Count(p, "/") >= discoverDeep || dir == "/var/log" && systemFolders[name] || strings.HasPrefix(name, ".")) {
					return fs.SkipDir
				}
				return nil
			}
			if !e.Type().IsRegular() || isPacked(name) || oldLog.MatchString(name) || dir == "/var/log" && systemLogs[name] || dir != "/var/log" && !looksLikeLog(path.Join(dir, p)) {
				return nil
			}
			info, err := e.Info()
			if err != nil || info.Size() == 0 || time.Since(info.ModTime()) > discoverLiving {
				return nil //nolint:nilerr // it has just been deleted
			}
			if text, err := isText(root, p); err != nil || !text {
				return nil //nolint:nilerr // it cannot be chosen
			}
			all = append(all, file{path.Join(dir, p), info.ModTime()})
			return nil
		})
		_ = root.Close()
	}
	slices.SortFunc(all, func(a, b file) int { return b.changed.Compare(a.changed) })
	all = all[:min(len(all), discoverMax)]
	slices.SortFunc(all, func(a, b file) int { return cmp.Compare(a.path, b.path) })
	out := make([]string, 0, len(all))
	for _, f := range all {
		if !slices.Contains(out, f.path) { // allowed folders may be inside each other
			out = append(out, f.path)
		}
	}
	return out
}

// looksLikeLog is for folders that hold more than logs.
func looksLikeLog(p string) bool {
	parts := strings.Split(p, "/")
	return slices.Contains([]string{".log", ".out", ".err"}, path.Ext(p)) || slices.Contains(parts, "log") || slices.Contains(parts, "logs")
}
