// Package agent watches one machine: it sends the metrics of the machine and of its containers,
// their logs, and a report about its state.
package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/klauspost/compress/zstd"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/agent/clusters"
	"github.com/mihashiradev/kazami/agent/config"
	"github.com/mihashiradev/kazami/agent/containers"
	"github.com/mihashiradev/kazami/agent/deliver"
	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/agent/exporter"
	"github.com/mihashiradev/kazami/agent/hoststat"
	"github.com/mihashiradev/kazami/agent/kube"
	"github.com/mihashiradev/kazami/agent/logs"
	"github.com/mihashiradev/kazami/agent/probes"
	"github.com/mihashiradev/kazami/agent/processes"
	"github.com/mihashiradev/kazami/agent/scrape"
	"github.com/mihashiradev/kazami/agent/smart"
	"github.com/mihashiradev/kazami/agent/watch"
	"github.com/mihashiradev/kazami/internal/platform/supervisor"
	"github.com/mihashiradev/kazami/internal/version"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	defaultMetrics = 15 * time.Second
	defaultReport  = 30 * time.Second
	// firstMetrics is soon after the start: CPU load needs two readings.
	firstMetrics = 2 * time.Second
	// reportGap keeps a container that restarts all the time from flooding the hub.
	reportGap = 2 * time.Second
	metaEvery = time.Hour
	stopLimit = 10 * time.Second
	// meetLimit is how long the agent of a node waits for the API of its cluster before it goes on alone.
	meetLimit = 15 * time.Second

	// Batches of a queue that wait for a crash of the hub, 8 MB together.
	windowMetrics, windowLogs = 2 << 20, 6 << 20
	// maxSeries is how many samples go into one request.
	maxSeries = 5000
)

// ErrRemoved means that the host was removed on the hub.
var ErrRemoved = errors.New("the host was removed from Kazami")

type agent struct {
	conf      config.Config
	log       *slog.Logger
	id        string
	name      string
	host      *hoststat.Reader
	boxes     *containers.Tracker
	logs      *logs.Collector
	smart     *smart.Collector     // nil if it is off
	processes *processes.Collector // nil if it is off
	reads     *scrape.Collector
	exporters *exporter.Set       // nil if it is off
	checks    *probes.Collector   // nil if it is off
	clusters  *clusters.Collector // nil in Kubernetes
	node      *kube.Engine        // nil outside of it

	hub                 *deliver.Hub
	disk                *deliver.Disk
	metricsOut, logsOut *deliver.Queue

	started time.Time
	remote  atomic.Pointer[agentproto.AgentConfig]
	report  chan struct{}
	removed chan struct{}
	metrics atomic.Pointer[string] // what is wrong with metrics
	warned  []string               // only the reports use it
}

// engine is all that the agent needs of what runs containers.
type engine interface {
	containers.Engine
	logs.Engine
	Gateways(ctx context.Context) (map[string]string, error)
}

