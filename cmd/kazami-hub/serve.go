package main

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net"
	"os"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/mihashiradev/kazami/internal/config"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/httpapi"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/ingest"
	"github.com/mihashiradev/kazami/internal/platform/autotls"
	"github.com/mihashiradev/kazami/internal/platform/datadir"
	"github.com/mihashiradev/kazami/internal/platform/selftrace"
	"github.com/mihashiradev/kazami/internal/platform/supervisor"
	"github.com/mihashiradev/kazami/internal/service/account"
	"github.com/mihashiradev/kazami/internal/service/ai"
	"github.com/mihashiradev/kazami/internal/service/alerts"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/service/checks"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/dashboards"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/service/instance"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/service/notify"
	"github.com/mihashiradev/kazami/internal/service/org"
	"github.com/mihashiradev/kazami/internal/service/search"
	"github.com/mihashiradev/kazami/internal/service/setup"
	"github.com/mihashiradev/kazami/internal/service/sources"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/vlog"
	"github.com/mihashiradev/kazami/internal/version"
	"github.com/mihashiradev/kazami/web"
)

const (
	drainTimeout = 30 * time.Second // for HTTP requests in flight
	closeTimeout = 60 * time.Second // for background services and storage

	// Limits of active series. A store refuses new series above them and keeps the old ones.
	projectSeries = 200_000
	orgSeries     = 1_000_000
)

var errStopping = errors.New("hub is stopping")

