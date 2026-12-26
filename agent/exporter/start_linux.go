//go:build amd64 || arm64 || arm

package exporter

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	self     = "/proc/self/exe"
	sharedFS = "/dev/shm" // in the memory, also in a container that is read-only
	opening  = 5 * time.Second
)

func (t Target) port() string {
	_, port, _ := net.SplitHostPort(t.Addr)
	return port
}

// direct makes a client that connects only to one address.
func direct(network, address string) *http.Client {
	var d net.Dialer
	return &http.Client{Transport: &http.Transport{
		Proxy: nil, MaxIdleConns: 1, IdleConnTimeout: time.Minute,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return d.DialContext(ctx, network, address) },
	}}
}

// start runs an exporter that knows the databases of the list.
func start(path string, k kind, list []Target, log *slog.Logger) (_ *process, err error) {
	config, err := inMemory(k.config(list))
	if err != nil {
		return nil, err
	}
	defer func() { _ = config.Close() }()
	var ports []string
	for _, t := range list {
		if !slices.Contains(ports, t.port()) {
			ports = append(ports, t.port())
		}
	}
	p := newProcess()
	defer func() {
		if err != nil {
			p.clean()
		}
	}()
	args, env, own := slices.Clone(k.args), []string{"GOMEMLIMIT=48MiB", "GOMAXPROCS=2", "GOGC=50"}, "0"
	var socket *os.File
	if k.port {
		if own, err = freePort(); err != nil {
			return nil, err
		}
		address := net.JoinHostPort("127.0.0.1", own)
		p.client, p.base, p.secret = direct("tcp", address), "http://exporter", rand.Text()
		args = append(args, "--web.listen-address="+address, "--basic-auth-username="+p.user)
		// It does not start if it may not read the certificates of the machine. It does not need them, so
		// it gets an empty file in the place of the socket.
		env = append(env, "REDIS_EXPORTER_BASIC_AUTH_PASSWORD="+p.secret, "SSL_CERT_FILE=/proc/self/fd/3", "SSL_CERT_DIR=/nonexistent")
		if socket, err = inMemory(nil); err != nil {
			return nil, err
		}
	} else {
		dir, err := os.MkdirTemp(sharedFS, "kazami-agent-")
		if err != nil {
			return nil, err
		}
		p.clean = func() { _ = os.RemoveAll(dir) }
		name := filepath.Join(dir, "exporter.sock")
		l, err := net.ListenUnix("unix", &net.UnixAddr{Name: name, Net: "unix"})
		if err != nil {
			return nil, err
		}
		l.SetUnlinkOnClose(false)
		socket, err = l.File()
		_ = l.Close() // the exporter has the other end of it
		if err != nil {
			return nil, err
		}
		p.client, p.base = direct("unix", name), "http://exporter"
	}
	defer func() { _ = socket.Close() }()

	logs, theirs, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(self, slices.Concat([]string{GuardCommand, strings.Join(ports, ","), own, path}, args)...) //nolint:gosec,noctx // the agent itself; stop ends it
	cmd.Env, cmd.Dir = env, "/"
	cmd.Stdout, cmd.Stderr, cmd.ExtraFiles = theirs, theirs, []*os.File{socket, config}
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL, Setpgid: true}
	started := make(chan error)
	go func() {
		// The kernel ends the exporter together with the thread that has started it.
		runtime.LockOSThread()
		err := cmd.Start()
		_ = theirs.Close()
		started <- err
		if err == nil {
			_ = cmd.Wait()
			close(p.done)
		}
	}()
	if err := <-started; err != nil {
		_ = logs.Close()
		return nil, err
	}
	p.pid = cmd.Process.Pid
	p.kill = func(s syscall.Signal) { _ = cmd.Process.Signal(s) }
	go func() { defer func() { _ = logs.Close() }(); p.listen(logs, log) }()
	if err := p.opened(k.port); err != nil {
		p.kill(syscall.SIGKILL)
		<-p.done
		return nil, err
	}
	return p, nil
}

// opened waits until the exporter answers, because the first reading comes at once.
func (p *process) opened(port bool) error {
	for end := time.Now().Add(opening); ; time.Sleep(20 * time.Millisecond) {
		if p.dead() {
			time.Sleep(lateWords)
			return fmt.Errorf("it has stopped at once: %s", p.lastWords())
		}
		if !port { // a request waits in the socket of the agent, but the guard may still fail
			if comm, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", p.pid)); err == nil && len(comm) > 0 && !strings.HasPrefix(string(comm), self) {
				return nil
			}
		} else if c, err := p.client.Get(p.base + "/health"); err == nil { //nolint:noctx // it is on this machine
			_ = c.Body.Close()
			return nil
		}
		if time.Now().After(end) {
			return errors.New("it does not open its port")
		}
	}
}

// inMemory makes a file that is nowhere on a disk.
func inMemory(raw []byte) (*os.File, error) {
	fd, err := unix.MemfdCreate("exporter", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "exporter")
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func freePort() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // it is closed at once
	if err != nil {
		return "", err
	}
	defer func() { _ = l.Close() }()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port), nil
}
