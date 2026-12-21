// Package dockertest starts containers for integration tests with the docker command.
package dockertest

import (
	"net"
	"os/exec"
	"strings"
	"testing"
)

// Run starts a container until the end of the test and returns the local address of its port.
func Run(t testing.TB, image, port string, env []string, args ...string) string {
	t.Helper()
	return RunPorts(t, image, []string{port}, env, args...)[0]
}

// RunPorts is Run for several ports.
func RunPorts(t testing.TB, image string, ports, env []string, args ...string) []string {
	t.Helper()
	cmd := []string{"run", "-d", "--rm"}
	for _, p := range ports {
		cmd = append(cmd, "-p", "127.0.0.1::"+p)
	}
	for _, e := range env {
		cmd = append(cmd, "-e", e)
	}
	id := docker(t, append(append(cmd, image), args...)...)
	// The test context is already done in Cleanup.
	t.Cleanup(func() { _ = exec.Command("docker", "stop", "-t", "1", id).Run() }) //nolint:gosec,noctx // the id comes from docker
	addrs := make([]string, len(ports))
	for i, p := range ports {
		line, _, _ := strings.Cut(docker(t, "port", id, p), "\n")
		_, port, err := net.SplitHostPort(strings.TrimSpace(line))
		if err != nil {
			t.Fatal(err)
		}
		addrs[i] = net.JoinHostPort("127.0.0.1", port)
	}
	return addrs
}

func docker(t testing.TB, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "docker", args...).Output() //nolint:gosec // arguments of our own tests
	if err != nil {
		t.Fatalf("docker %s: %v", args[0], err)
	}
	// The id is the last line: before it docker may report that it pulls the image.
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if args[0] == "run" {
		return strings.TrimSpace(lines[len(lines)-1])
	}
	return strings.Join(lines, "\n")
}
