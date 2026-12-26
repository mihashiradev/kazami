package logs

import (
	"bufio"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// headBytes at the beginning of a file tell it from the others: a rotation gives its name to another one.
	headBytes = 1024
	// headEnough is too much to be the same in two logs by chance.
	headEnough = 32
	// waitNew is how long the old file is read after the rotation if nobody writes to the new one: a
	// program keeps the old one open until it is told.
	waitNew = time.Minute
	// A file is not read further than this behind its end.
	maxBehind = 256 << 20
	keepOf    = 16 << 20
)

// place is how far a file has been read, and which file it was.
type place struct {
	at   int64
	n    int    // bytes of the head
	head uint64 // their hash
}

func (p place) String() string { return fmt.Sprintf("%d %d %x", p.at, p.n, p.head) }

// parsePlace reads a position. An older agent kept only the first number.
func parsePlace(s string) (p place, ok bool) {
	parts := strings.Fields(s)
	if len(parts) != 1 && len(parts) != 3 {
		return p, false
	}
	var err error
	if p.at, err = strconv.ParseInt(parts[0], 10, 64); err != nil || p.at < 0 {
		return place{}, false
	}
	if len(parts) == 3 {
		var wrong error
		p.n, err = strconv.Atoi(parts[1])
		if p.head, wrong = strconv.ParseUint(parts[2], 16, 64); err != nil || wrong != nil || p.n < 0 || p.n > headBytes {
			return place{}, false
		}
	}
	return p, true
}

func headOf(f io.ReaderAt, n int) uint64 {
	if n == 0 {
		return 0
	}
	raw := make([]byte, n)
	got, _ := f.ReadAt(raw, 0)
	h := fnv.New64a()
	_, _ = h.Write(raw[:got])
	return h.Sum64()
}

// fits reports whether this is the file of the place.
func (p place) fits(f io.ReaderAt, size int64) bool {
	return size >= p.at && size >= int64(p.n) && (p.n == 0 || headOf(f, p.n) == p.head)
}

// source is where a tail finds its file.
type source interface {
	open() (*os.File, error)
	stat() (fs.FileInfo, error)
	// begin tells from where a file that has come under this name is read. first is true for the first
	// one since the start.
	begin(f *os.File, info fs.FileInfo, first bool) (int64, error)
	// part finds the file of a place under another name, nil if there is none.
	part(p place) (*os.File, fs.FileInfo)
}

// tail follows a text file and does not lose it when it is replaced or cut off.
type tail struct {
	source
	f    *os.File
	info fs.FileInfo
	pos  place
	// live means that everything had been read before, so what comes now is new.
	live     bool
	opened   bool      // a moment ago
	replaced time.Time // when another file was seen under the name
	// The file that was here before, and how far it was read.
	before    fs.FileInfo
	beforePos place
	behind    time.Time // when a part was left out
}

// state is what a reading has ended with.
type state int

const (
	drained state = iota // everything was read
	more                 // the budget is over
	paused               // take wants no more lines now
)

// Every complete line goes to take, with the place after it. partial is true for a piece of a very long
// one. Nothing more is read when it returns false, and this line will come again.
type take func(line string, partial bool, mark place, live bool, changed time.Time) bool

func (t *tail) start(first bool) error {
	f, err := t.open()
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errNotFile
	}
	if err != nil {
		_ = f.Close()
		return err
	}
	at, err := t.begin(f, info, first)
	if err != nil {
		_ = f.Close()
		return err
	}
	t.adopt(f, info, at)
	return nil
}

var errNotFile = errors.New("it is not a file")

func (t *tail) adopt(f *os.File, info fs.FileInfo, at int64) {
	t.close()
	t.f, t.info, t.pos, t.live, t.replaced = f, info, place{at: min(at, info.Size())}, info.Size() == 0, time.Time{}
	t.opened = true
	t.know()
}

// know remembers the head of the file as far as it has been read.
func (t *tail) know() {
	if n := int(min(t.pos.at, headBytes)); n > t.pos.n {
		t.pos.n, t.pos.head = n, headOf(t.f, n)
	}
}