// Run works until ctx is done.
func Run(ctx context.Context, conf config.Config, log *slog.Logger) error {
	if conf.Kubernetes == config.KubernetesCluster {
		return runCluster(ctx, conf, log)
	}
	host, err := hoststat.New(conf.HostRoot)
	if err != nil {
		return err
	}
	a := &agent{conf: conf, log: log, host: host, started: time.Now(), name: conf.Hostname, report: make(chan struct{}, 1), removed: make(chan struct{})}
	a.remote.Store(&agentproto.AgentConfig{})
	if a.name == "" {
		a.name = host.Hostname()
	}
	if a.id, err = hostID(filepath.Join(conf.StateDir, "host-id"), host.MachineID(), ownName(conf, host.Hostname())); err != nil {
		log.Warn("the state is not saved: mount a volume to "+conf.StateDir, "error", err)
	}
	if a.hub, err = deliver.NewHub(deliver.HubOptions{URL: conf.Hub, Token: conf.Token, HostID: a.id, Insecure: conf.Insecure, CAFile: conf.CAFile, Pin: conf.Pin, Connect: conf.Connect}); err != nil {
		return err
	}
	// When the place ends, old logs go first: alerts need metrics.
	if a.disk, err = deliver.OpenDisk(filepath.Join(conf.StateDir, "buffer"), conf.BufferBytes, "logs", "metrics"); err != nil {
		log.Warn("there is no buffer on the disk: while the hub is away, data will be lost", "error", err)
		a.disk = nil
	} else {
		defer a.disk.Close()
	}
	queue := func(name, path, encoding string, window int) *deliver.Queue {
		q := deliver.NewQueue(deliver.Kind{Name: name, Path: path, Encoding: encoding, Window: window}, a.hub, a.disk, conf.Replay, log)
		q.Unknown = a.reportSoon
		return q
	}
	a.metricsOut = queue("metrics", agentproto.PathMetrics, "snappy", windowMetrics)
	a.logsOut = queue("logs", agentproto.PathLogs, "zstd", windowLogs)

	var from engine
	if conf.Kubernetes == config.KubernetesNode {
		client, err := kube.InCluster()
		if err != nil {
			return err
		}
		a.node = kube.NewEngine(client, conf.Node, conf.Cluster, conf.HostRoot)
		from = a.node
	} else {
		client := docker.New(conf.DockerSocket)
		a.clusters = clusters.New(clusters.Options{Engine: client, Send: a.sendCluster, Changed: a.reportSoon, Log: log})
		from = client
	}
	a.boxes = containers.New(from, log)
	positions, err := logs.OpenPositions(filepath.Join(conf.StateDir, "positions.json"))
	if err != nil {
		return err
	}
	a.logs = logs.New(logs.Options{
		Docker: from, Containers: a.boxes, Positions: positions, Push: a.logsOut.Push, HostRoot: conf.HostRoot, HostID: a.id, Log: log,
		Folders: conf.LogFolders, Changed: a.reportSoon,
	})
	if conf.Processes != agentproto.ProcessesOff {
		a.processes = processes.New(processes.Options{Root: conf.HostRoot, Args: conf.Processes == agentproto.ProcessesArgs, Containers: a.places})
	}
	if conf.SMART {
		a.smart = smart.New(conf.HostRoot, log)
	}
	if conf.Scrape {
		a.exporters = exporter.New(conf.Exporters, log)
		defer a.exporters.Close()
		a.reads = scrape.New(scrape.Options{
			Exporters: a.exporters, Secret: conf.Secret,
			Containers: a.boxes, Gateways: from.Gateways, Allow: conf.Allow, Push: a.metricsOut.PushFrom, Changed: a.reportSoon, Log: log,
		})
	}
	if conf.Checks {
		a.checks = probes.New(conf.ChecksNets, a.reportSoon, log)
	}
	a.boxes.Changed = func() { a.reportSoon(); a.logs.Wake() }

	log.Info("starting kazami-agent", "version", version.Version, "hub", conf.Hub.String(), "host", a.name, "id", a.id)
	if conf.Hub.Scheme == "http" {
		log.Warn("the hub has no TLS: the key and the data can be read on the way")
	}
	if conf.Insecure {
		log.Warn("the certificate of the hub is not checked")
	}
	if a.node != nil {
		a.node.Meet(ctx, meetLimit)
	}
	// Collectors stop first, so that the queues get their last data and save it.
	sources, queues := supervisor.New(ctx, log), supervisor.New(ctx, log)
	queues.Go("send-metrics", a.metricsOut.Run)
	queues.Go("send-logs", a.logsOut.Run)
	sources.Go("report", a.runReports)
	sources.Go("containers", a.boxes.Run)
	sources.Go("metrics", a.runMetrics)
	sources.Go("logs", a.logs.Run)
	if a.clusters != nil {
		sources.Go("cluster", a.clusters.Run)
	}
	if a.smart != nil {
		sources.Go("smart", a.smart.Run)
	}
	if a.reads != nil {
		sources.Go("scrape", a.reads.Run)
	}
	if a.checks != nil {
		sources.Go("checks", a.checks.Run)
	}
	if conf.Watch.On() {
		log.Info("people will be told if the hub is down", "after", conf.Watch.After.String())
		if conf.Connect != "" {
			log.Warn("this agent works next to the hub and will go down together with it: let an agent on another machine watch the hub")
		}
		sources.Go("watch", watch.New(watch.Options{
			Config: conf.Watch, Host: a.name, Hub: conf.Hub.String(), File: filepath.Join(conf.StateDir, "hub-watch.json"), Alive: a.hub.Alive, Log: log,
		}).Run)
	}
	if conf.Actions {
		log.Info("the hub may start and stop containers here")
		if conf.Insecure || conf.Hub.Scheme == "http" {
			log.Warn("the connection to the hub is not protected: somebody on the way could start and stop containers too")
		}
		sources.Go("actions", (&actions{agent: a, actor: docker.NewActor(conf.DockerSocket), busy: map[string]bool{}}).run)
	}

	select {
	case <-ctx.Done():
	case <-a.removed:
		log.Error("the host was removed from Kazami, nothing more is sent; to bring it back, restart the agent with a new key")
		err = ErrRemoved
	}
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopLimit)
	defer cancel()
	err = errors.Join(err, sources.Stop(stop), queues.Stop(stop))
	// The queues have just got rid of the last lines, so they must not be read again.
	return errors.Join(err, positions.Save())
}

