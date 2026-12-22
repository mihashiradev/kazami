package ingest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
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
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/pkg/agentproto"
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

// message is a request of OTLP, answer is an answer to it.
type (
	message interface {
		UnmarshalJSON(raw []byte) error
		UnmarshalProto(raw []byte) error
	}
	answer interface {
		MarshalJSON() ([]byte, error)
		MarshalProto() ([]byte, error)
	}
)

func (s *Service) exportMetrics(ctx context.Context, proto string, k *key, req pmetricotlp.ExportRequest, from Seen) (pmetricotlp.ExportResponse, error) {
	res := pmetricotlp.NewExportResponse()
	var rejected map[metrics.Reason]int
	var err error
	if k.host != "" {
		var b Batch
		if b, err = fromOTLP(req.Metrics(), s.parts); err == nil {
			rejected, err = s.write(ctx, proto, k, b)
		}
	} else {
		var parts []part
		if parts, err = fromOTLPParts(req.Metrics(), s.parts); err == nil {
			rejected, err = s.writeParts(ctx, proto, k, parts, from)
		}
	}
	if err != nil {
		return res, err
	}
	if n := lost(rejected); n > 0 {
		res.PartialSuccess().SetRejectedDataPoints(int64(n))
		res.PartialSuccess().SetErrorMessage(summary(rejected))
	}
	return res, nil
}

func (s *Service) exportLogs(ctx context.Context, proto string, k *key, req plogotlp.ExportRequest, batch LogBatch, from Seen) (plogotlp.ExportResponse, error) {
	res := plogotlp.NewExportResponse()
	var rejected map[metrics.Reason]int
	var err error
	if k.host != "" {
		rows, refused := fromOTLPLogs(req.Logs(), k.host, s.Now())
		batch.Rows = rows
		rejected, err = s.writeLogs(ctx, proto, k, batch, refused)
	} else {
		rejected, err = s.writeLogParts(ctx, proto, k, req.Logs(), from)
	}
	if err != nil {
		return res, err
	}
	if n := lost(rejected); n > 0 {
		res.PartialSuccess().SetRejectedLogRecords(int64(n))
		res.PartialSuccess().SetErrorMessage(linesText(rejected))
	}
	return res, nil
}

// OTLPMetrics accepts metrics over OTLP/HTTP.
func (s *Service) OTLPMetrics(w http.ResponseWriter, r *http.Request) {
	req := pmetricotlp.NewExportRequest()
	s.otlpHTTP(w, r, req, metricsShape, func(ctx context.Context, k *key) (answer, error) {
		return s.exportMetrics(ctx, "otlp_http", k, req, seenHTTP(r, s.trusted))
	})
}

// OTLPLogs accepts logs over OTLP/HTTP. Agents send theirs here too.
func (s *Service) OTLPLogs(w http.ResponseWriter, r *http.Request) {
	req := plogotlp.NewExportRequest()
	s.otlpHTTP(w, r, req, logsShape, func(ctx context.Context, k *key) (answer, error) {
		if k.host == "" {
			return s.exportLogs(ctx, "otlp_http", k, req, LogBatch{}, seenHTTP(r, s.trusted))
		}
		return s.exportLogs(ctx, "agent", k, req, LogBatch{ID: clip(r.Header.Get(agentproto.HeaderBatch), 64), Replay: r.Header.Get(agentproto.HeaderReplay) == "1"}, Seen{})
	})
}

