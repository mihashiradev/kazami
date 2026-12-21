package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/mihashiradev/kazami/internal/config"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/httpapi"
	"github.com/mihashiradev/kazami/internal/platform/datadir"
	"github.com/mihashiradev/kazami/internal/platform/supervisor"
	"github.com/mihashiradev/kazami/internal/service/account"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/service/org"
	"github.com/mihashiradev/kazami/internal/service/setup"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/version"
	"github.com/mihashiradev/kazami/web"
)

const (
	drainTimeout = 30 * time.Second // for HTTP requests in flight
	closeTimeout = 60 * time.Second // for background services and storage
)

var errStopping = errors.New("hub is stopping")

// serve runs the hub until ctx is done. started, if set, receives the listener address.
func serve(ctx context.Context, cfg config.Config, log *slog.Logger, started func(net.Addr)) (err error) {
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

	db, err := meta.Open(ctx, dir.MetaDB())
	if err != nil {
		return err
	}
	sup := supervisor.New(ctx, log)
	defer func() {
		// ctx is already done here.
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancel()
		err = errors.Join(err, sup.Stop(closeCtx), db.Close(closeCtx))
	}()
	if err := db.BindKey(ctx, keys); err != nil {
		return err
	}
	sup.Go("meta-maintenance", db.Maintain)

	c := newCore(cfg, db, keys, log)
	c.Go = func(name string, job func(context.Context) error) { sup.Go(name, job) }
	authSvc := auth.New(c)
	setupSvc := setup.New(c, authSvc)
	if err := setupSvc.Start(ctx); err != nil {
		return err
	}
	sup.Go("housekeeping", authSvc.Housekeeping)

	orgSvc := org.New(c)
	c.Go("delete-orgs", orgSvc.Purge)

	var stopping atomic.Bool
	srv := &http.Server{
		Handler: httpapi.New(httpapi.Deps{
			Core:           c,
			UI:             web.Handler(),
			TrustedProxies: cfg.TrustedProxies,
			Setup:          setupSvc,
			Auth:           authSvc,
			Account:        account.New(c, authSvc),
			Org:            orgSvc,
			Ready: func(ctx context.Context) error {
				if stopping.Load() {
					return errStopping
				}
				return db.Ping(ctx)
			},
		}),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelDebug),
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	log.Info("hub is ready", "http_addr", ln.Addr().String())
	if started != nil {
		started(ln.Addr())
	}

	select {
	case err := <-served:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	log.Info("stopping")
	stopping.Store(true)
	drainCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), drainTimeout)
	defer cancel()
	if err := srv.Shutdown(drainCtx); err != nil {
		log.Warn("some requests did not finish in time", "error", err)
		_ = srv.Close()
	}
	return nil
}
