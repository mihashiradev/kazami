// Package kube reads Kubernetes: the pods of one node for its agent, and the whole cluster for the agent
// that tells about it. It asks only for what it shows, so there is no need for the big library.
package kube

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	account     = "/var/run/secrets/kubernetes.io/serviceaccount"
	callLimit   = 30 * time.Second
	dialLimit   = 10 * time.Second
	maxRefusal  = 64 << 10
	maxDocument = 64 << 20
)

// Client asks the API of a cluster with the account of the pod.
type Client struct {
	base  string
	http  *http.Client
	token func() (string, error)
	roots *x509.CertPool
}

// InCluster makes a client for the cluster that the agent works in.
func InCluster() (*Client, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, errors.New("the agent does not work in a pod of Kubernetes: there is no KUBERNETES_SERVICE_HOST")
	}
	raw, err := os.ReadFile(filepath.Join(account, "ca.crt"))
	if err != nil {
		return nil, fmt.Errorf("the pod has no account: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(raw) {
		return nil, errors.New("the certificate of the cluster is not readable")
	}
	// The cluster changes the token all the time, so it is read anew for every request.
	token := func() (string, error) {
		raw, err := os.ReadFile(filepath.Join(account, "token"))
		return strings.TrimSpace(string(raw)), err
	}
	return newClient("https://"+net.JoinHostPort(host, port), roots, token), nil
}

func newClient(base string, roots *x509.CertPool, token func() (string, error)) *Client {
	return &Client{base: base, roots: roots, token: token, http: &http.Client{
		CheckRedirect: noRedirect,
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: dialLimit}).DialContext, TLSHandshakeTimeout: dialLimit, ResponseHeaderTimeout: callLimit, IdleConnTimeout: time.Minute,
			TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true,
			// A watch is silent for minutes, so a dead connection would not be noticed.
			HTTP2: &http.HTTP2Config{SendPingTimeout: 30 * time.Second, PingTimeout: 15 * time.Second},
		},
	}}
}

// noRedirect keeps the token from another address.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// StatusError is a refusal of the cluster.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string { return fmt.Sprintf("%d: %s", e.Code, e.Message) }

func statusOf(err error) int {
	var e *StatusError
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

func (c *Client) get(ctx context.Context, path string, query url.Values) (*http.Response, error) {
	return get(ctx, c.http, c.base+path, query, c.token)
}

func get(ctx context.Context, client *http.Client, address string, query url.Values, token func() (string, error)) (*http.Response, error) {
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	key, err := token()
	if err != nil {
		return nil, fmt.Errorf("the token of the pod is not readable: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, plain(err)
	}
	if res.StatusCode == http.StatusOK {
		return res, nil
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, maxRefusal))
	var status struct{ Message string }
	if json.Unmarshal(raw, &status) != nil || status.Message == "" {
		status.Message = http.StatusText(res.StatusCode)
	}
	return nil, &StatusError{res.StatusCode, status.Message}
}

// plain drops the address from an error: it is long and says nothing new.
func plain(err error) error {
	var e *url.Error
	if errors.As(err, &e) {
		return e.Err
	}
	return err
}

func (c *Client) json(ctx context.Context, path string, query url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	res, err := c.get(ctx, path, query)
	if err != nil {
		return err
	}
	return decode(res, out)
}

func decode(res *http.Response, out any) error {
	defer func() { _ = res.Body.Close() }()
	return json.NewDecoder(io.LimitReader(res.Body, maxDocument)).Decode(out)
}

// systemNamespace is in every cluster and lives as long as it, so its id is the id of the cluster.
const systemNamespace = "kube-system"

// ClusterID returns what tells this cluster from others.
func (c *Client) ClusterID(ctx context.Context) (string, error) {
	var ns struct{ Metadata objectMeta }
	err := c.json(ctx, "/api/v1/namespaces/"+systemNamespace, nil, &ns)
	return ns.Metadata.UID, err
}
