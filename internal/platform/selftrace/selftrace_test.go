package selftrace

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/pdata/ptrace/ptraceotlp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestOff(t *testing.T) {
	stop, err := Start(t.Context(), func(string) string { return "" }, "v1", slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	require.NoError(t, stop(t.Context()))
	r := httptest.NewRequest("GET", "/x", nil)
	same, end := Request(r, "/x")
	require.Same(t, r, same)
	end(200)
}

func TestSends(t *testing.T) {
	got := make(chan ptrace.Traces, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		req := ptraceotlp.NewExportRequest()
		if r.URL.Path != "/otlp/v1/traces" || r.Header.Get("Authorization") != "Bearer key" || req.UnmarshalProto(raw) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		got <- req.Traces()
	}))
	defer srv.Close()
	defer otel.SetTracerProvider(noop.NewTracerProvider())
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL+"/otlp")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "Authorization=Bearer key")
	t.Setenv("OTEL_SERVICE_NAME", "my-hub")
	stop, err := Start(t.Context(), os.Getenv, "v1", slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	_, end := Step(context.Background(), "alone", "")
	end(nil)
	in := httptest.NewRequest("GET", "/orgs/secret", nil)
	in.Header.Set("traceparent", "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01")
	r, done := Request(in, "/orgs/{org}")
	_, end = Step(r.Context(), "promql", "up")
	end(errors.New("broken"))
	done(500)
	require.NoError(t, stop(t.Context()))

	td := <-got
	require.Equal(t, 2, td.SpanCount(), "a step without a request is not recorded")
	rs := td.ResourceSpans().At(0)
	service, _ := rs.Resource().Attributes().Get("service.name")
	require.Equal(t, "my-hub", service.Str())
	spans := rs.ScopeSpans().At(0).Spans()
	require.Equal(t, []string{"promql", "GET /orgs/{org}"}, []string{spans.At(0).Name(), spans.At(1).Name()})
	require.Equal(t, "0af7651916cd43dd8448eb211c80319c", spans.At(1).TraceID().String())
	require.Equal(t, spans.At(1).SpanID(), spans.At(0).ParentSpanID())
	require.Equal(t, ptrace.StatusCodeError, spans.At(1).Status().Code())
}
