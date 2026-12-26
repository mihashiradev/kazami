// Package docker reads containers through the Docker socket. The client can only send GET
// requests, so it cannot change anything. Changes are possible only with an Actor.
package docker

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// maxAnswer protects the memory of the agent.
const maxAnswer = 32 << 20

// ErrNotFound means that there is no such container any more.
var ErrNotFound = errors.New("no such container")

// Client talks to the Docker engine or to Podman.
type Client struct {
	http   *http.Client
	podman atomic.Bool // set by Version
}

// New makes a client. Nothing is connected yet.
func New(socket string) *Client {
	return &Client{http: &http.Client{Transport: &http.Transport{
		DialContext: dial(socket), MaxIdleConnsPerHost: 8, IdleConnTimeout: time.Minute, ResponseHeaderTimeout: time.Minute,
	}}}
}

func dial(socket string) func(ctx context.Context, _, _ string) (net.Conn, error) {
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", socket)
	}
}

// get is the only way of a Client to the engine.
func (c *Client) get(ctx context.Context, path string, query url.Values) (*http.Response, error) {
	// The address without a version means the newest API that the engine has.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker"+path+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, plain(err)
	}
	if res.StatusCode == http.StatusOK {
		return res, nil
	}
	defer func() { _ = res.Body.Close() }()
	return nil, refusal(res)
}

// plain drops the address from an error of a request: it says nothing.
func plain(err error) error {
	var addr *url.Error
	if errors.As(err, &addr) {
		return addr.Err
	}
	return err
}

// refusal reads why the engine did not do what it was asked.
func refusal(res *http.Response) error {
	if res.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	var body struct{ Message string }
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if json.Unmarshal(raw, &body) != nil {
		body.Message = strings.TrimSpace(string(raw))
	}
	return fmt.Errorf("docker answered %d: %s", res.StatusCode, body.Message)
}

func (c *Client) json(ctx context.Context, path string, query url.Values, out any) error {
	res, err := c.get(ctx, path, query)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	return json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(out)
}

// Version returns the version of the engine and finds out whether it is Podman.
func (c *Client) Version(ctx context.Context) (string, error) {
	var v struct {
		Version    string
		Components []struct{ Name string }
	}
	err := c.json(ctx, "/version", nil, &v)
	c.podman.Store(slices.ContainsFunc(v.Components, func(one struct{ Name string }) bool { return strings.HasPrefix(one.Name, "Podman") }))
	return v.Version, err
}

// Summary is a line of the list of containers.
type Summary struct {
	ID              string `json:"Id"`
	Names           []string
	Image, ImageID  string
	State, Status   string
	Created         int64 // seconds
	Labels          map[string]string
	Ports           []Port
	NetworkSettings struct{ Networks map[string]Network }
	// Pod is set only by Kubernetes, see the package kube.
	Pod *Pod `json:"-"`
}

// Pod is where a container of Kubernetes works.
type Pod struct {
	Name, Namespace string
	Program         string // that it belongs to
	Container       string // the id by which the machine knows it, empty until it starts
}

// Network is the place of a container in a network.
type Network struct {
	IPAddress, GlobalIPv6Address string
}

// Port is a port of a container.
type Port struct {
	IP          string
	PrivatePort uint32
	PublicPort  uint32
	Type        string
}

// Name returns the name without the slash.
func (s Summary) Name() string {
	for _, n := range s.Names {
		// Names with another slash are old links from other containers.
		if n = strings.TrimPrefix(n, "/"); !strings.Contains(n, "/") {
			return n
		}
	}
	return s.ID[:min(12, len(s.ID))]
}

// List returns all containers, also those that do not run.
func (c *Client) List(ctx context.Context) ([]Summary, error) {
	var out []Summary
	return out, c.json(ctx, "/containers/json", url.Values{"all": {"1"}}, &out)
}

