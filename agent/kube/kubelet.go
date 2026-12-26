package kube

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/agent/wire"
)

const (
	kubeletPort = 10250
	// statsFresh is for how long one answer is enough: every container asks for its part of it.
	statsFresh = 5 * time.Second
)

// kubelet is the program that runs the pods of a node. It counts what they use.
type kubelet struct {
	client *Client
	http   *http.Client

	reading sync.Mutex // one question at a time

	mu      sync.Mutex
	address string
	read    time.Time
	last    stats
	err     error
}

type stats struct {
	Node struct {
		Memory memoryStats
		FS     struct{ CapacityBytes uint64 }
	}
	Pods []struct {
		PodRef     struct{ Name, Namespace string }
		Containers []struct {
			Name string
			CPU  struct {
				Time                 time.Time
				UsageCoreNanoSeconds *uint64
			}
			Memory memoryStats
		}
		Network *struct{ RxBytes, TxBytes uint64 }
		Volume  []struct {
			UsedBytes, CapacityBytes *uint64
			PVCRef                   *struct{ Name, Namespace string }
		}
	}
}

type memoryStats struct{ WorkingSetBytes, AvailableBytes uint64 }

func newKubelet(c *Client) *kubelet {
	k := &kubelet{client: c}
	k.http = &http.Client{CheckRedirect: noRedirect, Transport: &http.Transport{
		DialContext: (&net.Dialer{Timeout: dialLimit}).DialContext, TLSHandshakeTimeout: dialLimit, IdleConnTimeout: time.Minute, MaxIdleConns: 1,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true, VerifyConnection: k.verify}, //nolint:gosec // verify looks at it
	}}
	return k
}

var errKubelet = errors.New("nobody known has signed the certificate of kubelet, and its address is not one of this machine: the agent needs hostNetwork")

// verify checks the certificate by the authority of the cluster. Many clusters let kubelet sign it itself.
// Then the token goes only to the machine where the agent works: nobody is on the way there.
func (k *kubelet) verify(s tls.ConnectionState) error {
	rest := x509.NewCertPool()
	for _, c := range s.PeerCertificates[1:] {
		rest.AddCert(c)
	}
	if _, err := s.PeerCertificates[0].Verify(x509.VerifyOptions{Roots: k.client.roots, Intermediates: rest, DNSName: s.ServerName}); err == nil && s.ServerName != "" {
		return nil
	}
	k.mu.Lock()
	host, _, _ := net.SplitHostPort(k.address)
	k.mu.Unlock()
	if mine(host) {
		return nil
	}
	return errKubelet
}

func mine(host string) bool {
	want, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	all, _ := net.InterfaceAddrs()
	for _, a := range all {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Unmap() == want.Unmap() {
			return true
		}
	}
	return false
}

func (k *kubelet) at(host string, port int) {
	if port == 0 {
		port = kubeletPort
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if host != "" {
		k.address = net.JoinHostPort(host, strconv.Itoa(port))
	}
}

// stats reads the numbers of all pods at once. Whoever comes meanwhile waits for the same answer.
func (k *kubelet) stats(ctx context.Context) (stats, error) {
	k.reading.Lock()
	defer k.reading.Unlock()
	k.mu.Lock()
	address, last, err, fresh := k.address, k.last, k.err, time.Since(k.read) < statsFresh
	k.mu.Unlock()
	if fresh {
		return last, err
	}
	var now stats
	if address == "" {
		err = errors.New("the address of kubelet is not known")
	} else {
		now, err = k.ask(ctx, address)
	}
	if ctx.Err() != nil {
		return now, err
	}
	k.mu.Lock()
	k.last, k.err, k.read = now, err, time.Now()
	k.mu.Unlock()
	return now, err
}

func (k *kubelet) ask(ctx context.Context, address string) (out stats, err error) {
	ctx, cancel := context.WithTimeout(ctx, callLimit/2)
	defer cancel()
	res, err := get(ctx, k.http, "https://"+address+"/stats/summary", nil, k.client.token)
	if err == nil {
		err = decode(res, &out)
	}
	if err != nil {
		err = &kubeletError{err}
	}
	return out, err
}

type kubeletError struct{ cause error }

func (e *kubeletError) Error() string { return "kubelet: " + e.cause.Error() }
func (e *kubeletError) Unwrap() error { return e.cause }

// Stats reads the counters of a container.
func (e *Engine) Stats(ctx context.Context, id string) (out docker.Stats, err error) {
	p, c, err := e.find(id)
	if err != nil {
		return out, err
	}
	all, err := e.kubelet.stats(ctx)
	if err != nil {
		return out, err
	}
	for _, pod := range all.Pods {
		if pod.PodRef.Name != p.Metadata.Name || pod.PodRef.Namespace != p.Metadata.Namespace {
			continue
		}
		for _, one := range pod.Containers {
			if one.Name != c.Name || one.CPU.UsageCoreNanoSeconds == nil {
				continue
			}
			out.Read, out.CPUStats.CPUUsage.TotalUsage = one.CPU.Time, *one.CPU.UsageCoreNanoSeconds
			out.MemoryStats.Usage = one.Memory.WorkingSetBytes
			if out.MemoryStats.Limit = c.Resources.Limits.Memory.bytes(); out.MemoryStats.Limit == 0 {
				out.MemoryStats.Limit = all.Node.Memory.WorkingSetBytes + all.Node.Memory.AvailableBytes
			}
			if pod.Network != nil && c.Name == p.main() && !p.Spec.HostNetwork { // all containers of a pod have one network
				out.Networks = map[string]docker.NetworkStats{podNet: {RxBytes: pod.Network.RxBytes, TxBytes: pod.Network.TxBytes}}
			}
			return out, nil
		}
	}
	return out, docker.ErrNotFound // kubelet has not counted it yet
}

// Volumes tells how full the volumes of the pods of the node are.
func (e *Engine) Volumes(ctx context.Context) (out []wire.Sample, err error) {
	if e.Member() == nil {
		return nil, nil // the report tells what is wrong
	}
	all, err := e.kubelet.stats(ctx)
	seen := map[[2]string]bool{}
	for _, pod := range all.Pods {
		for _, v := range pod.Volume {
			if v.PVCRef == nil || v.UsedBytes == nil || v.CapacityBytes == nil {
				continue
			}
			who := [2]string{v.PVCRef.Namespace, v.PVCRef.Name}
			if seen[who] {
				continue
			}
			seen[who] = true
			disk := ""
			if *v.CapacityBytes == all.Node.FS.CapacityBytes { // it is a folder there, so its numbers are those of the disk
				disk = "node"
			}
			labels := wire.Labels("namespace", who[0], "volume", who[1], "disk", disk)
			out = append(out, wire.Sample{Name: "cluster_volume_used_bytes", Value: float64(*v.UsedBytes), Labels: labels},
				wire.Sample{Name: "cluster_volume_capacity_bytes", Value: float64(*v.CapacityBytes), Labels: labels})
		}
	}
	return out, err
}

// Meta describes the metrics of this package.
var Meta = []wire.Meta{
	{Name: "cluster_volume_used_bytes", Type: wire.Gauge, Help: "How much of a volume is taken"},
	{Name: "cluster_volume_capacity_bytes", Type: wire.Gauge, Help: "Size of a volume"},
}
