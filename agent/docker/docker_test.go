package docker

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// serve starts a fake engine on a socket.
func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	c := New(engine(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("the agent must only read: %s %s", r.Method, r.URL)
		}
		h(w, r)
	}))
	t.Cleanup(c.http.CloseIdleConnections)
	return c
}

func engine(t *testing.T, h http.HandlerFunc) (socket string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "kz") // the path of a socket must be short
	require.NoError(t, err)
	socket = filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", socket)
	require.NoError(t, err)
	srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: h}}
	srv.Start()
	t.Cleanup(func() { srv.Close(); _ = os.RemoveAll(dir) })
	return socket
}

func TestActor(t *testing.T) {
	var calls []string
	a := NewActor(engine(t, func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/containers/abc/start":
			w.WriteHeader(http.StatusNotModified) // it runs already
		case "/containers/abc/stop", "/containers/abc/restart":
			w.WriteHeader(http.StatusNoContent)
		case "/containers/bad/start":
			w.WriteHeader(500)
			_, _ = io.WriteString(w, `{"message":"port is already allocated"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(a.http.CloseIdleConnections)
	for _, kind := range []string{"start", "stop", "restart"} {
		require.NoError(t, a.Do(t.Context(), "abc", kind))
	}
	require.ErrorContains(t, a.Do(t.Context(), "bad", "start"), "port is already allocated")
	require.ErrorIs(t, a.Do(t.Context(), "gone", "stop"), ErrNotFound)
	made := len(calls)
	for _, kind := range []string{"kill", "", "../abc/exec", "Start"} {
		require.Error(t, a.Do(t.Context(), "abc", kind))
	}
	require.Len(t, calls, made, "nothing else reaches the engine")
}

func TestStoppedInPodman(t *testing.T) {
	version, own := `{"Version":"6.2.1","Components":[{"Name":"Podman Engine"}]}`, 0
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version":
			_, _ = io.WriteString(w, version)
		case "/containers/up/json":
			_, _ = io.WriteString(w, `{"State":{"Status":"running"}}`)
		case "/containers/down/json", "/containers/old/json":
			_, _ = io.WriteString(w, `{"State":{"Status":"exited","ExitCode":137}}`)
		case "/v4.0.0/libpod/containers/down/json":
			own++
			_, _ = io.WriteString(w, `{"State":{"Status":"exited","ExitCode":137,"StoppedByUser":true}}`)
		default:
			w.WriteHeader(400)
		}
	})
	_, err := c.Version(t.Context())
	require.NoError(t, err)
	for id, stopped := range map[string]bool{"up": false, "down": true, "old": false} {
		d, err := c.Inspect(t.Context(), id)
		require.NoError(t, err)
		require.Equal(t, stopped, d.State.StoppedByUser, id)
	}
	require.Equal(t, 1, own)

	version = `{"Version":"29.1.0","Components":[{"Name":"Engine"}]}`
	_, err = c.Version(t.Context())
	require.NoError(t, err)
	_, err = c.Inspect(t.Context(), "down")
	require.NoError(t, err)
	require.Equal(t, 1, own, "Docker is not asked")
}

func TestListAndInspect(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version":
			_, _ = io.WriteString(w, `{"Version":"29.1.0"}`)
		case "/containers/json":
			require.Equal(t, "1", r.URL.Query().Get("all"))
			_, _ = io.WriteString(w, `[{"Id":"abc","Names":["/web/db","/db"],"Image":"postgres:17","State":"running","Ports":[{"IP":"0.0.0.0","PrivatePort":5432,"PublicPort":5432,"Type":"tcp"}],"NetworkSettings":{"Networks":{"app":{}}}}]`)
		case "/containers/abc/json":
			_, _ = io.WriteString(w, `{"RestartCount":3,"State":{"ExitCode":137,"OOMKilled":true,"StartedAt":"2026-01-02T03:04:05.6Z","FinishedAt":"0001-01-01T00:00:00Z","Health":{"Status":"unhealthy"}},"Config":{"Tty":true},"HostConfig":{"Memory":1024,"RestartPolicy":{"Name":"always"}}}`)
		case "/containers/gone/json":
			w.WriteHeader(404)
		default:
			w.WriteHeader(500)
			_, _ = io.WriteString(w, `{"message":"broken"}`)
		}
	})
	v, err := c.Version(t.Context())
	require.NoError(t, err)
	require.Equal(t, "29.1.0", v)
	list, err := c.List(t.Context())
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "db", list[0].Name())
	require.Contains(t, list[0].NetworkSettings.Networks, "app")
	d, err := c.Inspect(t.Context(), "abc")
	require.NoError(t, err)
	require.EqualValues(t, 3, d.RestartCount)
	require.True(t, d.State.OOMKilled)
	require.Equal(t, "unhealthy", d.State.Health.Status)
	_, err = c.Inspect(t.Context(), "gone")
	require.ErrorIs(t, err, ErrNotFound)
	_, err = c.Inspect(t.Context(), "bad")
	require.EqualError(t, err, "docker answered 500: broken")

	_, err = New(filepath.Join(t.TempDir(), "no.sock")).Version(t.Context())
	require.Error(t, err)
	require.NotContains(t, err.Error(), "http://")
}

func TestStats(t *testing.T) {
	var s Stats
	require.NoError(t, json.Unmarshal([]byte(`{"read":"2026-01-02T03:04:05Z","cpu_stats":{"cpu_usage":{"total_usage":5}},"memory_stats":{"usage":100,"limit":500,"stats":{"inactive_file":30}},
		"networks":{"eth0":{"rx_bytes":1,"tx_bytes":2}},"blkio_stats":{"io_service_bytes_recursive":[{"op":"read","value":7},{"op":"Write","value":8},{"op":"write","value":1},{"op":"Total","value":99}]}}`), &s))
	require.EqualValues(t, 70, s.Memory())
	read, written := s.Disk()
	require.EqualValues(t, 7, read)
	require.EqualValues(t, 9, written)
	s.MemoryStats.Stats = map[string]uint64{"total_inactive_file": 40, "inactive_file": 30} // cgroup v1
	require.EqualValues(t, 60, s.Memory())
	s.MemoryStats.Stats = map[string]uint64{"inactive_file": 300}
	require.EqualValues(t, 100, s.Memory())
}

func frame(stream byte, text string) []byte {
	head := []byte{stream, 0, 0, 0, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(head[4:], uint32(len(text)))
	return append(head, text...)
}

func TestLogs(t *testing.T) {
	const at = "2026-01-02T03:04:05.000000006Z "
	var body []byte
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "1767323045.000000006", r.URL.Query().Get("since"))
		require.Equal(t, "true", r.URL.Query().Get("follow"))
		_, _ = w.Write(body)
	})
	read := func(tty bool) (out []Line, err error) {
		err = c.Logs(t.Context(), "abc", tty, true, time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC), func(l Line) error {
			require.Equal(t, 6, l.Time.Nanosecond())
			l.Time = time.Time{}
			out = append(out, l)
			return nil
		})
		return out, err
	}
	body = bytes.Join([][]byte{frame(1, at+"hello\n"), frame(2, at+"long "), frame(2, at+"line\n"), frame(1, at+"\n"), frame(1, "no time\n")}, nil)
	lines, err := read(false)
	require.NoError(t, err)
	require.Equal(t, []Line{{Text: "hello"}, {Stderr: true, Text: "long ", Partial: true}, {Stderr: true, Text: "line"}, {}}, lines)

	body = body[:len(body)-3]
	_, err = read(false)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	body = []byte("plain text of a terminal")
	_, err = read(false)
	require.ErrorContains(t, err, "unknown format")

	body = []byte(at + "one\r\n" + at + "two\r\n")
	lines, err = read(true)
	require.NoError(t, err)
	require.Equal(t, []Line{{Text: "one"}, {Text: "two"}}, lines)

	body = frame(1, at+"x\n")
	stop := errors.New("stop")
	err = c.Logs(t.Context(), "abc", false, true, time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC), func(Line) error { return stop })
	require.ErrorIs(t, err, stop)
}

func TestLastLine(t *testing.T) {
	const at = "2026-01-02T03:04:05.000000006Z "
	stderr := ""
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		require.Empty(t, r.URL.Query().Get("follow"))
		if r.URL.Query().Get("stdout") == "1" {
			_, _ = w.Write(append(frame(1, at+"bye\n"), frame(1, at+"\n")...))
		} else if stderr != "" {
			_, _ = w.Write(frame(2, at+stderr))
		}
	})
	line, err := c.LastLine(t.Context(), "abc", false)
	require.NoError(t, err)
	require.Equal(t, "bye", line)
	stderr = "boom\n"
	line, err = c.LastLine(t.Context(), "abc", false)
	require.NoError(t, err)
	require.Equal(t, "boom", line)
}

func TestEvents(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		require.JSONEq(t, `{"type":["container"],"event":["die"]}`, r.URL.Query().Get("filters"))
		_, _ = io.Copy(w, strings.NewReader(`{"Action":"die","Actor":{"ID":"a"}}{"Action":"die","Actor":{"ID":"b"}}`))
	})
	got, ready := []string{}, false
	err := c.Events(t.Context(), []string{"die"}, func() { ready = true }, func(e Event) { got = append(got, e.Actor.ID) })
	require.ErrorIs(t, err, io.EOF)
	require.True(t, ready)
	require.Equal(t, []string{"a", "b"}, got)
}
