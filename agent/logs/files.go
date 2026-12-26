package logs

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	keyFiles  = "files"
	prefixLog = "log:"  // the place in a file
	prefixNew = "mask:" // the mask has been looked at, so other files under it are new

	pollLogs  = time.Second
	scanEvery = 10 * time.Second
	// A look at all masks may take this part of the time.
	scanShare = 50
	maxFiles  = 100
	perPoll   = 1 << 20
	// freshOf is what is sent of a file when it is chosen, if it was written in the last hour.
	freshOf     = 64 << 10
	freshWithin = time.Hour
	showBehind  = 10 * time.Minute
	// maxJoin is where a message of many lines ends even if the next line has no time.
	maxJoin = 32 << 10
)

// folder is a part of the machine that the agent may read. Everything goes through root, which does not
// let a link or .. lead out of it.
type folder struct {
	path string
	root *os.Root
}

// followed is one file.
type followed struct {
	tail
	key    string
	path   string // on the machine
	mask   *agentproto.LogFiles
	folder *folder
	clock  clock
	speed  *rate.Limiter
	// Only fresh lines are sent before this place: the file was there before anybody asked for it.
	freshTo int64

	mu    sync.Mutex // of the joiner
	lines joiner
	quiet func() // stops the joiner
}

// files follows what the hub asks for. Only one goroutine works with them.
type files struct {
	*Collector
	folders  map[string]*folder
	open     map[string]*followed // by path
	left     map[string]place     // of files that are not open, by key: Positions learn it later
	in       *bufio.Reader
	scanned  time.Time
	pause    time.Duration
	conf     *agentproto.LogConfig
	problems map[string]string // of masks, what does not change until the next scan
	zone     *time.Location
}

// follow reads files until ctx is done.
func (c *Collector) follow(ctx context.Context) {
	f := c.newFiles()
	defer f.end()
	for ctx.Err() == nil {
		if conf := c.config.Load(); conf != f.conf || time.Since(f.scanned) > f.pause {
			begin := time.Now()
			f.conf = conf
			f.scan()
			f.scanned = time.Now()
			f.pause = max(scanEvery, f.scanned.Sub(begin)*scanShare)
		}
		if f.poll() {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(pollLogs):
		}
	}
}

func (c *Collector) newFiles() *files {
	return &files{
		Collector: c, folders: map[string]*folder{}, open: map[string]*followed{}, left: map[string]place{},
		in: bufio.NewReaderSize(nil, maxRecord), problems: map[string]string{}, zone: c.zone(),
	}
}

// poll reads what has been added to all files. busy is true if something is left.
func (f *files) poll() (busy bool) {
	for _, one := range f.open {
		is, err := one.poll(f.in, perPoll, one.take)
		busy = busy || is == more
		one.settle()
		if err != nil && !errors.Is(err, errCopying) {
			f.lost(one, err)
		}
	}
	f.tell()
	return busy
}

func (f *files) end() {
	for _, one := range f.open {
		f.drop(one)
	}
	for _, d := range f.folders {
		_ = d.root.Close()
	}
	f.setStatus(nil)
}

// drop sends what has been read and closes the file.
func (f *files) drop(one *followed) {
	one.quiet()
	one.close()
	f.left[one.key] = one.pos
	delete(f.open, one.path)
}

// placeOf tells how far a file has been read.
func (f *files) placeOf(key string) (place, bool) {
	if p, ok := f.left[key]; ok {
		return p, true
	}
	return parsePlace(f.Positions.Get(key))
}

func (f *files) lost(one *followed, err error) {
	f.Log.Warn("a file with logs is not readable", "path", one.path, "error", err)
	f.drop(one)
	f.problems[one.mask.GetPath()] = codeOf(err)
}

func codeOf(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return agentproto.LogFilesNone
	case errors.Is(err, fs.ErrPermission):
		return agentproto.LogFilesDenied
	case strings.Contains(err.Error(), "path escapes"): // os.Root has no name for this error
		return agentproto.LogFilesOutside
	}
	return agentproto.LogFilesFailed
}

