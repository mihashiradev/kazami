// Command kazami-loadgen fills an empty hub with the data of many hosts and measures how it copes:
//
//	kazami-hub --data-dir /tmp/load --metrics-addr localhost:9091 &
//	kazami-loadgen --code <setup code> --hub-metrics http://localhost:9091 --duration 10m
//
// It pretends to be agents with containers and programs with remote write, and people who look at
// the pages. It finishes the wizard itself, so it refuses to work with a hub that is in use.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"time"
)

type options struct {
	hub, code, hubMetrics, out string

	orgs, projects, hosts, containers, series, perSender int

	logsPerDay float64 // GB
	interval   time.Duration

	history, historyStep, duration time.Duration

	users int
	think time.Duration
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "kazami-loadgen:", err)
		os.Exit(1)
	}
}

func run() error {
	var o options
	flag.StringVar(&o.hub, "hub", "http://localhost:8080", "address of an empty hub")
	flag.StringVar(&o.code, "code", "", "setup code from the log of the hub")
	flag.StringVar(&o.hubMetrics, "hub-metrics", "", "address of --metrics-addr of the hub, for its memory, processor and profiles")
	flag.StringVar(&o.out, "out", "", "directory for the report and the profiles")
	flag.IntVar(&o.orgs, "orgs", 4, "organizations; the hub takes no more than a million series from one")
	flag.IntVar(&o.projects, "projects", 50, "projects in all organizations")
	flag.IntVar(&o.hosts, "hosts", 1000, "hosts with an agent")
	flag.IntVar(&o.containers, "containers", 20, "containers of a host")
	flag.IntVar(&o.series, "series", 2_000_000, "active series; what agents do not make comes with remote write")
	flag.IntVar(&o.perSender, "sender-series", 5000, "series of one sender with remote write")
	flag.Float64Var(&o.logsPerDay, "logs-gb", 100, "text of logs in a day, GB")
	flag.DurationVar(&o.interval, "interval", 15*time.Second, "how often metrics are sent")
	flag.DurationVar(&o.history, "history", 0, "metrics of the past to send first, as fast as the hub takes them")
	flag.DurationVar(&o.historyStep, "history-step", time.Minute, "interval of the metrics of the past")
	flag.DurationVar(&o.duration, "duration", 5*time.Minute, "how long to send in real time")
	flag.IntVar(&o.users, "users", 6, "people who look at the pages all the time")
	flag.DurationVar(&o.think, "think", time.Second, "pause of a person between two pages")
	flag.Parse()
	if o.code == "" {
		return errors.New("--code is required: it is in the log of the hub, or run kazami-hub setup-code")
	}
	if o.orgs < 1 || o.projects < o.orgs || o.hosts < 1 || o.interval < time.Second || o.perSender < 1 {
		return errors.New("there must be at least one organization, a project in each of them, a host and a second between metrics")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	s := newStats()
	places, admin, err := prepare(ctx, o)
	if err != nil {
		return fmt.Errorf("prepare the hub: %w", err)
	}
	f, err := newFleet(o, places, s)
	if err != nil {
		return err
	}
	fmt.Printf("%d hosts with %d series each, %d senders, %d series in total\n", len(f.agents), f.agentSeries, len(f.senders), f.series())
	w := newWatcher(o, s)
	if err := f.hello(ctx); err != nil {
		return err
	}
	started := time.Now()
	if o.history > 0 {
		if err := f.past(ctx, started.Add(-o.history), started); err != nil {
			return err
		}
		took := time.Since(started)
		fmt.Printf("the past is sent in %s, %.0f points per second\n", took.Round(time.Second), float64(s.points.Load())/took.Seconds())
	}

	s.reset()
	w.start(ctx)
	live, cancel := context.WithTimeout(ctx, o.duration)
	defer cancel()
	var wg sync.WaitGroup
	f.live(live, &wg)
	for n := range o.users {
		wg.Go(func() {
			wait(live, 2*o.interval) // there is nothing to look at yet, and the past has fewer points
			admin.browse(live, n, o, places, s)
		})
	}
	wg.Go(func() { w.profile(live) })
	wg.Wait()
	w.finish()
	return s.report(o, f, w, runtime.GOOS)
}
