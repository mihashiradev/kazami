// Package deliver brings data to the hub: it repeats requests, keeps what the hub has not taken
// on the disk, and repeats the last data if the hub was restarted.
package deliver

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/encoding/protowire"

	"github.com/mihashiradev/kazami/internal/version"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	requestTimeout = 30 * time.Second
	maxAnswer      = 1 << 20

	minPause = time.Second
	maxPause = time.Minute
)

// Hub is the address where everything goes.
type Hub struct {
	base, token, hostID string
	http                *http.Client
	boot                atomic.Pointer[string]
}

// HubOptions are the settings of the connection.
type HubOptions struct {
	URL           *url.URL
	Token, HostID string
	Insecure      bool
	CAFile        string
	// Pin is the key of a hub that signs its certificate itself.
	Pin string
	// Connect replaces the host and port of URL for connections; the certificate is still the one of URL.
	Connect string
}

// NewHub prepares the connection.
func NewHub(o HubOptions) (*Hub, error) {
	conf := &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: o.Insecure} //nolint:gosec // only if the owner asks for it
	if o.CAFile != "" {
		raw, err := os.ReadFile(o.CAFile)
		if err != nil {
			return nil, fmt.Errorf("KAZAMI_CA_FILE: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(raw) {
			return nil, errors.New("KAZAMI_CA_FILE has no certificates in the PEM format")
		}
		conf.RootCAs = pool
	}
	if o.Pin != "" {
		// The key is known, so neither the name nor an authority matters.
		conf.InsecureSkipVerify = true //nolint:gosec // VerifyConnection below compares the key with the pin
		conf.VerifyConnection = func(s tls.ConnectionState) error {
			if !agentproto.SamePin(o.Pin, s.PeerCertificates[0].RawSubjectPublicKeyInfo) {
				return errors.New("its certificate has another key than KAZAMI_HUB_PIN: this is not the hub, or its data was lost")
			}
			return nil
		}
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment, TLSClientConfig: conf, ForceAttemptHTTP2: true,
		MaxIdleConnsPerHost: 3, IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 10 * time.Second,
	}
	if o.Connect != "" {
		transport.Proxy = nil
		transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, o.Connect)
		}
	}
	return &Hub{
		base: strings.TrimRight(o.URL.String(), "/"), token: o.Token, hostID: o.HostID,
		http: &http.Client{
			Timeout:   requestTimeout,
			Transport: transport,
			// A redirect would turn POST into GET.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Boot identifies the present run of the hub, empty until its first answer.
func (h *Hub) Boot() string {
	if p := h.boot.Load(); p != nil {
		return *p
	}
	return ""
}

// Alive asks whether the hub works. Only its own answer counts: a proxy in front of it may answer
// while the hub is down.
func (h *Hub) Alive(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.base+agentproto.PathReady, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "kazami-agent/"+version.Version)
	res, err := h.http.Do(req)
	if err != nil {
		var addr *url.Error
		if errors.As(err, &addr) {
			err = addr.Err
		}
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the answer is %d %s", res.StatusCode, http.StatusText(res.StatusCode))
	}
	var body struct {
		Status string `json:"status"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&body) != nil || body.Status != "ok" {
		return errors.New("something else answers at its address")
	}
	return nil
}

// StatusError is an answer of the hub that is not a success.
type StatusError struct {
	Status int
	After  time.Duration // the hub asked to wait
	Text   string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("the hub answered %d: %s", e.Status, e.Text)
}

// StatusOf returns the HTTP status of an error, 0 if there was no answer.
func StatusOf(err error) int {
	var e *StatusError
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

// Post sends a body and returns the answer.
func (h *Hub) Post(ctx context.Context, path, encoding string, body []byte, headers ...string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+h.token)
	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("Content-Encoding", encoding)
	req.Header.Set("User-Agent", "kazami-agent/"+version.Version)
	req.Header.Set(agentproto.HeaderHost, h.hostID)
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := h.http.Do(req)
	if err != nil {
		var addr *url.Error
		if errors.As(err, &addr) {
			err = addr.Err
		}
		return nil, fmt.Errorf("the hub is not reachable: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if boot := res.Header.Get(agentproto.HeaderBoot); boot != "" {
		h.boot.Store(&boot)
	}
	if res.StatusCode/100 == 2 {
		return answer, err
	}
	if res.Header.Get("Content-Type") == "application/x-protobuf" {
		answer = statusText(answer)
	}
	e := &StatusError{Status: res.StatusCode, Text: strings.TrimSpace(string(answer[:min(len(answer), 300)]))}
	if to := res.Header.Get("Location"); res.StatusCode/100 == 3 {
		e.Text = "it sends to " + to + ", check KAZAMI_HUB"
	}
	if n, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && n > 0 {
		e.After = min(time.Duration(n)*time.Second, 10*maxPause)
	}
	return nil, e
}

// statusText takes the message out of google.rpc.Status, the errors of OTLP.
func statusText(raw []byte) []byte {
	for len(raw) > 0 {
		field, kind, n := protowire.ConsumeTag(raw)
		if n < 0 {
			break
		}
		if raw = raw[n:]; field == 2 && kind == protowire.BytesType {
			text, _ := protowire.ConsumeBytes(raw)
			return text
		}
		if n = protowire.ConsumeFieldValue(field, kind, raw); n < 0 {
			break
		}
		raw = raw[n:]
	}
	return nil
}

// Pause counts how long to wait before the next attempt.
type Pause struct{ next time.Duration }

// Reset is called after a success.
func (p *Pause) Reset() { p.next = 0 }

// After returns the delay after an error: it doubles from 1 second to 1 minute and is a little
// random, so that all agents do not come back at the same moment.
func (p *Pause) After(err error) time.Duration {
	p.next = min(max(p.next*2, minPause), maxPause)
	var e *StatusError
	if errors.As(err, &e) {
		switch {
		case e.After > 0:
			return jitter(e.After)
		case refused(e.Status):
			p.next = maxPause // it needs a person, there is no hurry
		}
	}
	return jitter(p.next)
}

func jitter(d time.Duration) time.Duration {
	return time.Duration(float64(d) * (0.8 + 0.4*rand.Float64())) //nolint:gosec // not a secret
}

// refused reports whether the hub does not want this agent at all: a wrong key or address.
func refused(status int) bool {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusGone:
		return true
	}
	return status/100 == 3
}

// useless reports whether the hub will never accept this very batch.
func useless(status int) bool {
	return status/100 == 4 && !refused(status) && status != http.StatusConflict && status != http.StatusRequestTimeout && status != http.StatusTooManyRequests
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