// Details is what the list does not tell.
type Details struct {
	RestartCount uint32
	State        struct {
		Status     string
		ExitCode   int32
		OOMKilled  bool
		StartedAt  time.Time
		FinishedAt time.Time
		Health     *struct{ Status string }
		// StoppedByUser is known to Podman only: it sends no event when somebody stops a container.
		StoppedByUser bool
	}
	Config     struct{ Tty bool }
	HostConfig struct {
		Memory        int64
		NetworkMode   string
		RestartPolicy struct{ Name string }
		LogConfig     struct{ Type string }
	}
}

// Inspect describes a container.
func (c *Client) Inspect(ctx context.Context, id string) (Details, error) {
	var out Details
	path := "/containers/" + url.PathEscape(id) + "/json"
	err := c.json(ctx, path, nil, &out)
	if err != nil || out.State.Status == "running" || !c.podman.Load() {
		return out, err
	}
	var own struct{ State struct{ StoppedByUser bool } }
	// Its own API needs a version, and the oldest one that Podman 4, 5 and 6 all know is 4.0.0.
	// Podman 3 refuses: then a stopped container looks like a failed one, but it is still seen.
	if c.json(ctx, "/v4.0.0/libpod"+path, nil, &own) == nil {
		out.State.StoppedByUser = own.State.StoppedByUser
	}
	return out, nil
}

// gatewayNet is the network that Swarm makes on every machine for the way out of its overlay networks.
const gatewayNet = "docker_gwbridge"

// Gateways returns the addresses of the tasks of Swarm in the network that the machine sees itself,
// by the id of the container. Their overlay networks are not visible from the machine.
func (c *Client) Gateways(ctx context.Context) (map[string]string, error) {
	var out struct {
		Containers map[string]struct{ IPv4Address string }
	}
	if err := c.json(ctx, "/networks/"+gatewayNet, nil, &out); err != nil {
		return nil, err
	}
	all := map[string]string{}
	for id, one := range out.Containers {
		all[id], _, _ = strings.Cut(one.IPv4Address, "/")
	}
	return all, nil
}

