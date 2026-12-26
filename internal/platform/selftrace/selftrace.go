// Package selftrace records what the hub does with requests of people as traces of OpenTelemetry. It is
// off until OTEL_EXPORTER_OTLP_ENDPOINT or OTEL_EXPORTER_OTLP_TRACES_ENDPOINT says where to send them;
// the other standard variables work too. The hub may send them to itself: it does not trace what
// programs and agents send, so there is no circle.
package selftrace

import (
	"context"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const name = "github.com/mihashiradev/kazami"

var remote = propagation.TraceContext{}

// Start turns traces on if the environment asks for it. stop sends the last ones.
func Start(ctx context.Context, getenv func(string) string, version string, log *slog.Logger) (stop func(context.Context) error, err error) {
	if getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" || getenv("OTEL_SDK_DISABLED") == "true" {
		return func(context.Context) error { return nil }, nil
	}
	out, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	// The later ones win, so the variables may give another name.
	about, err := resource.New(ctx, resource.WithAttributes(attribute.String("service.name", "kazami-hub"), attribute.String("service.version", version)), resource.WithHost(), resource.WithFromEnv())
	if err != nil {
		return nil, err
	}
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { log.Warn("traces of the hub are not sent", "error", err) }))
	provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(out), sdktrace.WithResource(about))
	otel.SetTracerProvider(provider)
	log.Info("traces of the hub are on")
	return provider.Shutdown, nil
}

// Request begins the span of a request. route is its pattern, not the address: addresses have ids and
// tokens inside. The span is recorded only if end is called.
func Request(r *http.Request, route string) (_ *http.Request, end func(status int)) {
	ctx, span := otel.Tracer(name).Start(remote.Extract(r.Context(), propagation.HeaderCarrier(r.Header)), r.Method+" "+route, trace.WithSpanKind(trace.SpanKindServer))
	if !span.IsRecording() {
		return r, func(int) {}
	}
	span.SetAttributes(attribute.String("http.request.method", r.Method), attribute.String("http.route", route))
	return r.WithContext(ctx), func(status int) {
		span.SetAttributes(attribute.Int("http.response.status_code", status))
		if status >= http.StatusInternalServerError {
			span.SetStatus(codes.Error, "")
		}
		span.End()
	}
}

// Step begins a span inside of a request. Without a request there is no span: the hub does a lot in the
// background. text is a query, for example.
func Step(ctx context.Context, title, text string) (_ context.Context, end func(error)) {
	if !trace.SpanFromContext(ctx).IsRecording() {
		return ctx, func(error) {}
	}
	ctx, span := otel.Tracer(name).Start(ctx, title, trace.WithAttributes(attribute.String("db.query.text", text)))
	return ctx, func(err error) {
		if err != nil {
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}
}
