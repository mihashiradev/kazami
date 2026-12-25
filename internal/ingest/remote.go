package ingest

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/klauspost/compress/zstd"
	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/prompb"

	"github.com/mihashiradev/kazami/internal/platform/realip"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const bodyTimeout = 30 * time.Second

var (
	errTooLarge = errors.New("the request is too large")
	errEncoding = errors.New("unknown Content-Encoding")
)

// secret reads the key of a request. Many programs can only do basic authentication, there the
// key is the password.
func secret(authorization string) string {
	scheme, value, _ := strings.Cut(authorization, " ")
	switch strings.ToLower(scheme) {
	case "bearer":
		return strings.TrimSpace(value)
	case "basic":
		r := http.Request{Header: http.Header{"Authorization": {authorization}}}
		_, password, _ := r.BasicAuth()
		return password
	}
	return ""
}

// readBody reads and unpacks a request.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(bodyTimeout)) // tests do not support it
	defer func() { _ = rc.SetReadDeadline(time.Time{}) }()

	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCompressed))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return nil, errTooLarge
	}
	if err != nil {
		return nil, err
	}
	return unpack(r.Header.Get("Content-Encoding"), raw)
}

func unpack(encoding string, raw []byte) ([]byte, error) {
	var from io.Reader
	switch strings.ToLower(encoding) {
	case "", "identity":
		return raw, nil
	case "snappy":
		n, err := snappy.DecodedLen(raw)
		if err != nil {
			return nil, err
		}
		if n > maxUnpacked {
			return nil, errTooLarge
		}
		return snappy.Decode(nil, raw)
	case "gzip":
		z, err := gzip.NewReader(strings.NewReader(string(raw)))
		if err != nil {
			return nil, err
		}
		from = z
	case "zstd":
		z, err := zstd.NewReader(strings.NewReader(string(raw)), zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(maxUnpacked))
		if err != nil {
			return nil, err
		}
		defer z.Close()
		from = z
	default:
		return nil, errEncoding
	}
	out, err := io.ReadAll(io.LimitReader(from, maxUnpacked+1))
	if errors.Is(err, zstd.ErrDecoderSizeExceeded) || errors.Is(err, zstd.ErrWindowSizeExceeded) || len(out) > maxUnpacked {
		return nil, errTooLarge
	}
	return out, err
}

func retryAfter(w http.ResponseWriter, after time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(after.Seconds())+1))
}

