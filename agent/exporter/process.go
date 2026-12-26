package exporter

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// GuardCommand is the hidden command of the agent that becomes an exporter.
const GuardCommand = "exporter-guard"

const (
	maxLine = 16 << 10 // of the log of an exporter
	maxSaid = 200      // databases whose last words are kept
	calm    = 3 * time.Second
)

// process is a running exporter.
type process struct {
	client  *http.Client
	base    string
	user    string
	secret  string
	started time.Time
	done    chan struct{}
	pid     int
	kill    func(syscall.Signal)
	clean   func()

	mu    sync.Mutex
	words string
	by    map[string]spoken
}

type spoken struct {
	at   time.Time
	text string
}

func hash(parts ...string) uint64 {
	h := sha256.New()
	for _, p := range parts {
		_, _ = fmt.Fprintf(h, "%q", p)
	}
	return binary.BigEndian.Uint64(h.Sum(nil))
}

func (p *process) dead() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *process) stop() {
	p.kill(syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(calm):
		p.kill(syscall.SIGKILL)
		<-p.done
	}
	p.client.CloseIdleConnections()
	p.clean()
}

// listen keeps the last words of an exporter about every database. They stay on the machine.
func (p *process) listen(from io.Reader, log *slog.Logger) {
	r := bufio.NewReaderSize(from, maxLine)
	for {
		line, err := r.ReadSlice('\n')
		text := string(line)
		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = r.ReadSlice('\n')
		}
		if text = strings.TrimSpace(text); text != "" {
			log.Debug("the exporter says", "text", text)
			var one struct{ Target, Err, Msg string }
			_ = json.Unmarshal([]byte(text), &one) // a panic is not JSON
			p.mu.Lock()
			p.words = text
			if one.Target != "" && one.Err != "" {
				if len(p.by) >= maxSaid {
					clear(p.by)
				}
				p.by[one.Target] = spoken{time.Now(), one.Err}
			}
			p.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (p *process) lastWords() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.words[:min(len(p.words), 500)]
}

// why finds what an exporter has said about a database since a moment. The log may be a little late.
func (p *process) why(target string, since time.Time, wait time.Duration) error {
	for end := time.Now().Add(wait); ; time.Sleep(20 * time.Millisecond) {
		p.mu.Lock()
		one, ok := p.by[target]
		p.mu.Unlock()
		if ok && !one.at.Before(since) {
			return reason(one.text)
		}
		if time.Now().After(end) {
			return nil
		}
	}
}

func (p *process) get(ctx context.Context, path string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+path, nil)
	if err != nil {
		return nil, ErrFailed
	}
	if until, ok := ctx.Deadline(); ok {
		req.Header.Set("X-Prometheus-Scrape-Timeout-Seconds", strconv.FormatFloat(time.Until(until).Seconds(), 'f', 2, 64))
	}
	if p.secret != "" {
		req.SetBasicAuth(p.user, p.secret)
	}
	res, err := p.client.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, ErrTimeout
		}
		return nil, ErrFailed
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	switch {
	case err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, ErrTimeout
	case err != nil, res.StatusCode != http.StatusOK:
		return nil, ErrFailed
	case int64(len(raw)) > limit:
		return nil, ErrTooBig
	}
	return raw, nil
}

func newProcess() *process {
	return &process{user: "kazami", started: time.Now(), done: make(chan struct{}), by: map[string]spoken{}, clean: func() {}}
}
