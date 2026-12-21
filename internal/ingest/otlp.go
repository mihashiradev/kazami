package ingest

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	_ "google.golang.org/grpc/encoding/gzip" // most collectors compress with it
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/mihashiradev/kazami/internal/platform/realip"
)

const (
	typeProto = "application/x-protobuf"
	typeJSON  = "application/json"
)

// statusOf turns an error into the form of OTLP.
func (s *Service) statusOf(ctx context.Context, err error) *status.Status {
	var busy *BusyError
	switch {
	case errors.Is(err, ErrKey):
		return status.New(codes.Unauthenticated, err.Error())
	case errors.Is(err, errTooLarge), errors.Is(err, errUnreadable):
		return status.New(codes.InvalidArgument, err.Error())
	case errors.As(err, &busy):
		st := status.New(codes.ResourceExhausted, "the hub is busy, repeat later")
		// Without this detail a sender must not repeat the request.
		if with, err := st.WithDetails(&errdetails.RetryInfo{RetryDelay: durationpb.New(busy.After)}); err == nil {
			return with
		}
		return st
	}
	if ctx.Err() == nil {
		s.Log.ErrorContext(ctx, "otlp failed", "error", err)
	}
	return status.New(codes.Unavailable, "the hub could not write the data")
}

var errUnreadable = errors.New("the request cannot be read")

func (s *Service) export(ctx context.Context, proto string, k *key, req pmetricotlp.ExportRequest) (pmetricotlp.ExportResponse, error) {
	res := pmetricotlp.NewExportResponse()
	rejected, err := s.write(ctx, proto, k, fromOTLP(req.Metrics()))
	if err != nil {
		return res, err
	}
	if n := lost(rejected); n > 0 {
		res.PartialSuccess().SetRejectedDataPoints(int64(n))
		res.PartialSuccess().SetErrorMessage(summary(rejected))
	}
	return res, nil
}

// OTLPMetrics accepts OTLP over HTTP.
func (s *Service) OTLPMetrics(w http.ResponseWriter, r *http.Request) {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != typeProto && kind != typeJSON {
		http.Error(w, "Content-Type must be "+typeProto+" or "+typeJSON, http.StatusUnsupportedMediaType)
		return
	}
	res, err := s.otlpHTTP(w, r, kind)
	if err != nil {
		answerStatus(w, kind, s.statusOf(r.Context(), err), err)
		return
	}
	var body []byte
	if kind == typeJSON {
		body, err = res.MarshalJSON()
	} else {
		body, err = res.MarshalProto()
	}
	if err != nil {
		answerStatus(w, kind, status.New(codes.Internal, "no answer"), err)
		return
	}
	w.Header().Set("Content-Type", kind)
	_, _ = w.Write(body) //nolint:gosec // protobuf or JSON, never HTML; an error means that the client is gone
}

func (s *Service) otlpHTTP(w http.ResponseWriter, r *http.Request, kind string) (none pmetricotlp.ExportResponse, err error) {
	ctx := r.Context()
	k, err := s.authenticate(ctx, secret(r.Header.Get("Authorization")), realip.Of(r, s.trusted))
	if err != nil {
		return none, err
	}
	release, err := s.slot(ctx)
	if err != nil {
		return none, err
	}
	defer release()
	raw, err := readBody(w, r)
	if errors.Is(err, errTooLarge) {
		return none, err
	}
	req := pmetricotlp.NewExportRequest()
	if err == nil {
		if kind == typeJSON {
			err = req.UnmarshalJSON(raw)
		} else {
			err = req.UnmarshalProto(raw)
		}
	}
	if err != nil {
		return none, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	return s.export(ctx, "otlp_http", k, req)
}

func answerStatus(w http.ResponseWriter, kind string, st *status.Status, err error) {
	code := http.StatusServiceUnavailable
	var busy *BusyError
	switch {
	case errors.As(err, &busy):
		code = http.StatusTooManyRequests
		retryAfter(w, busy.After)
	case errors.Is(err, errTooLarge):
		code = http.StatusRequestEntityTooLarge
	case st.Code() == codes.Unauthenticated:
		code = http.StatusUnauthorized
	case st.Code() == codes.InvalidArgument:
		code = http.StatusBadRequest
	case st.Code() == codes.Internal:
		code = http.StatusInternalServerError
	}
	var body []byte
	if kind == typeJSON {
		body, _ = protojson.Marshal(st.Proto()) // a status always has this form
	} else {
		body, _ = proto.Marshal(st.Proto())
	}
	w.Header().Set("Content-Type", kind)
	w.WriteHeader(code)
	_, _ = w.Write(body) //nolint:gosec // protobuf or JSON, never HTML
}

// Traces answers programs that send traces: the hub does not store them.
func (s *Service) Traces(w http.ResponseWriter, _ *http.Request) {
	s.refusals.WithLabelValues(string(NoTracesHere)).Inc()
	http.Error(w, "the hub does not accept traces", http.StatusNotFound)
}

// Handler serves OTLP/HTTP on its own port.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/metrics", s.OTLPMetrics)
	mux.HandleFunc("/v1/traces", s.Traces)
	return mux
}

type grpcMetrics struct {
	pmetricotlp.UnimplementedGRPCServer
	s *Service
}

func (g *grpcMetrics) Export(ctx context.Context, req pmetricotlp.ExportRequest) (res pmetricotlp.ExportResponse, err error) {
	defer func() {
		if p := recover(); p != nil {
			g.s.Log.ErrorContext(ctx, "otlp panic", "panic", p, "stack", string(debug.Stack()))
			err = status.Error(codes.Internal, "the hub could not read the data")
		}
	}()
	res = pmetricotlp.NewExportResponse()
	md, _ := metadata.FromIncomingContext(ctx)
	remote := ""
	if p, ok := peer.FromContext(ctx); ok {
		remote = p.Addr.String()
	}
	k, err := g.s.authenticate(ctx, secret(strings.Join(md.Get("authorization"), "")), realip.Find(remote, md.Get("x-forwarded-for"), g.s.trusted))
	if err != nil {
		return res, g.s.statusOf(ctx, err).Err()
	}
	release, err := g.s.slot(ctx)
	if err != nil {
		return res, g.s.statusOf(ctx, err).Err()
	}
	defer release()
	res, err = g.s.export(ctx, "otlp_grpc", k, req)
	if err != nil {
		return res, g.s.statusOf(ctx, err).Err()
	}
	return res, nil
}

// GRPC makes the OTLP/gRPC server.
func (s *Service) GRPC() *grpc.Server {
	srv := grpc.NewServer(
		grpc.MaxRecvMsgSize(maxCompressed),
		grpc.MaxConcurrentStreams(100),
		grpc.ConnectionTimeout(20*time.Second),
		grpc.KeepaliveParams(keepalive.ServerParameters{MaxConnectionIdle: 15 * time.Minute}),
		grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
			method, _ := grpc.MethodFromServerStream(stream)
			if strings.Contains(method, "TraceService") {
				s.refusals.WithLabelValues(string(NoTracesHere)).Inc()
			}
			return status.Error(codes.Unimplemented, "the hub does not accept "+method)
		}),
	)
	pmetricotlp.RegisterGRPCServer(srv, &grpcMetrics{s: s})
	return srv
}