// within finds the allowed folder of a path and the rest of the path.
func (f *files) within(p string) (d *folder, rest string, code string) {
	allowed := ""
	for _, one := range f.Folders {
		if strings.HasPrefix(p, one+"/") && len(one) > len(allowed) {
			allowed = one
		}
	}
	if allowed == "" {
		return nil, "", agentproto.LogFilesForbidden
	}
	rest = p[len(allowed)+1:]
	if d = f.folders[allowed]; d != nil {
		return d, rest, ""
	}
	root, err := os.OpenRoot(onHost(f.HostRoot, allowed))
	if err != nil {
		return nil, "", codeOf(err)
	}
	d = &folder{allowed, root}
	f.folders[allowed] = d
	return d, rest, ""
}

// onHost finds a folder of the machine. In a container its links lead to the wrong place, so they are
// followed here.
func onHost(root, p string) string {
	if root == "/" || root == "" {
		return p
	}
	done, left := "/", p
	for links := 0; left != ""; {
		part, rest, _ := strings.Cut(strings.TrimPrefix(left, "/"), "/")
		left = rest
		next := path.Join(done, part)
		to, err := os.Readlink(filepath.Join(root, next))
		if links++; err != nil || links > 40 {
			done = next
			continue
		}
		if to = filepath.ToSlash(to); path.IsAbs(to) {
			done = "/"
		}
		left = path.Join(to, rest)
	}
	return filepath.Join(root, done)
}

// packed files are old, and there is nothing to follow in them.
var packed = []string{".gz", ".xz", ".bz2", ".zst", ".zip", ".lz4", ".Z", ".journal", ".journal~"}

func isPacked(name string) bool {
	return slices.ContainsFunc(packed, func(end string) bool { return strings.HasSuffix(name, end) })
}

type match struct {
	path, rest string
	folder     *folder
	mask       *agentproto.LogFiles
	changed    time.Time
}

// scan looks which files there are.
func (f *files) scan() {
	for _, d := range f.folders { // a disk may have been mounted there since
		if root, err := os.OpenRoot(onHost(f.HostRoot, d.path)); err == nil {
			_ = d.root.Close()
			d.root = root
		}
	}
	clear(f.problems)
	var found []match
	seen := map[string]bool{}
	for _, m := range f.conf.GetFiles() {
		if !agentproto.ValidLogPath(m.GetPath()) {
			f.problems[m.GetPath()] = agentproto.LogFilesFailed
			continue
		}
		list, code := f.matches(m, seen)
		found = append(found, list...)
		if code != "" {
			f.problems[m.GetPath()] = code
		}
	}
	slices.SortStableFunc(found, func(a, b match) int { return b.changed.Compare(a.changed) })
	if len(found) > maxFiles {
		for _, m := range found[maxFiles:] {
			f.problems[m.mask.GetPath()] = agentproto.LogFilesTooMany
		}
		found = found[:maxFiles]
	}
	wanted := map[string]*agentproto.LogFiles{}
	for _, m := range found {
		wanted[m.path] = m.mask
	}
	for p, one := range f.open {
		if mask := wanted[p]; mask != nil && mask.GetName() == one.mask.GetName() {
			one.mask = mask
			continue
		}
		if slices.ContainsFunc(f.conf.GetFiles(), func(m *agentproto.LogFiles) bool { return m.GetPath() == one.mask.GetPath() }) {
			if is, err := one.finish(f.in, perPoll, one.take); err == nil && is != drained {
				continue // it was deleted, but something is left in it
			}
		}
		f.drop(one)
	}
	// Files that were read before come first: they know which of the others are their old parts.
	slices.SortStableFunc(found, func(a, b match) int {
		known := func(m match) int {
			if _, ok := f.placeOf(prefixLog + m.path); ok {
				return 1
			}
			return 0
		}
		return cmp.Compare(known(b), known(a))
	})
	for _, m := range found {
		if f.open[m.path] == nil {
			f.add(m)
		}
	}
	marks := map[string]string{}
	for _, m := range f.conf.GetFiles() {
		if code := f.problems[m.GetPath()]; code == "" || code == agentproto.LogFilesNone || code == agentproto.LogFilesTooMany {
			marks[prefixNew+m.GetPath()] = "1"
		}
	}
	f.Positions.SetNew(marks)
	keep := func(key string) bool {
		if mask, ok := strings.CutPrefix(key, prefixNew); ok {
			return slices.ContainsFunc(f.conf.GetFiles(), func(m *agentproto.LogFiles) bool { return m.GetPath() == mask })
		}
		p, ok := strings.CutPrefix(key, prefixLog)
		return !ok || f.open[p] != nil || slices.ContainsFunc(f.conf.GetFiles(), func(m *agentproto.LogFiles) bool {
			fits, _ := path.Match(m.GetPath(), p)
			return fits
		})
	}
	f.Positions.Keep(keep)
	maps.DeleteFunc(f.left, func(key string, _ place) bool { return !keep(key) })
}

