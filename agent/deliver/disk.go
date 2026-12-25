package deliver

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	segmentSize = 4 << 20
	maxRecord   = 64 << 20
	idSize      = 26         // a ULID
	headSize    = 9 + idSize // length, checksum, flags, id
	suffix      = ".seg"

	// Flags of a record.
	flagReplay = 1
	flagSource = 2 // the id of a source goes before the body
)

// Disk keeps what the hub has not taken: a queue of files for every kind of data. All queues
// share one limit.
type Disk struct {
	dir   string
	limit int64

	mu     sync.Mutex
	size   int64
	queues map[string]*files
	// kinds are ordered by value: when the place ends, the first ones are deleted first.
	kinds   []string
	dropped uint64
}

// files is a queue. New records go to the end of the last file.
type files struct {
	list []*segment
	out  *os.File
	next uint64
	head *Batch // the oldest record, read but not deleted
	take int64  // its size
}

type segment struct {
	path       string
	size, read int64
	left       uint64 // records that are not taken
	old        bool   // from the previous run of the agent
}

// OpenDisk finds what is left from the previous run.
func OpenDisk(dir string, limit int64, kinds ...string) (*Disk, error) {
	d := &Disk{dir: dir, limit: limit, queues: map[string]*files{}, kinds: kinds}
	for _, kind := range kinds {
		q := &files{next: 1}
		d.queues[kind] = q
		if err := os.MkdirAll(filepath.Join(dir, kind), 0o700); err != nil {
			return nil, err
		}
		found, err := os.ReadDir(filepath.Join(dir, kind))
		if err != nil {
			return nil, err
		}
		for _, f := range found { // sorted by name
			seq, err := strconv.ParseUint(strings.TrimSuffix(f.Name(), suffix), 10, 64)
			if err != nil || !strings.HasSuffix(f.Name(), suffix) {
				continue
			}
			s := &segment{path: filepath.Join(dir, kind, f.Name()), old: true}
			if s.size, s.left, err = scan(s.path); err != nil {
				return nil, err
			}
			q.next = seq + 1
			if s.left == 0 {
				_ = os.Remove(s.path)
				continue
			}
			q.list = append(q.list, s)
			d.size += s.size
		}
	}
	for d.size > d.limit { // it has been made smaller
		d.dropOldest()
	}
	return d, nil
}

// scan counts whole records. The rest of a file is garbage if the machine lost its power.
func scan(path string) (size int64, records uint64, err error) {
	f, err := os.Open(path) //nolint:gosec // a file of our own directory
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()
	for {
		_, n, err := readRecord(f, size)
		if err != nil {
			return size, records, nil
		}
		size += n
		records++
	}
}

func readRecord(f io.ReaderAt, at int64) (*Batch, int64, error) {
	var head [headSize]byte
	if _, err := f.ReadAt(head[:], at); err != nil {
		return nil, 0, err
	}
	n := binary.LittleEndian.Uint32(head[:4])
	if n > maxRecord {
		return nil, 0, errors.New("a broken record")
	}
	body := make([]byte, n)
	if _, err := f.ReadAt(body, at+headSize); err != nil {
		return nil, 0, err
	}
	if checksum(head[8:], body) != binary.LittleEndian.Uint32(head[4:8]) {
		return nil, 0, errors.New("a broken record")
	}
	b := &Batch{ID: string(head[9:]), Body: body, Replay: head[8]&flagReplay != 0}
	if head[8]&flagSource != 0 && len(body) >= idSize {
		b.Source, b.Body = string(body[:idSize]), body[idSize:]
	}
	return b, headSize + int64(n), nil
}

func checksum(head, body []byte) uint32 {
	return crc32.Update(crc32.ChecksumIEEE(head), crc32.IEEETable, body)
}

