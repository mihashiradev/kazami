// Command kazami-hub is the Kazami server: UI, API, storage, alerts and AI in one process.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"

	"github.com/mihashiradev/kazami/internal/config"
	"github.com/mihashiradev/kazami/internal/platform/autotls"
	"github.com/mihashiradev/kazami/internal/platform/datadir"
	"github.com/mihashiradev/kazami/internal/version"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2 // wrong flags or environment
)

const usage = `Usage: kazami-hub [command] [flags]

Commands:
  serve         run the hub (default)
  setup-code    issue a new code for the first-run wizard
  tls-pin       print the key of --tls-self-signed for KAZAMI_HUB_PIN of agents
  reset-owner   print a one-time link that sets a new password for an owner
  rotate-key    encrypt all secrets with a new KAZAMI_SECRET_KEY (stop the hub first)
  backup        copy all data to a directory (stop the hub first)
  restore       bring a hub or a project back from a backup (stop the hub first)
  version       print version, commit and build date

Run "kazami-hub <command> --help" for the flags.
`

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	command := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	switch command {
	case config.Serve:
		return runServe(args, getenv, stdout, stderr)
	case "setup-code":
		return runTool(command, args, getenv, stdout, stderr, setupCode())
	case "tls-pin":
		return runTLSPin(args, getenv, stdout, stderr)
	case "reset-owner":
		return runTool(command, args, getenv, stdout, stderr, resetOwner())
	case "rotate-key":
		return runTool(command, args, getenv, stdout, stderr, rotateKey())
	case "backup":
		return runTool(command, args, getenv, stdout, stderr, backupTo())
	case "restore":
		return runRestore(args, getenv, stdout, stderr)
	case "version":
		_, _ = fmt.Fprintf(stdout, "kazami-hub %s (commit %s, built %s, %s)\n",
			version.Version, version.Commit, version.Date, runtime.Version())
		return exitOK
	case "help":
		_, _ = io.WriteString(stdout, usage)
		return exitOK
	default:
		_, _ = fmt.Fprintf(stderr, "kazami-hub: unknown command %q\n\n%s", command, usage)
		return exitUsage
	}
}

func runTLSPin(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	cfg, err := config.Load("tls-pin", args, getenv, stderr, nil)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kazami-hub: %v\n", err)
		return exitUsage
	}
	pin, err := autotls.OwnPin(datadir.Certs(cfg.DataDir))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kazami-hub: start the hub with --tls-self-signed first: %v\n", err)
		return exitError
	}
	_, _ = fmt.Fprintln(stdout, pin)
	return exitOK
}

func runServe(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	cfg, err := config.Load(config.Serve, args, getenv, stderr, nil)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kazami-hub: %v\n", err)
		return exitUsage
	}
	log := slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// After the first signal restore the default action, so a second one kills a stuck hub.
	context.AfterFunc(ctx, stop)

	if err := serve(ctx, cfg, log, nil); err != nil {
		log.Error("hub stopped with an error", "error", err)
		return exitError
	}
	return exitOK
}
