// Command kazami-agent watches one machine and sends what it sees to the hub.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	_ "net/http/pprof" //nolint:gosec // only on the loopback address, and only with KAZAMI_LOG_LEVEL=debug
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/mihashiradev/kazami/agent"
	"github.com/mihashiradev/kazami/agent/config"
	"github.com/mihashiradev/kazami/agent/exporter"
	"github.com/mihashiradev/kazami/internal/version"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2

	memoryLimit = 64 << 20
	threads     = 2
	watchTest   = "watch-test"
	debugAddr   = "127.0.0.1:6061"
)

const usage = `Usage: kazami-agent [version | watch-test]

watch-test sends a test message to those who will be told if the hub is down.

The agent is set up by environment variables:
  KAZAMI_HUB        address of the hub, for example https://kazami.example.com (required)
  KAZAMI_TOKEN      key from Kazami → Hosts → Add host (required)
  KAZAMI_HOSTNAME   name of the host in Kazami, by default the name of the machine
  KAZAMI_PROJECT    short name of a project, if the key belongs to none
  KAZAMI_TAGS       tags, separated by commas
  KAZAMI_BUFFER_MB  size of the buffer on the disk for the time when the hub is away, 256
  KAZAMI_REPLAY_WINDOW         for how long accepted data is repeated after a crash of the hub, 30s
  KAZAMI_HUB_PIN               key of a hub that signs its certificate itself, the wizard shows it
  KAZAMI_HUB_CONNECT           where to connect instead of KAZAMI_HUB, for an agent next to the hub
  KAZAMI_CA_FILE               certificates of your own authority
  KAZAMI_INSECURE_SKIP_VERIFY  true turns off the check of the certificate, only for tests
  KAZAMI_SMART      true asks disks about their health, the agent needs more rights for it
  KAZAMI_ACTIONS    true lets people start, stop and restart containers from the hub
  KAZAMI_SCRAPE_ALLOW  networks outside of this machine whose /metrics the hub may ask the agent
                       to read, for example 10.0.5.0/24; off forbids to read anything at all
  KAZAMI_LOGS_ALLOW  folders besides /var/log whose files the hub may ask the agent to read as logs,
                       for example /srv/shop/logs; off forbids to read files at all
  KAZAMI_CHECKS_ALLOW  private networks besides those of this machine that the hub may ask the agent
                       to check, for example 10.0.5.0/24; off forbids checks at all
  KAZAMI_PROCESSES  off does not collect which processes load the machine; args sends the arguments
                       of programs too, not only their names. What looks like a password is hidden
  KAZAMI_WATCH_TELEGRAM_TOKEN, KAZAMI_WATCH_TELEGRAM_CHAT, KAZAMI_WATCH_WEBHOOK
                       whom this agent tells that the hub itself is down. One or two agents are enough
  KAZAMI_WATCH_CHANNELS  the same for channels of the hub, the wizard "Add host" makes it
  KAZAMI_WATCH_AFTER  how long the hub has to be silent for it, 3m
  KAZAMI_WATCH_LANG   language of these messages, for example de; en by default
  KAZAMI_KUBERNETES  node watches one node of Kubernetes and its pods, cluster watches the whole
                       cluster; the manifest of Kazami starts both, with KAZAMI_NODE_NAME
  KAZAMI_CLUSTER    name of the cluster in Kazami, by default kubernetes
  KAZAMI_EXPORTER_POSTGRES, KAZAMI_EXPORTER_MYSQL, KAZAMI_EXPORTER_REDIS
                       paths of your own exporters instead of those that come with the agent
  KAZAMI_DOCKER_SOCKET, KAZAMI_HOST_ROOT, KAZAMI_STATE_DIR, KAZAMI_LOG_LEVEL
`

func main() { os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr)) }

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 1 && args[0] == "version":
		_, _ = fmt.Fprintf(stdout, "kazami-agent %s (commit %s, built %s, %s)\n", version.Version, version.Commit, version.Date, runtime.Version())
		return exitOK
	case len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h"):
		_, _ = io.WriteString(stdout, usage)
		return exitOK
	case len(args) > 0 && args[0] == exporter.GuardCommand: // the agent starts itself so, see the package
		_, _ = fmt.Fprintln(stderr, exporter.Guard(args[1:]))
		return exitError
	case len(args) == 1 && args[0] == watchTest: // needs the settings, see below
	case len(args) > 0:
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return exitUsage
	}
	conf, err := config.Load(getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%v\n", err)
		return exitUsage
	}
	if len(args) == 1 {
		if err := agent.TestWatch(context.Background(), conf); err != nil {
			_, _ = fmt.Fprintf(stderr, "the test message is not delivered: %v\n", err)
			return exitError
		}
		_, _ = fmt.Fprintln(stdout, "the test message is sent")
		return exitOK
	}
	log := slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: conf.LogLevel}))
	if getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(memoryLimit)
	}
	if getenv("GOMAXPROCS") == "" {
		runtime.GOMAXPROCS(min(threads, runtime.NumCPU()))
	}
	if conf.LogLevel <= slog.LevelDebug {
		go func() {
			srv := &http.Server{Addr: debugAddr, ReadHeaderTimeout: 10 * time.Second} // the handler of pprof
			log.Debug("profiles are off", "error", srv.ListenAndServe())
		}()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = agent.Run(ctx, conf, log)
	if errors.Is(err, agent.ErrRemoved) {
		// Docker would start it again and again. It waits for a person instead.
		<-ctx.Done()
		err = nil
	}
	if err != nil {
		log.Error("the agent has stopped", "error", err)
		return exitError
	}
	log.Info("stopped")
	return exitOK
}
