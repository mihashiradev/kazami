package logs

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// Positions remembers how far every log has been read.
type Positions struct {
	path string

	mu    sync.Mutex
	dirty bool
	data  struct {
		// Since is when the hub turned logs on for the first time. What was written earlier is not sent.
		Since time.Time         `json:"since"`
		At    map[string]string `json:"at"`
	}
}

// OpenPositions reads the file, an empty path keeps everything in the memory only.
func OpenPositions(path string) (*Positions, error) {
	p := &Positions{path: path}
	p.data.At = map[string]string{}
	if path == "" {
		return p, nil
	}
	raw, err := os.ReadFile(path) //nolint:gosec // our own file
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &p.data) != nil || p.data.At == nil {
		// A broken file costs a repetition or a gap, but not the work of the agent.
		p.data.At = map[string]string{}
	}
	return p, nil
}

// Begin sets the first moment that is collected, once.
func (p *Positions) Begin(now time.Time) time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.data.Since.IsZero() {
		p.data.Since, p.dirty = now, true
	}
	return p.data.Since
}

// Get returns a position, empty if there is none.
func (p *Positions) Get(key string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.data.At[key]
}

// Time returns a position that is a time, zero if there is none.
func (p *Positions) Time(key string) time.Time {
	ns, err := strconv.ParseInt(p.Get(key), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

// Set stores positions of data that cannot be lost any more.
func (p *Positions) Set(at map[string]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	maps.Copy(p.data.At, at)
	p.dirty = p.dirty || len(at) > 0
}

// Keep forgets the positions for which fn is false.
func (p *Positions) Keep(fn func(key string) bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for key := range p.data.At {
		if !fn(key) {
			delete(p.data.At, key)
			p.dirty = true
		}
	}
}

// Save writes the file if something has changed.
func (p *Positions) Save() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.dirty || p.path == "" {
		return nil
	}
	raw, err := json.Marshal(p.data)
	if err != nil {
		return err
	}
	if err := WriteFile(p.path, raw); err != nil {
		return err
	}
	p.dirty = false
	return nil
}

// WriteFile replaces a file so that a crash leaves either the old or the new one.
func WriteFile(path string, raw []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