// TestWatch sends a test message to those who will be told if the hub is down.
func TestWatch(ctx context.Context, conf config.Config) error {
	if !conf.Watch.On() {
		return errors.New("nobody will be told: set KAZAMI_WATCH_TELEGRAM_TOKEN and KAZAMI_WATCH_TELEGRAM_CHAT, KAZAMI_WATCH_WEBHOOK or KAZAMI_WATCH_CHANNELS")
	}
	name := conf.Hostname
	if name == "" {
		host, err := hoststat.New(conf.HostRoot)
		if err != nil {
			return err
		}
		name = host.Hostname()
	}
	return watch.Try(ctx, conf.Watch, name, conf.Hub.String())
}

// places tells the names of containers by their ids.
func (a *agent) places() map[string]processes.Place {
	all, _, _ := a.boxes.Current() // without Docker there are no names, and the report tells about it
	out := make(map[string]processes.Place, len(all))
	for i := range all {
		out[all[i].RuntimeID()] = processes.Place{Container: all[i].Name(), Service: all[i].Program()}
	}
	return out
}

// ownName keeps the agent of a node apart from an agent in Docker on the same machine: both make the id of
// their host of the machine and this name.
func ownName(conf config.Config, hostname string) string {
	if conf.Kubernetes != "" {
		return "kubernetes/" + hostname
	}
	return hostname
}

func (a *agent) reportSoon() {
	select {
	case a.report <- struct{}{}:
	default:
	}
}

func seconds(n uint32, def time.Duration) time.Duration {
	if n < 5 || n > 300 {
		return def
	}
	return time.Duration(n) * time.Second
}

// runReports keeps the hub informed.
func (a *agent) runReports(ctx context.Context) error {
	var pause deliver.Pause
	last := ""
	known := false
	for {
		err := a.sendReport(ctx)
		var next time.Duration
		switch {
		case ctx.Err() != nil:
			return nil
		case deliver.StatusOf(err) == http.StatusGone:
			close(a.removed)
			return nil
		case err != nil:
			if text := err.Error(); text != last {
				last = text
				a.log.Warn("the report is not delivered", "error", err)
			}
			known = false
			next = pause.After(err)
		default:
			pause.Reset()
			if !known {
				known, last = true, ""
				a.log.Info("connected to the hub")
			}
			next = seconds(a.remote.Load().GetReportIntervalS(), defaultReport)
		}
		t := time.NewTimer(next)
		select {
		case <-ctx.Done():
		case <-t.C:
		case <-a.report:
			gap := reportGap
			if err != nil {
				gap = next // a change is no reason to press the hub
			}
			t.Reset(gap)
			select {
			case <-ctx.Done():
			case <-t.C:
			}
		}
		t.Stop()
	}
}

func (a *agent) sendReport(ctx context.Context) error {
	state := a.state()
	raw, err := proto.Marshal(state)
	if err != nil {
		return err
	}
	zip, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithLowerEncoderMem(true))
	if err != nil {
		return err
	}
	answer, err := a.hub.Post(ctx, agentproto.PathReport, "zstd", zip.EncodeAll(raw, nil))
	if err != nil {
		return err
	}
	var res agentproto.ReportResponse
	if err := proto.Unmarshal(answer, &res); err != nil {
		return fmt.Errorf("the answer of the hub is not clear, check KAZAMI_HUB: %w", err)
	}
	if a.checks != nil {
		a.checks.Delivered(state.GetChecks())
		if conf := res.GetConfig(); conf != nil {
			a.checks.Apply(conf.GetChecks())
		}
	}
	for _, w := range res.GetWarnings() {
		a.warnOnce(w)
	}
	if conf := res.GetConfig(); conf != nil {
		a.remote.Store(conf)
		a.logs.Apply(conf.GetLogs())
		if a.clusters != nil {
			a.clusters.Apply(conf.GetCluster())
		}
		if a.reads != nil {
			a.reads.Apply(conf.GetScrapes())
		}
	}
	return nil
}

// sendCluster tells the hub about the whole cluster. It is not kept while the hub is away: the next one
// has everything again.
func (a *agent) sendCluster(ctx context.Context, r *agentproto.ClusterReport) error {
	_, err := postCluster(ctx, a.hub, r)
	return err
}