// Stats is one reading of the counters of a container.
type Stats struct {
	Read     time.Time `json:"read"`
	CPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
	} `json:"cpu_stats"`
	MemoryStats struct {
		Usage uint64            `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
	Networks   map[string]NetworkStats `json:"networks"`
	BlkioStats struct {
		IOServiceBytes []struct {
			Op    string `json:"op"`
			Value uint64 `json:"value"`
		} `json:"io_service_bytes_recursive"`
	} `json:"blkio_stats"`
}

// NetworkStats counts what has gone through one network.
type NetworkStats struct {
	RxBytes uint64 `json:"rx_bytes"`
	TxBytes uint64 `json:"tx_bytes"`
}

// Memory returns the memory without the file cache, as "docker stats" does.
func (s Stats) Memory() uint64 {
	for _, name := range []string{"total_inactive_file", "inactive_file"} { // cgroup v1 and v2
		if v, ok := s.MemoryStats.Stats[name]; ok && v < s.MemoryStats.Usage {
			return s.MemoryStats.Usage - v
		}
	}
	return s.MemoryStats.Usage
}

// Disk returns bytes read and written.
func (s Stats) Disk() (read, written uint64) {
	for _, e := range s.BlkioStats.IOServiceBytes {
		switch strings.ToLower(e.Op) {
		case "read":
			read += e.Value
		case "write":
			written += e.Value
		}
	}
	return read, written
}

// Stats reads the counters once.
func (c *Client) Stats(ctx context.Context, id string) (Stats, error) {
	var out Stats
	// Without one-shot the engine makes a second reading a second later.
	return out, c.json(ctx, "/containers/"+url.PathEscape(id)+"/stats", url.Values{"stream": {"false"}, "one-shot": {"true"}}, &out)
}

// Event is something that has happened to a container.
type Event struct {
	Action string
	Actor  struct{ ID string }
}

// Events calls fn for every event until ctx is done or the connection breaks. ready is called
// once the engine has accepted the request: nothing is missed after that.
func (c *Client) Events(ctx context.Context, actions []string, ready func(), fn func(Event)) error {
	filters, err := json.Marshal(map[string][]string{"type": {"container"}, "event": actions})
	if err != nil {
		return err
	}
	res, err := c.get(ctx, "/events", url.Values{"filters": {string(filters)}})
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	ready()
	dec := json.NewDecoder(res.Body)
	for {
		var e Event
		if err := dec.Decode(&e); err != nil {
			return err
		}
		fn(e)
	}
}

// Line is a piece of the log of a container. A long line comes in several pieces.
type Line struct {
	Time    time.Time
	Stderr  bool
	Text    string
	Partial bool // the line goes on in the next piece of the same stream
}

// maxFrame is far above the 16 KB that the engine puts into one piece.
const maxFrame = 1 << 20

// Logs calls fn for every line after since. With follow it goes on until the container stops.
func (c *Client) Logs(ctx context.Context, id string, tty, follow bool, since time.Time, fn func(Line) error) error {
	q := url.Values{"stdout": {"1"}, "stderr": {"1"}, "timestamps": {"1"}, "follow": {strconv.FormatBool(follow)}}
	if !since.IsZero() {
		q.Set("since", fmt.Sprintf("%d.%09d", since.Unix(), since.Nanosecond()))
	}
	return c.logs(ctx, id, tty, q, fn)
}

// LastLine returns the last line that is not empty: of stderr, or of everything if nothing was
// written there.
func (c *Client) LastLine(ctx context.Context, id string, tty bool) (string, error) {
	for _, stdout := range []string{"0", "1"} {
		last := ""
		q := url.Values{"stdout": {stdout}, "stderr": {"1"}, "timestamps": {"1"}, "tail": {"5"}}
		err := c.logs(ctx, id, tty, q, func(l Line) error {
			if strings.TrimSpace(l.Text) != "" {
				last = l.Text
			}
			return nil
		})
		if err != nil || last != "" {
			return last, err
		}
	}
	return "", nil
}

func (c *Client) logs(ctx context.Context, id string, tty bool, q url.Values, fn func(Line) error) error {
	res, err := c.get(ctx, "/containers/"+url.PathEscape(id)+"/logs", q)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	in := bufio.NewReaderSize(res.Body, 32<<10)
	if tty {
		err = readPlain(in, fn)
	} else {
		err = readFrames(in, fn)
	}
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// lineOf splits the time off.
func lineOf(raw string, stderr bool) (Line, bool) {
	stamp, text, _ := strings.Cut(raw, " ")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return Line{}, false
	}
	whole := strings.HasSuffix(text, "\n")
	return Line{Time: at, Stderr: stderr, Text: strings.TrimRight(text, "\r\n"), Partial: !whole}, true
}

// readPlain reads the log of a container with a terminal.
func readPlain(in *bufio.Reader, fn func(Line) error) error {
	for {
		raw, err := in.ReadString('\n')
		if len(raw) > maxFrame {
			raw = raw[:maxFrame] + "\n"
		}
		if l, ok := lineOf(raw, false); ok {
			l.Partial = false
			if err := fn(l); err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
	}
}

// readFrames reads frames: a byte with the stream, three zeros, the length and the text.
func readFrames(in *bufio.Reader, fn func(Line) error) error {
	var head [8]byte
	var buf []byte
	for {
		if _, err := io.ReadFull(in, head[:]); err != nil {
			return err
		}
		n := binary.BigEndian.Uint32(head[4:])
		if n > maxFrame || head[0] > 3 {
			return errors.New("the log has an unknown format")
		}
		if cap(buf) < int(n) {
			buf = make([]byte, n)
		}
		if _, err := io.ReadFull(in, buf[:n]); err != nil {
			return err
		}
		if l, ok := lineOf(string(buf[:n]), head[0] == 2); ok {
			if err := fn(l); err != nil {
				return err
			}
		}
	}
}
