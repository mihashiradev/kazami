//go:build amd64 || arm64 || arm

package exporter

import (
	"debug/elf"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

const escapeEnv = "KAZAMI_TEST_ESCAPE"

// The test program is also the guard, and the exporter that wants to escape.
func TestMain(m *testing.M) {
	switch {
	case len(os.Args) > 1 && os.Args[1] == GuardCommand:
		fmt.Fprintln(os.Stderr, Guard(os.Args[2:]))
		os.Exit(1)
	case os.Getenv(escapeEnv) != "":
		os.Exit(escape(os.Getenv(escapeEnv)))
	}
	os.Exit(m.Run())
}

// escape tries everything that an exporter must not be able to do, and what it has to.
func escape(own string) (code int) {
	must := func(name string, want bool, err error) {
		if (err == nil) != want {
			code = 1
			fmt.Printf("%s: %v\n", name, err)
		}
	}
	dial := func(network, address string) error {
		c, err := net.DialTimeout(network, address, time.Second)
		if err == nil {
			_ = c.Close()
		}
		return err
	}
	read := func(path string) error { _, err := os.ReadFile(path); return err }
	parent := os.Getppid()
	must("its listener", true, func() error { _, err := net.FileListener(os.NewFile(3, "listener")); return err }())
	must("its file", true, read("/proc/self/fd/4"))
	must("its database", true, dial("tcp", "127.0.0.1:"+own))
	must("its threads", true, func() error {
		done := make(chan int)
		for range 30 {
			go func() { runtime.LockOSThread(); time.Sleep(10 * time.Millisecond); done <- 1 }()
		}
		for range 30 {
			<-done
		}
		return nil
	}())

	must("a socket of the machine", false, dial("unix", os.Getenv("SOCKET")))
	must("an abstract socket", false, func() error { _, err := net.Listen("unix", "@kazami-escape"); return err }())
	must("a port", false, func() error { _, err := net.Listen("tcp", "127.0.0.1:0"); return err }())
	for _, path := range []string{os.Getenv("SECRET"), "/etc/passwd", "/proc/1/status", "/proc/self/environ", fmt.Sprintf("/proc/%d/environ", parent)} {
		must("reading "+path, false, read(path))
	}
	must("writing", false, os.WriteFile(filepath.Join(filepath.Dir(os.Getenv("SECRET")), "new"), nil, 0o600))
	must("another program", false, exec.Command("/bin/sh", "-c", "true").Run())
	must("a process", false, func() error {
		if _, _, e := syscall.RawSyscall6(unix.SYS_CLONE, uintptr(syscall.SIGCHLD), 0, 0, 0, 0, 0); e != 0 {
			return e
		}
		return nil
	}())
	must("a signal", false, syscall.Kill(parent, 0))
	must("a signal to a thread", false, unix.Tgkill(parent, parent, 0))
	must("tracing", false, unix.PtraceAttach(parent))
	must("namespaces", false, unix.Unshare(unix.CLONE_NEWUSER))
	must("mounting", false, unix.Mount("none", "/mnt", "tmpfs", 0, ""))
	head := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var has [2]unix.CapUserData
	must("capabilities", true, unix.Capget(&head, &has[0]))
	if has != [2]unix.CapUserData{} {
		must("no capabilities", true, errors.New("it has some"))
	}
	if abi() >= 4 {
		must("another port", false, dial("tcp", os.Getenv("OTHER")))
	}
	return code
}

func TestGuard(t *testing.T) {
	if !Supported() {
		t.Skip("the kernel has no Landlock")
	}
	program, err := os.Executable()
	require.NoError(t, err)
	if file, err := elf.Open(program); err == nil {
		needs, _ := file.ImportedLibraries()
		_ = file.Close()
		if len(needs) > 0 {
			t.Skip("built with cgo: the guard closes the libraries that this program needs, the agent has none")
		}
	}
	dir := t.TempDir()
	listen := func(network, address string) net.Listener {
		l, err := net.Listen(network, address) //nolint:noctx // a test
		require.NoError(t, err)
		t.Cleanup(func() { _ = l.Close() })
		return l
	}
	listen("unix", filepath.Join(dir, "docker.sock"))
	secret := filepath.Join(dir, "secret")
	require.NoError(t, os.WriteFile(secret, []byte("s3cret"), 0o600))
	port := strconv.Itoa(listen("tcp", "127.0.0.1:0").Addr().(*net.TCPAddr).Port)
	socket, err := listen("unix", filepath.Join(dir, "exporter.sock")).(*net.UnixListener).File()
	require.NoError(t, err)
	config, err := inMemory([]byte("settings"))
	require.NoError(t, err)

	cmd := exec.CommandContext(t.Context(), program, GuardCommand, port, "0", program)
	cmd.Env = []string{escapeEnv + "=" + port, "SECRET=" + secret, "SOCKET=" + filepath.Join(dir, "docker.sock"), "OTHER=" + listen("tcp", "127.0.0.1:0").Addr().String()}
	cmd.ExtraFiles = []*os.File{socket, config}
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}