func (t *tail) close() {
	if t.f != nil {
		_ = t.f.Close()
		t.f = nil
	}
}

// poll reads what has been added.
func (t *tail) poll(in *bufio.Reader, budget int64, fn take) (is state, err error) {
	if t.f == nil {
		if err := t.start(true); err != nil {
			return drained, err
		}
	}
	own, err := t.f.Stat()
	if err != nil {
		return drained, err
	}
	changed := own.Size() != t.info.Size() || !own.ModTime().Equal(t.info.ModTime())
	if own.Size() < t.pos.at || changed && !t.pos.fits(t.f, own.Size()) { // it was cut off or written anew
		at, err := t.begin(t.f, own, false)
		if err != nil {
			return drained, err
		}
		t.before, t.beforePos = own, t.pos
		if whole, info := t.part(t.pos); whole != nil { // the copy also has what came between the last look and the cut
			t.adopt(whole, info, t.pos.at)
			own = info
		} else {
			t.pos = place{at: at}
			t.know()
		}
		t.live = true
	}
	t.info = own
	if own.Size() > t.pos.at {
		if is, err = t.read(in, own, budget, false, fn); is != drained || err != nil {
			return is, err
		}
	}
	t.live = true
	now, err := t.stat()
	if err != nil || os.SameFile(now, t.info) {
		t.replaced = time.Time{}
		return drained, nil //nolint:nilerr // it is being replaced, or it was deleted: the owner of the tail looks after that
	}
	if t.replaced.IsZero() {
		t.replaced = time.Now()
	}
	if now.Size() == 0 && time.Since(t.replaced) < waitNew {
		return drained, nil
	}
	if is, err = t.finish(in, budget, fn); is != drained || err != nil {
		return is, err
	}
	t.before, t.beforePos = t.info, t.pos
	if err := t.start(false); err != nil || t.info.Size() <= t.pos.at {
		return drained, err
	}
	return more, nil
}

// finish reads the rest of a file to which nobody will write any more.
func (t *tail) finish(in *bufio.Reader, budget int64, fn take) (state, error) {
	info, err := t.f.Stat()
	if err != nil || info.Size() <= t.pos.at {
		return drained, err
	}
	t.info = info
	return t.read(in, info, budget, true, fn)
}

// read gives lines to fn. The last one may be not finished yet, it is read only if the file is.
func (t *tail) read(in *bufio.Reader, info fs.FileInfo, budget int64, whole bool, fn take) (is state, err error) {
	defer func() { t.live = is == drained }()
	if info.Size()-t.pos.at > maxBehind {
		t.pos.at, t.behind = info.Size()-keepOf, time.Now()
		if t.pos.at, err = lineAfter(t.f, t.pos.at); err != nil {
			return drained, err
		}
	}
	if _, err := t.f.Seek(t.pos.at, io.SeekStart); err != nil {
		return drained, err
	}
	in.Reset(io.LimitReader(t.f, info.Size()-t.pos.at)) // what comes meanwhile waits for the next time
	for left := budget; left > 0; {
		raw, err := in.ReadSlice('\n')
		partial := errors.Is(err, bufio.ErrBufferFull)
		if err != nil && !partial {
			if !errors.Is(err, io.EOF) {
				return drained, err
			}
			if !whole || len(raw) == 0 {
				return drained, nil
			}
		}
		next := t.pos
		next.at += int64(len(raw))
		if n := int(min(next.at, headBytes)); n > next.n {
			next.n, next.head = n, headOf(t.f, n)
		}
		if !fn(strings.TrimRight(string(raw), "\r\n"), partial, next, t.live, info.ModTime()) {
			return paused, nil
		}
		t.pos = next
		left -= int64(len(raw))
	}
	return more, nil
}

// lineAfter returns where the next line begins.
func lineAfter(f io.ReaderAt, at int64) (int64, error) {
	raw := make([]byte, 64<<10)
	n, err := f.ReadAt(raw, at)
	if err != nil && !errors.Is(err, io.EOF) {
		return at, err
	}
	if i := strings.IndexByte(string(raw[:n]), '\n'); i >= 0 {
		return at + int64(i) + 1, nil
	}
	return at, nil
}