// matches lists the files of a mask that no other mask has taken.
func (f *files) matches(m *agentproto.LogFiles, seen map[string]bool) (out []match, code string) {
	d, rest, code := f.within(m.GetPath())
	if code != "" {
		return nil, code
	}
	names := []string{rest}
	if strings.ContainsAny(rest, "*?[") {
		var err error
		if names, err = fs.Glob(d.root.FS(), rest); err != nil {
			return nil, codeOf(err)
		}
	}
	code = agentproto.LogFilesNone
	for _, name := range names {
		if isPacked(name) {
			continue
		}
		p := path.Join(d.path, name)
		info, err := d.root.Stat(name)
		if err == nil && !info.Mode().IsRegular() {
			err = errNotFile
		}
		if err == nil && info.Size() > 0 && f.open[p] == nil {
			var text bool
			if text, err = isText(d.root, name); err == nil && !text {
				if code == agentproto.LogFilesNone {
					code = agentproto.LogFilesBinary
				}
				continue
			}
		}
		if err != nil {
			if code == agentproto.LogFilesNone && !errors.Is(err, errNotFile) {
				code = codeOf(err)
			}
			continue
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, match{path: p, rest: name, folder: d, mask: m, changed: info.ModTime()})
		}
	}
	if len(out) > 0 {
		code = ""
	}
	return out, code
}

