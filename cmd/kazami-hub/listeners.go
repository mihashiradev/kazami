package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof" // served by the listener of metrics only, to this machine
	"net/netip"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/net/netutil"
	"google.golang.org/grpc"

	"github.com/mihashiradev/kazami/internal/meter"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/version"
)

// listeners are the addresses where the hub answers.
type listeners struct {
	log    *slog.Logger
	addrs  map[string]net.Addr
	stops  []func(context.Context) error
	failed chan error
}

func newListeners(log *slog.Logger) *listeners {
	return &listeners{log: log, addrs: map[string]net.Addr{}, failed: make(chan error, 8)}
}

func (l *listeners) start(ctx context.Context, name, addr string, serve func(net.Listener) error, stop func(context.Context) error) error {
	if addr == "" {
		return nil
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen (%s): %w", name, err)
	}
	l.addrs[name] = ln.Addr()
	l.stops = append(l.stops, stop)
	go func() { l.failed <- fmt.Errorf("%s server: %w", name, serve(ln)) }()
	return nil
}

func (l *listeners) http(ctx context.Context, name, addr string, h http.Handler, bodyTimeout time.Duration) error {
	return l.https(ctx, name, addr, h, bodyTimeout, nil)
}

// https serves plain HTTP when there is no TLS configuration.
func (l *listeners) https(ctx context.Context, name, addr string, h http.Handler, bodyTimeout time.Duration, secure *tls.Config) error {
	srv := &http.Server{
		Handler:           h,
		TLSConfig:         secure,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       bodyTimeout,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(l.log.Handler(), slog.LevelDebug),
	}
	run := srv.Serve
	if secure != nil {
		run = func(ln net.Listener) error { return srv.ServeTLS(ln, "", "") }
	}
	return l.start(ctx, name, addr, run, func(ctx context.Context) error {
		err := srv.Shutdown(ctx)
		if err != nil {
			_ = srv.Close()
		}
		return err
	})
}

// maxGRPC is how many programs may be connected at once. Every connection has its own buffers.
const maxGRPC = 4000

func (l *listeners) grpc(ctx context.Context, name, addr string, srv *grpc.Server) error {
	serve := func(ln net.Listener) error { return srv.Serve(netutil.LimitListener(ln, maxGRPC)) }
	return l.start(ctx, name, addr, serve, func(ctx context.Context) error {
		done := make(chan struct{})
		go func() { srv.GracefulStop(); close(done) }()
		select {
		case <-done:
			return nil
		case <-ctx.Done():
			srv.Stop()
			return ctx.Err()
		}
	})
}

// syslog opens the ports of syslog. A hub without the right to use port 514 works without them.
func (l *listeners) syslog(ctx context.Context, addr string) (net.PacketConn, net.Listener) {
	if addr == "" {
		return nil, nil
	}
	cfg := net.ListenConfig{}
	udp, err := cfg.ListenPacket(ctx, "udp", addr)
	if err != nil {
		l.log.Warn("syslog over UDP is off: the port cannot be used; --syslog-addr chooses another one", "error", err)
		udp = nil
	} else {
		l.addrs["syslog-udp"] = udp.LocalAddr()
	}
	tcp, err := cfg.Listen(ctx, "tcp", addr)
	if err != nil {
		l.log.Warn("syslog over TCP is off: the port cannot be used; --syslog-addr chooses another one", "error", err)
		tcp = nil
	} else {
		l.addrs["syslog-tcp"] = tcp.Addr()
	}
	return udp, tcp
}

// stop finishes the requests in flight on all addresses at the same time.
func (l *listeners) stop(ctx context.Context) error {
	errs := make([]error, len(l.stops))
	var wg sync.WaitGroup
	for i, stop := range l.stops {
		wg.Go(func() { errs[i] = stop(ctx) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

// newRegistry holds the metrics of the hub about itself.
func newRegistry(stores *manager.Manager) *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	meter.Register(reg)
	prometheus.WrapRegistererWith(prometheus.Labels{"version": version.Version, "commit": version.Commit}, reg).
		MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "kazami_build_info", Help: "Version of the hub."}, func() float64 { return 1 }))
	for name, of := range map[string]func(manager.Stats) manager.Kind{
		"metrics": func(s manager.Stats) manager.Kind { return s.Metrics },
		"logs":    func(s manager.Stats) manager.Kind { return s.Logs },
		"traces":  func(s manager.Stats) manager.Kind { return s.Traces },
	} {
		kind := prometheus.Labels{"kind": name}
		reg.MustRegister(
			prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "kazami_store_open", Help: "Stores open now.", ConstLabels: kind},
				func() float64 { return float64(of(stores.Stats()).Open) }),
			prometheus.NewCounterFunc(prometheus.CounterOpts{Name: "kazami_store_errors_total", Help: "Failed openings of stores.", ConstLabels: kind},
				func() float64 { return float64(of(stores.Stats()).Errors) }),
		)
	}
	reg.MustRegister(
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "kazami_head_series", Help: "Active series in open stores."},
			func() float64 { return float64(stores.Stats().Series) }),
	)
	return reg
}

func metricsHandler(reg *prometheus.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	mux.Handle("GET /debug/pprof/", onlyHere(http.HandlerFunc(pprof.Index)))
	mux.Handle("GET /debug/pprof/profile", onlyHere(http.HandlerFunc(pprof.Profile)))
	return mux
}

// onlyHere hides profiles from other machines: they show what the hub does and cost processor time.
func onlyHere(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if from, err := netip.ParseAddrPort(r.RemoteAddr); err != nil || !from.Addr().Unmap().IsLoopback() {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
}