// RemoteWrite accepts Prometheus remote write 1.0. Answers are plain text: senders put them
// into their logs.
func (s *Service) RemoteWrite(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, err error) { http.Error(w, err.Error(), status) }
	ctx := r.Context()
	w.Header().Set(agentproto.HeaderBoot, s.boot)
	k, err := s.authenticate(ctx, secret(r.Header.Get("Authorization")), realip.Of(r, s.trusted))
	hostID := r.Header.Get(agentproto.HeaderHost)
	if err == nil && hostID != "" {
		k, err = s.fromHost(ctx, k, hostID)
	}
	if status := refusal(err); status != 0 {
		if status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", `Basic realm="kazami"`)
		}
		fail(status, err)
		return
	}
	var b Batch
	if err == nil {
		kind, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if kind != "" && kind != "application/x-protobuf" || params["proto"] != "" && params["proto"] != "prometheus.WriteRequest" {
			fail(http.StatusUnsupportedMediaType, errors.New("only remote write 1.0 is supported (prometheus.WriteRequest)"))
			return
		}
		var release func()
		if release, err = s.slot(ctx); err == nil {
			defer release()
			var raw []byte
			if raw, err = readBody(w, r); err == nil {
				if err = checkProto(raw, remoteShape, s.parts); err == nil {
					b, err = fromRemote(raw)
				}
			}
			switch {
			case errors.Is(err, errTooLarge):
				fail(http.StatusRequestEntityTooLarge, err)
				return
			case err != nil:
				fail(http.StatusBadRequest, fmt.Errorf("the request cannot be read: %w", err))
				return
			}
		}
	}
	var rejected map[metrics.Reason]int
	from := r.Header.Get(agentproto.HeaderSource)
	switch {
	case err != nil:
	case hostID != "" && from != "":
		err = s.writeTarget(ctx, k, hostID, from, b)
	case hostID != "":
		rejected, err = s.write(ctx, "remote_write", k, b)
	default:
		rejected, err = s.writeRemote(ctx, r, k, b)
	}
	if err == nil && hostID != "" && from == "" {
		s.sampled(ctx, k.org, hostID)
	}
	if err != nil {
		// Prometheus repeats a request after any 5xx, but after a 429 it throws the data away.
		var busy *BusyError
		if errors.As(err, &busy) {
			retryAfter(w, busy.After)
			fail(http.StatusServiceUnavailable, errors.New("the hub is busy, repeat later"))
			return
		}
		s.Log.ErrorContext(ctx, "remote write failed", "error", err)
		fail(http.StatusInternalServerError, errors.New("the hub could not write the data"))
		return
	}
	if n := lost(rejected); n > 0 {
		// The rest is written. A 400 makes Prometheus log the reason and go on.
		fail(http.StatusBadRequest, fmt.Errorf("%d points were refused (%s)", n, summary(rejected)))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func fromRemote(raw []byte) (Batch, error) {
	var req prompb.WriteRequest
	if err := req.Unmarshal(raw); err != nil {
		return Batch{}, err
	}
	b := Batch{Series: make([]Series, 0, len(req.Timeseries))}
	for _, ts := range req.Timeseries {
		b.reject(NativeHist, len(ts.Histograms))
		if len(ts.Samples) == 0 {
			continue
		}
		one := Series{Labels: make([]labels.Label, len(ts.Labels)), Points: make([]metrics.Point, len(ts.Samples))}
		for i, l := range ts.Labels {
			one.Labels[i] = labels.Label{Name: l.Name, Value: l.Value}
		}
		for i, p := range ts.Samples {
			one.Points[i] = metrics.Point{T: p.Timestamp, V: p.Value}
		}
		b.Series = append(b.Series, one)
	}
	for _, m := range req.Metadata {
		kind := strings.ToLower(m.Type.String())
		if _, ok := prompb.MetricMetadata_MetricType_name[int32(m.Type)]; !ok {
			kind = "unknown"
		}
		b.Meta = append(b.Meta, Meta{Name: m.MetricFamilyName, Type: kind, Unit: m.Unit, Help: m.Help})
	}
	return b, nil
}

// writeRemote writes remote write of a program that is not an agent.
func (s *Service) writeRemote(ctx context.Context, r *http.Request, k *key, b Batch) (map[metrics.Reason]int, error) {
	seen := seenHTTP(r, s.trusted)
	identity, name := identityRemote(k.id, r.UserAgent(), b)
	// Prometheus sends descriptions of metrics in requests of their own: they belong to the source
	// that the same program has sent series from.
	program := k.id + "|" + r.UserAgent()
	if len(b.Series) == 0 {
		s.src.mu.Lock()
		last, ok := s.src.programs[program]
		s.src.mu.Unlock()
		if !ok {
			return s.write(ctx, "remote_write", k, b)
		}
		identity = last
	} else {
		s.src.mu.Lock()
		if len(s.src.programs) > maxPrograms {
			clear(s.src.programs) // they come back with the next series
		}
		s.src.programs[program] = identity
		s.src.mu.Unlock()
	}
	seen.Name, seen.Resource = name, map[string]string{"user_agent": clip(r.UserAgent(), 300)}
	src, err := s.source(ctx, k.org, k.project, k.id, KindRemote, identity, seen)
	if errors.Is(err, errTooManySources) {
		b.reject(TooManySources, points(b))
		return b.Rejected, nil
	}
	if err != nil {
		return nil, busy(err)
	}
	return s.writeSource(ctx, "remote_write", k, src, b, seen)
}