func (s *Service) otlpHTTP(w http.ResponseWriter, r *http.Request, req message, of *shape, run func(ctx context.Context, k *key) (answer, error)) {
	w.Header().Set(agentproto.HeaderBoot, s.boot)
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != typeProto && kind != typeJSON {
		http.Error(w, "Content-Type must be "+typeProto+" or "+typeJSON, http.StatusUnsupportedMediaType)
		return
	}
	res, err := s.otlpRead(w, r, kind, req, of, run)
	if hostID := r.Header.Get(agentproto.HeaderHost); hostID != "" {
		if status := refusal(err); status != 0 { // agents know what these codes mean
			http.Error(w, err.Error(), status)
			return
		}
	}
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

func (s *Service) otlpRead(w http.ResponseWriter, r *http.Request, kind string, req message, of *shape, run func(ctx context.Context, k *key) (answer, error)) (answer, error) {
	ctx := r.Context()
	k, err := s.authenticate(ctx, secret(r.Header.Get("Authorization")), realip.Of(r, s.trusted))
	if hostID := r.Header.Get(agentproto.HeaderHost); err == nil && hostID != "" {
		k, err = s.fromHost(ctx, k, hostID)
	}
	if err != nil {
		return nil, err
	}
	release, err := s.slot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	raw, err := readBody(w, r)
	if err == nil {
		err = s.decode(raw, kind, req, of)
	}
	if errors.Is(err, errTooLarge) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	return run(ctx, k)
}

// decode reads a request after a look at how much memory it is going to take.
func (s *Service) decode(raw []byte, kind string, req message, of *shape) error {
	if kind == typeJSON {
		if err := checkJSON(raw, s.parts); err != nil {
			return err
		}
		return req.UnmarshalJSON(raw)
	}
	if err := checkProto(raw, of, s.parts); err != nil {
		return err
	}
	return req.UnmarshalProto(raw)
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
	mux.HandleFunc("POST /v1/logs", s.OTLPLogs)
	mux.HandleFunc("/v1/traces", s.Traces)
	return mux
}

// rawCodec leaves messages as they are: the hub decodes them itself, after its checks.
type rawCodec struct{}

func (rawCodec) Name() string { return "proto" }

func (rawCodec) Marshal(v any) ([]byte, error) {
	raw, ok := v.(*[]byte)
	if !ok {
		return nil, fmt.Errorf("unexpected type of an answer: %T", v)
	}
	return *raw, nil
}

func (rawCodec) Unmarshal(raw []byte, v any) error {
	to, ok := v.(*[]byte)
	if !ok {
		return fmt.Errorf("unexpected type of a request: %T", v)
	}
	*to = raw
	return nil
}

// otlpGRPC answers one call. The call is served as a stream of one message, because for usual
// calls the library reads and unpacks the message before anybody can ask for the key.
func (s *Service) otlpGRPC(stream grpc.ServerStream, req message, of *shape, run func(ctx context.Context, k *key, from Seen) (answer, error)) (err error) {
	ctx := stream.Context()
	defer func() {
		if p := recover(); p != nil {
			s.Log.ErrorContext(ctx, "otlp panic", "panic", p, "stack", string(debug.Stack()))
			err = status.Error(codes.Internal, "the hub could not read the data")
		}
	}()
	md, _ := metadata.FromIncomingContext(ctx)
	remote := ""
	if p, ok := peer.FromContext(ctx); ok {
		remote = p.Addr.String()
	}
	ip := realip.Find(remote, md.Get("x-forwarded-for"), s.trusted)
	k, err := s.authenticate(ctx, secret(strings.Join(md.Get("authorization"), "")), ip)
	if err != nil {
		return s.statusOf(ctx, err).Err()
	}
	release, err := s.slot(ctx)
	if err != nil {
		return s.statusOf(ctx, err).Err()
	}
	defer release()
	raw, err := receive(stream)
	if err != nil {
		return err // it already has a status
	}
	if err := s.decode(raw, typeProto, req, of); errors.Is(err, errTooLarge) {
		return s.statusOf(ctx, err).Err()
	} else if err != nil {
		return s.statusOf(ctx, fmt.Errorf("%w: %w", errUnreadable, err)).Err()
	}
	res, err := run(ctx, k, Seen{Transport: "gRPC", Addr: ip.String(), Version: product(strings.Join(md.Get("user-agent"), " "))})
	if err != nil {
		return s.statusOf(ctx, err).Err()
	}
	body, err := res.MarshalProto()
	if err != nil {
		return status.Error(codes.Internal, "no answer")
	}
	return stream.SendMsg(&body)
}

// receive reads the only message of a call. A sender that is too slow must not hold a slot.
func receive(stream grpc.ServerStream) ([]byte, error) {
	type message struct {
		raw []byte
		err error
	}
	got := make(chan message, 1)
	go func() {
		var m message
		m.err = stream.RecvMsg(&m.raw) // it ends together with the call at the latest
		got <- m
	}()
	late := time.NewTimer(bodyTimeout)
	defer late.Stop()
	select {
	case m := <-got:
		if errors.Is(m.err, io.EOF) {
			return nil, status.Error(codes.InvalidArgument, "the request is empty")
		}
		return m.raw, m.err
	case <-late.C:
		return nil, status.Error(codes.DeadlineExceeded, "the request came too slowly")
	}
}

func (s *Service) grpcMetrics(_ any, stream grpc.ServerStream) error {
	req := pmetricotlp.NewExportRequest()
	return s.otlpGRPC(stream, req, metricsShape, func(ctx context.Context, k *key, from Seen) (answer, error) {
		return s.exportMetrics(ctx, "otlp_grpc", k, req, from)
	})
}

func (s *Service) grpcLogs(_ any, stream grpc.ServerStream) error {
	req := plogotlp.NewExportRequest()
	return s.otlpGRPC(stream, req, logsShape, func(ctx context.Context, k *key, from Seen) (answer, error) {
		return s.exportLogs(ctx, "otlp_grpc", k, req, LogBatch{}, from)
	})
}

// GRPC makes the OTLP/gRPC server.
func (s *Service) GRPC() *grpc.Server {
	srv := grpc.NewServer(
		grpc.ForceServerCodec(rawCodec{}),
		grpc.MaxRecvMsgSize(maxCompressed),
		grpc.MaxHeaderListSize(32<<10),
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
	for name, serve := range map[string]grpc.StreamHandler{
		"opentelemetry.proto.collector.metrics.v1.MetricsService": s.grpcMetrics,
		"opentelemetry.proto.collector.logs.v1.LogsService":       s.grpcLogs,
	} {
		srv.RegisterService(&grpc.ServiceDesc{ServiceName: name, HandlerType: (*any)(nil), Streams: []grpc.StreamDesc{{StreamName: "Export", Handler: serve, ClientStreams: true}}}, nil)
	}
	return srv
}