// Append writes a batch to the end of a queue.
func (d *Disk) Append(kind string, b *Batch) error {
	body := b.Body
	if b.Source != "" {
		body = append([]byte(b.Source), b.Body...)
	}
	if len(b.ID) != idSize || b.Source != "" && len(b.Source) != idSize || len(body) > maxRecord {
		return errors.New("a batch of a wrong size")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	need := int64(headSize + len(body))
	for d.size+need > d.limit {
		if !d.dropOldest() {
			d.dropped++
			return errors.New("the batch is larger than the whole buffer")
		}
	}
	q := d.queues[kind]
	if q.out == nil || q.list[len(q.list)-1].size+need > segmentSize {
		if err := d.rotate(kind); err != nil {
			return err
		}
	}
	last := q.list[len(q.list)-1]
	rec := make([]byte, headSize, need)
	binary.LittleEndian.PutUint32(rec[:4], uint32(len(body))) //nolint:gosec // checked above
	if b.Replay {
		rec[8] |= flagReplay
	}
	if b.Source != "" {
		rec[8] |= flagSource
	}
	copy(rec[9:], b.ID)
	binary.LittleEndian.PutUint32(rec[4:8], checksum(rec[8:headSize], body))
	if _, err := q.out.WriteAt(append(rec, body...), last.size); err != nil {
		_ = q.out.Truncate(last.size) // the disk is full; half a record must not stay
		return err
	}
	last.size += need
	last.left++
	d.size += need
	return nil
}

func (d *Disk) rotate(kind string) error {
	q := d.queues[kind]
	path := filepath.Join(d.dir, kind, fmt.Sprintf("%012d%s", q.next, suffix))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600) //nolint:gosec // a file of our own directory
	if err != nil {
		return err
	}
	if q.out != nil {
		_ = q.out.Close()
	}
	q.out, q.next = f, q.next+1
	q.list = append(q.list, &segment{path: path})
	return nil
}

// Head returns the oldest batch of a queue without deleting it, nil if the queue is empty.
func (d *Disk) Head(kind string) *Batch {
	d.mu.Lock()
	defer d.mu.Unlock()
	q := d.queues[kind]
	for q.head == nil && len(q.list) > 0 {
		s := q.list[0]
		if s.left == 0 {
			d.remove(q, s)
			continue
		}
		f, err := os.Open(s.path)
		if err == nil {
			q.head, q.take, err = readRecord(f, s.read)
			_ = f.Close()
		}
		if err != nil {
			d.dropped += s.left
			d.remove(q, s)
			continue
		}
		q.head.Replay = q.head.Replay || s.old
	}
	return q.head
}

// Done deletes the batch that Head returned.
func (d *Disk) Done(kind string, b *Batch) {
	d.mu.Lock()
	defer d.mu.Unlock()
	q := d.queues[kind]
	if q.head != b { // it has been dropped to make place
		return
	}
	s := q.list[0]
	s.read += q.take
	s.left--
	q.head = nil
	if s.left == 0 {
		d.remove(q, s)
	}
}

func (d *Disk) remove(q *files, s *segment) {
	i := slices.Index(q.list, s)
	if i == 0 {
		q.head = nil
	}
	if i == len(q.list)-1 && q.out != nil {
		_ = q.out.Close()
		q.out = nil
	}
	q.list = slices.Delete(q.list, i, i+1)
	d.size -= s.size
	_ = os.Remove(s.path) // if it stays, the hub gets the data twice, which is harmless
}

// dropOldest deletes the oldest file of the least valuable kind.
func (d *Disk) dropOldest() bool {
	for _, kind := range d.kinds {
		if q := d.queues[kind]; len(q.list) > 0 {
			d.dropped += q.list[0].left
			d.remove(q, q.list[0])
			return true
		}
	}
	return false
}

// Stats returns the size of all queues and the number of batches lost because there was no place.
func (d *Disk) Stats() (size int64, dropped uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.size, d.dropped
}

// Close closes the files.
func (d *Disk) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, q := range d.queues {
		if q.out != nil {
			_ = q.out.Close()
			q.out = nil
		}
	}
}
