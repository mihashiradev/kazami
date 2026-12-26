package logs

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/agent/docker"
)

const (
	podFolder = "/var/log/pods"
	// Where Docker keeps logs: under Kubernetes the files of pods are links to them.
	dockerFolder = "/var/lib/docker/containers"

	podBuffer  = 16 << 10
	podLine    = 256 << 10 // a longer one is cut
	podTail    = 64 << 10
	podLastRun = 4 << 20 // what is read at most after somebody has asked to stop
)

// Pods reads the logs that a node of Kubernetes keeps in files: a folder for a container, a file for every
// run of it, and the older parts of these files next to them.
type Pods struct{ HostRoot string }

// podPart is one file: the number of the run, and the time when it was put aside, empty for the last part.
type podPart struct {
	run   int
	aside string
	name  string
}

func (p podPart) compare(o podPart) int {
	last := func(x podPart) int {
		if x.aside == "" {
			return 1
		}
		return 0
	}
	return cmp.Or(cmp.Compare(p.run, o.run), cmp.Compare(last(p), last(o)), cmp.Compare(p.aside, o.aside))
}

func (p Pods) folder(dir string) string {
	return filepath.Join(onHost(p.HostRoot, podFolder), filepath.FromSlash(dir))
}

// parts lists the files of a container, the oldest first.
func (p Pods) parts(dir string) []podPart {
	entries, err := os.ReadDir(p.folder(dir))
	if err != nil {
		return nil // it has not started yet, or it is deleted
	}
	var out []podPart
	for _, e := range entries {
		run, aside, ok := strings.Cut(e.Name(), ".log")
		n, err := strconv.Atoi(run)
		if !ok || err != nil || isPacked(e.Name()) || strings.HasSuffix(aside, ".tmp") {
			continue
		}
		out = append(out, podPart{n, aside, e.Name()})
	}
	slices.SortFunc(out, podPart.compare)
	return out
}

var errOutside = errors.New("a link leads out of the folder with logs")

// open opens a file of a container. A pod may have the right to write to the folder with logs, so a link
// must not lead the agent to other files of the machine.
func (p Pods) open(dir, name string) (*os.File, error) {
	full := path.Join(podFolder, dir, name)
	target := onHost(p.HostRoot, full)
	for _, allowed := range []string{podFolder, dockerFolder} {
		base := onHost(p.HostRoot, allowed)
		rest, err := filepath.Rel(base, target)
		if err != nil || !filepath.IsLocal(rest) {
			continue
		}
		root, err := os.OpenRoot(base)
		if err != nil {
			return nil, err
		}
		defer func() { _ = root.Close() }()
		f, err := openFile(root, rest)
		if err != nil {
			return nil, err
		}
		if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
			_ = f.Close()
			return nil, cmp.Or(err, errNotFile)
		}
		return f, nil
	}
	return nil, errOutside
}

// podReader follows the files of one container.
type podReader struct {
	Pods
	dir   string
	since time.Time
	fn    func(docker.Line) error

	part podPart
	f    *os.File
	at   int64
}

var podBuffers = sync.Pool{New: func() any { return bufio.NewReaderSize(nil, podBuffer) }}

// Follow gives the lines of a container that are newer than since to fn, until ctx is done or the
// container is over.
func (p Pods) Follow(ctx context.Context, dir string, since time.Time, over func() bool, fn func(docker.Line) error) error {
	r := &podReader{Pods: p, dir: dir, since: since, fn: fn}
	defer r.close()
	tick := time.NewTicker(pollLogs)
	defer tick.Stop()
	for {
		last := over() // it is asked before the reading, so that nothing is left behind
		if err := r.read(ctx); err != nil {
			return err
		}
		if last {
			return nil
		}
		select {
		case <-ctx.Done():
			// The pod may be deleted: what it wrote at the end is still here.
			return cmp.Or(r.drain(context.WithoutCancel(ctx), podLastRun), ctx.Err())
		case <-tick.C:
		}
	}
}

func (r *podReader) close() {
	if r.f != nil {
		_ = r.f.Close()
		r.f = nil
	}
}

// read gives everything that is there now.
func (r *podReader) read(ctx context.Context) error {
	for ctx.Err() == nil {
		if err := r.drain(ctx, 0); err != nil {
			return err
		}
		next, ok := r.next()
		if !ok {
			return nil
		}
		// Nobody writes to the old file any more, but something may have come since it was read.
		if err := r.drain(ctx, 0); err != nil {
			return err
		}
		f, err := r.open(r.dir, next.name)
		if errors.Is(err, errOutside) || errors.Is(err, errNotFile) || errors.Is(err, os.ErrPermission) {
			return err
		}
		if err != nil {
			return nil //nolint:nilerr // it has just been renamed, the next look finds it
		}
		r.close()
		r.part, r.f, r.at = next, f, 0
	}
	return nil
}