func isText(root *os.Root, name string) (bool, error) {
	f, err := openFile(root, name)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	raw := make([]byte, 512)
	n, err := f.ReadAt(raw, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	return !slices.Contains(raw[:n], 0), nil
}

// spot is where a file is.
type spot struct {
	files *files
	one   *followed
	rest  string
}

func (s spot) open() (*os.File, error)    { return openFile(s.one.folder.root, s.rest) }
func (s spot) stat() (fs.FileInfo, error) { return s.one.folder.root.Stat(s.rest) }

func (s spot) part(p place) (*os.File, fs.FileInfo) {
	return s.files.oldPart(match{folder: s.one.folder, rest: s.rest}, p)
}

// errCopying means that a rotation is making a copy of another file now, or somebody has made one.
var errCopying = errors.New("it is a copy of another file")

// begin finds out how much of a file has been read already, under this name or another one.
func (s spot) begin(f *os.File, info fs.FileInfo, first bool) (int64, error) {
	size := info.Size()
	if first {
		s.one.clock.learn(lastLine(f, size), info.ModTime())
		if saved, ok := s.files.placeOf(s.one.key); ok && saved.fits(f, size) {
			return saved.at, nil
		}
	}
	for _, other := range s.files.open {
		if other == s.one {
			continue
		}
		if other.f != nil && os.SameFile(other.info, info) {
			return size, nil // the other one reads it to the end
		}
		// The number of a deleted file goes to the next one, so it is not enough.
		if p := other.beforePos; (p.n >= headEnough || other.before != nil && os.SameFile(other.before, info)) && p.fits(f, size) {
			return p.at, nil
		}
		if p := other.pos; p.n >= headEnough && size >= int64(p.n) && headOf(f, p.n) == p.head {
			return 0, errCopying
		}
	}
	if at, ok := s.files.readAs(f, size, s.one.key); ok {
		return at, nil
	}
	if first && s.files.Positions.Get(prefixNew+s.one.mask.GetPath()) == "" {
		s.one.freshTo = size
		if size <= freshOf {
			return 0, nil
		}
		return lineAfter(f, size-freshOf)
	}
	return 0, nil
}

// readAs looks for a file among the places of the last run: it may have had another name then.
func (f *files) readAs(file io.ReaderAt, size int64, but string) (at int64, ok bool) {
	for key := range f.Positions.All(prefixLog) {
		if p, good := f.placeOf(key); key != but && good && p.n >= headEnough && p.fits(file, size) && p.at >= at {
			at, ok = p.at, true
		}
	}
	return at, ok
}

// lastLine returns the last complete line of a file.
func lastLine(f io.ReaderAt, size int64) string {
	raw := make([]byte, min(size, 8<<10))
	n, _ := f.ReadAt(raw, size-int64(len(raw)))
	text := strings.TrimRight(string(raw[:n]), "\r\n")
	lines := strings.Split(text, "\n")
	for _, line := range slices.Backward(lines[min(1, len(lines)-1):]) {
		if !goesOn(line) && line != "" {
			return line
		}
	}
	return ""
}

func (f *files) add(m match) {
	one := &followed{path: m.path, key: prefixLog + m.path, mask: m.mask, folder: m.folder, clock: clock{zone: f.zone}, speed: rate.NewLimiter(rate.Inf, 0)}
	if n := f.conf.GetLinesPerSecond(); n > 0 {
		one.speed = rate.NewLimiter(rate.Limit(n), int(n)*5)
	}
	one.source = spot{f, one, m.rest}
	resource := []wire.Label{
		{Name: "kazami.source", Value: "file"}, {Name: "host.id", Value: f.HostID}, {Name: "kazami.log.name", Value: m.mask.GetName()}, {Name: "log.file.path", Value: m.path},
	}
	one.lines = joiner{emit: func(r wire.Record, mark string) { f.batch.add(one.key, resource, r, mark) }}
	one.lines.more = func(line string) bool {
		if goesOn(line) {
			return true
		}
		if !one.clock.begins || one.lines.text.Len() > maxJoin {
			return false
		}
		s, ok := one.clock.find(line, time.Now())
		return !ok || !s.first
	}
	if err := f.resume(one, m); errors.Is(err, errCopying) {
		return
	} else if err != nil {
		f.problems[m.mask.GetPath()] = codeOf(err)
		return
	}
	one.quiet = f.batch.watch(&one.lines, &one.mu)
	one.settle()
	f.open[m.path] = one
	delete(f.left, one.key)
}

// resume opens a file. If it was replaced while the agent did not work, the old one is read to its end first.
func (f *files) resume(one *followed, m match) error {
	saved, ok := f.placeOf(one.key)
	if ok {
		if now, err := one.open(); err == nil {
			info, err := now.Stat()
			same := err != nil || saved.fits(now, info.Size())
			_ = now.Close()
			if !same {
				if old, info := f.oldPart(m, saved); old != nil {
					one.clock.learn(lastLine(old, info.Size()), info.ModTime())
					one.adopt(old, info, saved.at)
					return nil
				}
			}
		}
	}
	return one.start(true)
}

// oldPart finds what a file is called after the rotation, like access.log.1.
func (f *files) oldPart(m match, saved place) (*os.File, fs.FileInfo) {
	if saved.n < headEnough {
		return nil, nil
	}
	dir, base := path.Split(m.rest)
	list, err := fs.ReadDir(m.folder.root.FS(), path.Clean(dir))
	if err != nil {
		return nil, nil
	}
	stem := strings.TrimSuffix(base, path.Ext(base))
	for _, e := range list {
		if e.Name() == base || !strings.HasPrefix(e.Name(), stem) || !e.Type().IsRegular() || isPacked(e.Name()) {
			continue
		}
		name := path.Join(dir, e.Name())
		file, err := openFile(m.folder.root, name)
		if err != nil {
			continue
		}
		info, err := file.Stat()
		if _, followed := f.open[path.Join(m.folder.path, name)]; err == nil && !followed && saved.fits(file, info.Size()) {
			return file, info
		}
		_ = file.Close()
	}
	return nil, nil
}

// settle remembers a file that has just been opened: it may be never written to again.
func (o *followed) settle() {
	if !o.opened {
		return
	}
	o.opened = false
	o.mu.Lock()
	defer o.mu.Unlock()
	o.lines.flush()
	o.lines.emit(wire.Record{}, o.pos.String())
}

// take gets the lines of a file.
func (o *followed) take(line string, partial bool, mark place, live bool, changed time.Time) bool {
	if !o.speed.Allow() {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	piece := o.lines.open && o.lines.partial
	at, own := o.lines.last, true
	if !piece {
		at, own = o.clock.read(line, live, now, changed)
		if !own && o.lines.open && o.lines.more(line) {
			at = o.lines.last // it belongs to the message before it
		}
	}
	if mark.at <= o.freshTo && (now.Sub(at) > freshWithin || !own && !o.lines.open) {
		o.lines.flush()
		o.lines.emit(wire.Record{}, mark.String())
		return true
	}
	o.lines.add(at, line, partial, mark.String())
	return true
}

// tell makes the state of masks known.
func (f *files) tell() {
	count, behind := map[string]uint32{}, map[string]bool{}
	for _, one := range f.open {
		p := one.mask.GetPath()
		count[p]++
		behind[p] = behind[p] || time.Since(one.behind) < showBehind
	}
	var out []*agentproto.LogFilesStatus
	for _, m := range f.conf.GetFiles() {
		s := &agentproto.LogFilesStatus{Path: m.GetPath(), Files: count[m.GetPath()], Code: f.problems[m.GetPath()]}
		if s.Code == "" && behind[s.Path] {
			s.Code = agentproto.LogFilesBehind
		}
		out = append(out, s)
	}
	f.setStatus(out)
}

func (c *Collector) setStatus(list []*agentproto.LogFilesStatus) {
	c.mu.Lock()
	news := !slices.EqualFunc(c.status, list, func(a, b *agentproto.LogFilesStatus) bool {
		return a.GetPath() == b.GetPath() && a.GetFiles() == b.GetFiles() && a.GetCode() == b.GetCode()
	})
	c.status = list
	c.mu.Unlock()
	if news && c.Changed != nil {
		c.Changed()
	}
}

// Files returns what became of the masks and which files look like logs.
func (c *Collector) Files() (status []*agentproto.LogFilesStatus, found []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.config.Load().GetFiles()) == 0 {
		return nil, slices.Clone(c.found)
	}
	return slices.Clone(c.status), slices.Clone(c.found)
}

// All returns the positions whose keys begin with a prefix.
func (p *Positions) All(prefix string) map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := maps.Clone(p.data.At)
	maps.DeleteFunc(out, func(key, _ string) bool { return !strings.HasPrefix(key, prefix) })
	return out
}

// SetNew stores positions that are not there yet.
func (p *Positions) SetNew(at map[string]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for key, v := range at {
		if p.data.At[key] == "" {
			p.data.At[key], p.dirty = v, true
		}
	}
}