// serve runs the hub until ctx is done. started, if set, receives the addresses of listeners by name.
func serve(ctx context.Context, cfg config.Config, log *slog.Logger, started func(map[string]net.Addr)) (err error) {
	log.Info("starting kazami-hub", "version", version.Version, "commit", version.Commit,
		"data_dir", cfg.DataDir, "public_url", cfg.PublicURL.String())
	if cfg.InsecureURL() {
		log.Warn("public URL has no TLS, use it for local testing only")
	}

	keys, err := crypto.Derive(cfg.SecretKey.Bytes())
	if err != nil {
		return err
	}
	dir, err := datadir.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()

	untrace, err := selftrace.Start(ctx, os.Getenv, version.Version, log)
	if err != nil {
		return err
	}
	defer func() {
		// The receiver may be the hub itself, which has stopped by now, so there is no long waiting.
		last, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = untrace(last)
	}()

	db, err := meta.Open(ctx, dir.MetaDB())
	if err != nil {
		return err
	}
	stores := manager.New(manager.Options{
		Dir: dir.Path(), Log: log, Now: time.Now, Retention: core.RetentionOf(db),
		ProjectSeries: projectSeries, OrgSeries: orgSeries,
	})
	sup := supervisor.New(ctx, log)
	last := func(context.Context) {} // what has to be written before the stores close
	defer func() {
		// ctx is already done and nobody writes any more.
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancel()
		stopped := sup.Stop(closeCtx)
		last(closeCtx)
		err = errors.Join(err, stopped, stores.Close(closeCtx), db.Close(closeCtx))
	}()
	if err := db.BindKey(ctx, keys); err != nil {
		return err
	}
	sup.Go("meta-maintenance", db.Maintain)

	memory := setMemoryLimit(cfg)
	if memory > 0 {
		log.Info("memory limit", "bytes", memory)
	}

	c := newCore(cfg, db, keys, log)
	c.Go = func(name string, job func(context.Context) error) { sup.Go(name, job) }
	c.Stores = stores
	var secure *autotls.TLS
	switch {
	case cfg.Autocert:
		secure = autotls.New(cfg.PublicURL, dir.Certs(), cfg.ACMEDirectory, log)
	case cfg.SelfSigned:
		if secure, err = autotls.NewOwn(cfg.PublicURL, dir.Certs(), log); err != nil {
			return err
		}
		c.OwnPin, c.OwnRoots = secure.Pin(), secure.Roots()
	}
	registry := newRegistry(stores)

	authSvc := auth.New(c)
	setupSvc := setup.New(c, authSvc)
	if err := setupSvc.Start(ctx); err != nil {
		return err
	}
	if err := vlog.Setup(log, memory); err != nil {
		return err
	}
	logEngine := logs.NewEngine()
	telemetrySvc, bus := telemetry.New(c, logEngine, memory), live.New()
	hostsSvc := hosts.New(c, telemetrySvc, bus)
	var alertsSvc *alerts.Service
	checksSvc := checks.New(c, bus, func(org string) { alertsSvc.Hurry(org) })
	ingestSvc := ingest.New(c, ingest.Options{TrustedProxies: cfg.TrustedProxies, Registry: registry, Memory: memory, Hosts: hostsSvc, Checks: checksSvc, Logs: logEngine, Bus: bus, Meter: telemetrySvc.Meter})
	last = ingestSvc.WriteCounts // the lines of the last seconds are in the logs, so the metrics must know them too
	orgSvc := org.New(c, ingestSvc)
	notifySvc := notify.New(c, bus)
	alertsSvc = alerts.New(c, alerts.Options{Telemetry: telemetrySvc, Notify: notifySvc, Bus: bus, Registry: registry, Dir: dir.Path(), Memory: memory, Refusals: ingestSvc.Refusals, Lines: ingestSvc.Watch, Cause: hostsSvc.Cause, Certificate: secure})
	dashboardsSvc := dashboards.New(c, telemetrySvc, bus)
	instanceSvc := instance.New(c, instance.Options{Dir: dir.Path(), LogLevel: cfg.LogLevel, NoUpdateCheck: cfg.NoUpdateCheck, ChecksSwitched: func(ctx context.Context, on bool, lang i18n.Lang) error {
		if err := checksSvc.Switched(ctx); err != nil || on {
			return err
		}
		return alertsSvc.EndChecks(ctx, lang)
	}, ClustersSwitched: func(ctx context.Context, on bool, lang i18n.Lang) error {
		if on {
			return nil
		}
		return alertsSvc.EndClusters(ctx, lang)
	}})
	searchSvc := search.New(c, alertsSvc, dashboardsSvc, hostsSvc, checksSvc)
	aiSvc := ai.New(c, ai.Options{Telemetry: telemetrySvc, Hosts: hostsSvc, Alerts: alertsSvc, Checks: checksSvc, Search: searchSvc})
	if err := errors.Join(telemetrySvc.Prepare(ctx), alertsSvc.Prepare(ctx), alertsSvc.Load(ctx), dashboardsSvc.Prepare(ctx), aiSvc.Prepare(ctx)); err != nil {
		return err
	}

	var stopping atomic.Bool
	handler := httpapi.New(httpapi.Deps{
		Core:           c,
		UI:             web.Handler(),
		TrustedProxies: cfg.TrustedProxies,
		Setup:          setupSvc,
		Auth:           authSvc,
		Account:        account.New(c, authSvc),
		Org:            orgSvc,
		Instance:       instanceSvc,
		Hosts:          hostsSvc,
		Checks:         checksSvc,
		Alerts:         alertsSvc,
		Notify:         notifySvc,
		Ingest:         ingestSvc,
		Sources:        sources.New(c, ingestSvc, bus),
		Dashboards:     dashboardsSvc,
		Search:         searchSvc,
		AI:             aiSvc,
		Telemetry:      telemetrySvc,
		Live:           bus,
		OTLPGRPCAddr:   cfg.OTLPGRPCAddr,
		SyslogAddr:     cfg.SyslogAddr,
		AgentImage:     agentImage(cfg.AgentImage),
		Ready: func(ctx context.Context) error {
			if stopping.Load() {
				return errStopping
			}
			return db.Ping(ctx)
		},
	})

	ls := newListeners(log)
	drain := func() {
		drainCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), drainTimeout)
		defer cancel()
		if err := ls.stop(drainCtx); err != nil {
			log.Warn("some requests did not finish in time", "error", err)
		}
	}
	plain := handler
	if secure != nil {
		plain = secure.Redirect(handler)
	}
	if err := errors.Join(
		ls.http(ctx, "http", cfg.HTTPAddr, plain, 0),
		ls.http(ctx, "otlp-http", cfg.OTLPHTTPAddr, ingestSvc.Handler(), time.Minute),
		ls.grpc(ctx, "otlp-grpc", cfg.OTLPGRPCAddr, ingestSvc.GRPC()),
		ls.http(ctx, "metrics", cfg.MetricsAddr, metricsHandler(registry), time.Minute),
	); err != nil {
		drain()
		return err
	}
	if secure != nil {
		if err := ls.https(ctx, "https", cfg.HTTPSAddr, handler, 0, secure.Config()); err != nil {
			drain()
			return err
		}
		sup.Go("certificate", secure.Run)
	}
	sup.Go("housekeeping", authSvc.Housekeeping)
	sup.Go("stores", stores.Run)
	sup.Go("sync-stores", stores.RunSync)
	sup.Go("hosts", hostsSvc.Run)
	sup.Go("count-log-lines", ingestSvc.RunCounts)
	sup.Go("scrape", ingestSvc.RunScrapes)
	sup.Go("checks", checksSvc.Run)
	if udp, tcp := ls.syslog(ctx, cfg.SyslogAddr); udp != nil || tcp != nil {
		sup.Go("syslog", func(ctx context.Context) error { return ingestSvc.ServeSyslog(ctx, udp, tcp) })
	}
	sup.Go("alerts", alertsSvc.Run)
	sup.Go("count-for-alerts", alertsSvc.RunCounts)
	sup.Go("plan-notifications", notifySvc.RunPlans)
	sup.Go("send-notifications", notifySvc.RunQueue)
	sup.Go("backups", instanceSvc.Run)
	sup.Go("check-updates", instanceSvc.RunUpdates)
	c.Go("delete-orgs", orgSvc.Purge)

	listen := map[string]string{}
	for name, addr := range ls.addrs {
		listen[name] = addr.String()
	}
	log.Info("hub is ready", "listen", listen)
	if started != nil {
		started(ls.addrs)
	}

	select {
	case err = <-ls.failed:
	case <-ctx.Done():
	}
	log.Info("stopping")
	stopping.Store(true)
	// Open pages would hold the hub until the end of the time limit.
	bus.Close()
	ingestSvc.Tail.Close()
	hostsSvc.CloseActions()
	drain()
	return err
}

// publicAgent has its registry in the name: Podman and some clusters do not guess it.
const publicAgent = "docker.io/mihashiradev/kazami-agent"

// agentImage picks the public agent of the same version as the hub. A hub built from the sources offers
// the latest one (deploy/publish-agent.sh); --agent-image is for an agent of your own.
func agentImage(set string) string {
	if set != "" {
		return set
	}
	if v := version.Release(); v != "" {
		return publicAgent + ":" + v
	}
	return publicAgent + ":latest"
}

// setMemoryLimit tells the Go runtime how much memory it may use, so that it frees memory
// before the system kills the process. It returns the limit, 0 if there is none.
func setMemoryLimit(cfg config.Config) int64 {
	if os.Getenv("GOMEMLIMIT") != "" {
		if n := debug.SetMemoryLimit(-1); n < math.MaxInt64 { // reads the limit
			return n
		}
		return 0
	}
	n := cfg.MemoryLimit.Resolve()
	if n > 0 {
		debug.SetMemoryLimit(n)
	}
	return n
}