// next finds the file after the one that has been read.
func (r *podReader) next() (podPart, bool) {
	parts := r.parts(r.dir)
	if r.f == nil {
		for _, p := range parts {
			// What was written before the agent came is not read.
			info, err := os.Stat(onHost(r.HostRoot, path.Join(podFolder, r.dir, p.name)))
			if err == nil && info.ModTime().After(r.since) {
				return p, true
			}
		}
		return podPart{}, false
	}
	mine, err := r.f.Stat()
	if err != nil {
		return podPart{}, false
	}
	now := r.part // it may have another name now
	for _, p := range parts {
		if p.run != r.part.run {
			continue
		}
		if info, err := os.Stat(onHost(r.HostRoot, path.Join(podFolder, r.dir, p.name))); err == nil && os.SameFile(info, mine) {
			now = p
			break
		} else if p.aside == "" && r.part.aside == "" && err == nil {
			now.aside = "." // it has been put aside, and packed or deleted already
		}
	}
	r.part = now
	for _, p := range parts {
		if p.compare(now) > 0 && (now.aside != "." || p.aside == "" || p.run > now.run) {
			return p, true
		}
	}
	return podPart{}, false
}

// drain reads the open file to its end, but not much more than limit if there is one.
func (r *podReader) drain(ctx context.Context, limit int64) error {
	if r.f == nil {
		return nil
	}
	info, err := r.f.Stat()
	if err != nil || info.Size() == r.at {
		return err
	}
	if info.Size() < r.at { // it was cut off
		r.at = 0
	}
	if _, err := r.f.Seek(r.at, io.SeekStart); err != nil {
		return err
	}
	in := podBuffers.Get().(*bufio.Reader) //nolint:forcetypeassert // nothing else is there
	in.Reset(r.f)
	defer func() { in.Reset(nil); podBuffers.Put(in) }()
	for begin := r.at; ctx.Err() == nil && (limit == 0 || r.at-begin < limit); {
		raw, n, err := wholeLine(in)
		if err != nil {
			if errors.Is(err, io.EOF) { // the last line may be not finished yet
				return nil
			}
			return err
		}
		if l, ok := podLineOf(raw); ok && l.Time.After(r.since) {
			if err := r.fn(l); err != nil {
				return err
			}
		}
		r.at += n
	}
	return nil
}

// wholeLine reads a line with its end and tells how long it was in the file.
func wholeLine(in *bufio.Reader) (raw []byte, n int64, err error) {
	for {
		piece, err := in.ReadSlice('\n')
		n += int64(len(piece))
		if err == nil && raw == nil {
			return piece, n, nil
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return nil, n, err
		}
		if free := podLine - len(raw); free > 0 {
			raw = append(raw, piece[:min(len(piece), free)]...)
		}
		if err == nil {
			return raw, n, nil
		}
	}
}

// podLineOf reads a line as containerd and CRI-O write it, "time stream F text", or as Docker does, in JSON.
func podLineOf(raw []byte) (l docker.Line, ok bool) {
	raw = bytes.TrimRight(raw, "\r\n")
	if len(raw) > 0 && raw[0] == '{' {
		var d struct {
			Log, Stream string
			Time        time.Time
		}
		if json.Unmarshal(raw, &d) != nil {
			return l, false
		}
		text := strings.TrimRight(d.Log, "\r\n")
		return docker.Line{Time: d.Time, Stderr: d.Stream == "stderr", Text: text, Partial: text == d.Log}, true
	}
	stamp, rest, _ := strings.Cut(string(raw), " ")
	stream, rest, _ := strings.Cut(rest, " ")
	tags, text, _ := strings.Cut(rest, " ")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || stream != "stdout" && stream != "stderr" {
		return l, false
	}
	return docker.Line{Time: at, Stderr: stream == "stderr", Text: text, Partial: tags == "P" || strings.HasPrefix(tags, "P:")}, true
}

// LastLine returns the last line that is not empty of the last run: of stderr, or of everything if nothing
// was written there.
func (p Pods) LastLine(dir string) (string, error) {
	parts := p.parts(dir)
	if len(parts) == 0 {
		return "", nil
	}
	f, err := p.open(dir, parts[len(parts)-1].name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	from := max(0, info.Size()-podTail)
	raw, err := io.ReadAll(io.NewSectionReader(f, from, podTail))
	if err != nil {
		return "", err
	}
	last, bad := "", ""
	for line := range bytes.Lines(raw) {
		l, ok := podLineOf(line)
		if !ok || strings.TrimSpace(l.Text) == "" {
			continue
		}
		if last = l.Text; l.Stderr {
			bad = l.Text
		}
	}
	return cmp.Or(bad, last), nil
}