func postCluster(ctx context.Context, hub *deliver.Hub, r *agentproto.ClusterReport) (*agentproto.ClusterResponse, error) {
	raw, err := proto.Marshal(r)
	if err != nil {
		return nil, err
	}
	zip, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithLowerEncoderMem(true))
	if err != nil {
		return nil, err
	}
	answer, err := hub.Post(ctx, agentproto.PathCluster, "zstd", zip.EncodeAll(raw, nil))
	if err != nil {
		return nil, err
	}
	out := &agentproto.ClusterResponse{}
	return out, proto.Unmarshal(answer, out)
}

// runCluster tells the hub about a whole cluster of Kubernetes. It belongs to no machine, so it sends
// nothing else.
func runCluster(ctx context.Context, conf config.Config, log *slog.Logger) error {
	client, err := kube.InCluster()
	if err != nil {
		return err
	}
	hub, err := deliver.NewHub(deliver.HubOptions{URL: conf.Hub, Token: conf.Token, Insecure: conf.Insecure, CAFile: conf.CAFile, Pin: conf.Pin, Connect: conf.Connect})
	if err != nil {
		return err
	}
	log.Info("starting kazami-agent for the whole cluster", "version", version.Version, "hub", conf.Hub.String())
	return kube.NewCluster(client, kube.ClusterOptions{
		Name: conf.Cluster, Project: conf.Project, Log: log,
		Send: func(ctx context.Context, r *agentproto.ClusterReport) (*agentproto.ClusterResponse, error) {
			return postCluster(ctx, hub, r)
		},
	}).Run(ctx)
}

func (a *agent) state() *agentproto.Report {
	all, engine, dockerErr := a.boxes.Current()
	facts := a.host.Facts()
	facts.DockerVersion = engine
	info := &agentproto.AgentInfo{Version: version.Version, StartedAtMs: a.started.UnixMilli(), InsecureTls: a.conf.Insecure, Actions: a.conf.Actions}
	problem := func(code, detail string) {
		if detail != "" {
			info.Problems = append(info.Problems, &agentproto.Problem{Code: code, Detail: detail})
		}
	}
	if dockerErr != nil {
		code := agentproto.ProblemDocker
		if a.node != nil {
			code = agentproto.ProblemKubernetes
		}
		problem(code, dockerErr.Error())
	}
	if p := a.metrics.Load(); p != nil {
		problem(agentproto.ProblemMetrics, *p)
	}
	if a.smart != nil {
		problem(agentproto.ProblemSMART, a.smart.Problem())
	}
	for code, text := range a.logs.Problems() {
		problem(code, text)
	}
	lost := uint64(0)
	for _, q := range []*deliver.Queue{a.metricsOut, a.logsOut} {
		s := q.Stats()
		problem(agentproto.ProblemRejected, s.Rejected)
		lost += s.Dropped
	}
	if a.disk != nil {
		size, dropped := a.disk.Stats()
		info.BufferBytes, lost = uint64(max(0, size)), lost+dropped
	}
	if info.DroppedBatches = lost; lost > 0 {
		problem(agentproto.ProblemBufferFull, fmt.Sprintf("%d batches were lost because the buffer was full", lost))
	}
	info.Scrape = agentproto.ScrapeOff
	var reads []*agentproto.ScrapeStatus
	if a.reads != nil {
		info.Scrape, reads = agentproto.ScrapeOn, a.reads.Report()
		info.Types = a.reads.Types()
	}
	info.LogFiles, info.LogFolders = agentproto.LogFilesOff, a.conf.LogFolders
	if len(a.conf.LogFolders) > 0 {
		info.LogFiles = agentproto.LogFilesOn
	}
	files, found := a.logs.Files()
	info.FoundLogs = found
	r := &agentproto.Report{Scrapes: reads, LogFiles: files, HostId: a.id, Hostname: a.name, Tags: a.conf.Tags, ProjectHint: a.conf.Project, Facts: facts, Agent: info}
	if a.node != nil {
		r.Member = a.node.Member()
	} else {
		r.Member = a.clusters.Member()
	}
	info.Processes = a.conf.Processes
	info.Checks = agentproto.ChecksOff
	if a.checks != nil {
		info.Checks, r.Checks = agentproto.ChecksOn, a.checks.Report()
	}
	for i := range all {
		r.Containers = append(r.Containers, all[i].Report())
	}
	return r
}

// warnOnce repeats a warning of the hub only when it has changed.
func (a *agent) warnOnce(text string) {
	if !slices.Contains(a.warned, text) {
		a.warned = append(a.warned, text)
		a.log.Warn("the hub warns", "text", text)
	}
}
