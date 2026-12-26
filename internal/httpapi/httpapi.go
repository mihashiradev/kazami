// Package httpapi is the HTTP surface of the hub: routing, middleware and thin handlers.
package httpapi

import (
	"context"
	"net/http"
	"net/netip"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/ingest"
	"github.com/mihashiradev/kazami/internal/platform/selftrace"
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
	"github.com/mihashiradev/kazami/internal/sso"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	readyTimeout = 2 * time.Second
	apiPrefix    = "/api/v1"
)

// Deps are the dependencies of the HTTP layer.
type Deps struct {
	*core.Core
	// UI serves everything that is not an API path.
	UI http.Handler
	// Ready reports why the hub cannot serve requests, or nil.
	Ready func(ctx context.Context) error
	// TrustedProxies are the networks whose X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix

	Setup   *setup.Service
	Auth    *auth.Service
	Account *account.Service
	Org     *org.Service

	Instance   *instance.Service
	Alerts     *alerts.Service
	Notify     *notify.Service
	Hosts      *hosts.Service
	Checks     *checks.Service
	Live       *live.Bus
	Ingest     *ingest.Service
	Sources    *sources.Service
	Dashboards *dashboards.Service
	Search     *search.Service
	AI         *ai.Service
	Telemetry  *telemetry.Service
	// OTLPGRPCAddr is the address of the listener, empty if it is off. Programs are shown its port.
	OTLPGRPCAddr string
	// SyslogAddr is the address of syslog, empty if it is off.
	SyslogAddr string
	// AgentImage is the container image in the commands that install an agent.
	AgentImage string
}

// setupRetry is short: a person waits for the first graphs.
const setupRetry = "3"

type api struct{ Deps }

// New builds the root handler.
func New(d Deps) http.Handler {
	a := &api{d}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		// The wizard finds the hub behind its public address by the instance name.
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "instance": d.Setup.InstanceID()})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := d.Ready(ctx); err != nil {
			// The reason goes to the log only: this endpoint is public.
			d.Log.WarnContext(ctx, "not ready", "error", err, "request_id", w.Header().Get(headerRequestID))
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	for _, rt := range a.routes() {
		mux.Handle(rt.method+" "+apiPrefix+rt.path, a.handler(rt))
	}
	// Programs that send data have their own keys and formats of errors.
	for path, take := range map[string]http.HandlerFunc{
		agentproto.PathMetrics: d.Ingest.RemoteWrite, agentproto.PathReport: d.Ingest.Report, agentproto.PathActions: d.Ingest.Actions, agentproto.PathCluster: d.Ingest.Cluster,
		"/otlp/v1/metrics": d.Ingest.OTLPMetrics, agentproto.PathLogs: d.Ingest.OTLPLogs, "/otlp/v1/traces": d.Ingest.Traces,
	} {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			if !d.Setup.Configured() {
				// The agent next to a new hub waits here. Its key does not exist yet, but it is not wrong.
				w.Header().Set("Retry-After", setupRetry)
				a.fail(w, r, errSetupRequired())
				return
			}
			take(w, r)
		})
	}
	mux.Handle(pathMCP, a.mcp())
	// Machine clients must never receive the UI page instead of an error. Under /.well-known/ they look
	// for OAuth, which the hub does not have.
	for _, prefix := range []string{"/api/", "/agent/", "/otlp/", pathMCP + "/", "/.well-known/"} {
		mux.HandleFunc(prefix, func(w http.ResponseWriter, r *http.Request) {
			if !d.Setup.Configured() {
				a.fail(w, r, errSetupRequired())
				return
			}
			a.fail(w, r, apperr.NotFound())
		})
	}
	a.ssoPages(mux)
	mux.Handle("/", d.UI)

	// Browsers tell where a request comes from; pages of other sites may not change anything here.
	origin := http.NewCrossOriginProtection()
	_ = origin.AddTrustedOrigin(d.PublicURL.String())      // checked at start, always valid
	origin.AddInsecureBypassPattern("POST " + sso.SAMLACS) // the form comes from the provider and is signed by it
	origin.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.fail(w, r, apperr.New(http.StatusForbidden, "cross_origin", "err.csrf"))
	}))

	return withRequestID(withLog(d.Log, a.withRecover(withSecurityHeaders(d.PublicURL.Scheme == "https", origin.Handler(mux)))))
}

func (a *api) handler(rt route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, end := selftrace.Request(r, apiPrefix+rt.path)
		defer func() {
			// A stream of events lasts as long as somebody looks at the page.
			if rec, ok := w.(*recorder); ok && w.Header().Get("Content-Type") != typeEvents {
				end(rec.status)
			}
		}()
		c := &call{w: w, r: r, client: a.clientOf(r)}
		if err := a.admit(rt, c); err != nil {
			a.fail(w, r, err)
			return
		}
		if err := rt.endpoint.serve(r.Context(), c); err != nil {
			a.fail(w, r, err)
		}
	})
}
