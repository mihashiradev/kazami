package kube

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/agent/logs"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	// slowStart is how long a program may not be ready without being ill.
	slowStart = time.Minute
	// placeJoin parts the namespace from the program: names in Kubernetes cannot have it.
	placeJoin = "_"
	podNet    = "pod"
	hostNet   = "host"
)

// Engine is where the agent of a node takes its containers from. It answers as Docker does.
type Engine struct {
	client  *Client
	node    string
	cluster string // how its owner calls the cluster
	files   logs.Pods
	kubelet *kubelet

	mu      sync.Mutex
	pods    *table[Pod]
	id      string            // of the cluster
	places  map[string]string // of pods, by uid
	numbers map[string]string // which pod has the place
	event   func(docker.Event)
}

// NewEngine makes an engine for the node with this name. root is where the machine is mounted.
func NewEngine(c *Client, node, cluster, root string) *Engine {
	e := &Engine{client: c, node: node, cluster: cluster, files: logs.Pods{HostRoot: root}, places: map[string]string{}, numbers: map[string]string{}}
	e.kubelet = newKubelet(c)
	e.pods = newTable[Pod](c, "/api/v1/pods", url.Values{"fieldSelector": {"spec.nodeName=" + node}})
	e.pods.changed = e.changed
	return e
}

// Member is the place of the node in its cluster, nil until it is known.
func (e *Engine) Member() *agentproto.Member {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.id == "" {
		return nil
	}
	return &agentproto.Member{Kind: agentproto.ClusterKubernetes, NodeId: e.node, ClusterId: e.id, ClusterName: e.cluster}
}

// Meet waits until the cluster is known, but not longer than limit. The hub writes the name of the cluster on
// all metrics, and what comes before it would be other series.
func (e *Engine) Meet(ctx context.Context, limit time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for {
		if _, err := e.Version(ctx); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryFirst):
		}
	}
}

// Version finds the node and tells what runs its containers.
func (e *Engine) Version(ctx context.Context) (string, error) {
	var n Node
	if err := e.client.json(ctx, "/api/v1/nodes/"+url.PathEscape(e.node), nil, &n); err != nil {
		return "", err
	}
	id, err := e.client.ClusterID(ctx)
	if err != nil {
		return "", err
	}
	e.mu.Lock()
	e.id = id
	e.mu.Unlock()
	e.kubelet.at(n.address(), n.Status.DaemonEndpoints.KubeletEndpoint.Port)
	return strings.Replace(cmp.Or(n.Status.NodeInfo.ContainerRuntimeVersion, "Kubernetes"), "://", " ", 1), nil
}

// Events follows the pods of the node. The list is fresh as long as it works.
func (e *Engine) Events(ctx context.Context, _ []string, ready func(), fn func(docker.Event)) error {
	e.mu.Lock()
	e.event = nil // what is there from the beginning is no news
	e.mu.Unlock()
	return e.pods.follow(ctx, func() {
		e.mu.Lock()
		e.event = fn
		e.mu.Unlock()
		ready()
	})
}

func (e *Engine) changed(old, now *Pod) {
	e.mu.Lock()
	if now == nil {
		e.release(old.Metadata.UID)
		delete(e.places, old.Metadata.UID)
	} else if now.finished() { // the next one takes its place
		e.release(now.Metadata.UID)
	}
	tell := e.event
	e.mu.Unlock()
	if tell == nil {
		return
	}
	p := cmp.Or(now, old)
	for _, c := range p.working() {
		one := docker.Event{Action: "update"}
		one.Actor.ID = idOf(p, c.Name)
		if old != nil && now != nil {
			was, is := old.status(c.Name), now.status(c.Name)
			if end := is.ended(); end != nil && end.Reason == reasonOOM && (was.ended() == nil || !was.ended().FinishedAt.Equal(end.FinishedAt)) {
				one.Action = "oom"
			}
		}
		tell(one)
	}
}

func (e *Engine) release(uid string) {
	for name, of := range e.numbers {
		if of == uid {
			delete(e.numbers, name)
		}
	}
}

// place is what a pod is called in Kazami: the namespace, the program and the number of its place on the
// node. Names of pods are random, and with them every update would begin all charts anew. A new pod takes
// the lowest free number.
func (e *Engine) place(p *Pod) string {
	uid := p.Metadata.UID
	if name := e.places[uid]; name != "" {
		return name
	}
	program, kind := p.program()
	name := p.Metadata.Namespace + placeJoin + program
	number, own := strings.CutPrefix(p.Metadata.Name, program+"-")
	if _, err := strconv.ParseUint(number, 10, 32); err != nil {
		own = false
	}
	switch {
	case kind == kindDaemon || kind == kindStatic || p.Metadata.Name == program: // there is one on a node
	case own && kind != kindJob && kind != kindCron: // of a StatefulSet
		name += "." + number
	default:
		for n := 1; ; n++ {
			if try := name + "." + strconv.Itoa(n); e.numbers[try] == "" {
				name = try
				break
			}
		}
		if !p.finished() {
			e.numbers[name] = uid
		}
	}
	e.places[uid] = name
	return name
}

// idOf does not change when a container is started again, unlike its own one.
func idOf(p *Pod, container string) string { return p.Metadata.UID + "/" + container }

func (e *Engine) find(id string) (p Pod, c podContainer, err error) {
	uid, name, _ := strings.Cut(id, "/")
	e.pods.mu.Lock()
	p, ok := e.pods.items[uid]
	e.pods.mu.Unlock()
	if ok {
		for _, c := range p.working() {
			if c.Name == name {
				return p, c, nil
			}
		}
	}
	return p, c, docker.ErrNotFound
}

// List returns the containers of the pods of the node.
func (e *Engine) List(context.Context) ([]docker.Summary, error) {
	all, ok := e.pods.all()
	if !ok {
		return nil, errors.New("the pods are not known yet")
	}
	pods := make([]Pod, 0, len(all))
	for _, p := range all {
		pods = append(pods, p)
	}
	// The oldest ones choose their numbers first, so they are mostly the same after a restart of the agent.
	slices.SortFunc(pods, func(a, b Pod) int {
		return cmp.Or(a.Metadata.CreationTimestamp.Compare(b.Metadata.CreationTimestamp), strings.Compare(a.Metadata.UID, b.Metadata.UID))
	})
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []docker.Summary
	for i := range pods {
		p := &pods[i]
		place := e.place(p)
		program, _ := p.program()
		for _, c := range p.working() {
			if s := p.status(c.Name); s.State.Running == nil && s.ended() == nil {
				continue // it has never worked: the agent of the cluster tells why
			}
			out = append(out, summary(p, c, place, program))
		}
	}
	return out, nil
}

func summary(p *Pod, c podContainer, place, program string) docker.Summary {
	name, main := place, c.Name == p.main()
	if !main {
		name += "." + c.Name
	}
	s := p.status(c.Name)
	_, runtime, _ := strings.Cut(s.ContainerID, "://")
	out := docker.Summary{
		ID: idOf(p, c.Name), Names: []string{"/" + name}, Image: c.Image, ImageID: s.ImageID, State: s.word(p), Created: p.Metadata.CreationTimestamp.Unix(),
		Pod: &docker.Pod{Name: p.Metadata.Name, Namespace: p.Metadata.Namespace, Program: program, Container: runtime},
	}
	for _, list := range []marks{p.Metadata.Labels, p.Metadata.Annotations} {
		for k, v := range list {
			if strings.HasPrefix(k, markKazami) {
				if out.Labels == nil {
					out.Labels = map[string]string{}
				}
				out.Labels[k] = v
			}
		}
	}
	for _, port := range c.Ports {
		host := port.HostPort
		if p.Spec.HostNetwork {
			host = port.ContainerPort
		}
		out.Ports = append(out.Ports, docker.Port{PrivatePort: port.ContainerPort, PublicPort: host, Type: strings.ToLower(cmp.Or(port.Protocol, "tcp"))})
	}
	if p.Status.PodIP != "" && !p.Spec.HostNetwork {
		out.NetworkSettings.Networks = map[string]docker.Network{podNet: {IPAddress: p.Status.PodIP}}
	}
	return out
}

// word calls the state of a container as Docker does.
func (s containerStatus) word(p *Pod) string {
	switch {
	case s.State.Running != nil:
		return "running"
	case s.State.Terminated != nil || p.finished():
		return "exited"
	case s.LastState.Terminated != nil: // it waits for the next try
		return "restarting"
	}
	return "created"
}

// ended is the last end of a container, nil if it has not ended yet.
func (s containerStatus) ended() *terminated {
	if s.State.Terminated != nil {
		return s.State.Terminated
	}
	return s.LastState.Terminated
}

// Inspect describes a container.
func (e *Engine) Inspect(_ context.Context, id string) (out docker.Details, err error) {
	p, c, err := e.find(id)
	if err != nil {
		return out, err
	}
	s := p.status(c.Name)
	out.RestartCount = s.RestartCount
	out.State.Status = s.word(&p)
	out.State.StoppedByUser = p.Metadata.DeletionTimestamp != nil
	if end := s.ended(); end != nil {
		out.State.ExitCode, out.State.OOMKilled, out.State.StartedAt, out.State.FinishedAt = end.ExitCode, end.Reason == reasonOOM, end.StartedAt, end.FinishedAt
	}
	if s.State.Running != nil {
		out.State.StartedAt = s.State.Running.StartedAt
		out.State.ExitCode, out.State.OOMKilled = 0, false // it is over
		if c.ReadinessProbe != nil {
			health := "healthy"
			if !s.Ready {
				if health = "unhealthy"; time.Since(out.State.StartedAt) < slowStart {
					health = "starting"
				}
			}
			out.State.Health = &struct{ Status string }{health}
		}
	}
	out.HostConfig.Memory = int64(c.Resources.Limits.Memory.bytes()) //nolint:gosec // it is limited
	out.HostConfig.RestartPolicy.Name = strings.ToLower(p.Spec.RestartPolicy)
	if p.Spec.HostNetwork {
		out.HostConfig.NetworkMode = hostNet
	}
	return out, nil
}

// folder is where the node keeps the logs of a container.
func folder(p *Pod, container string) string {
	m := p.Metadata
	uid := m.UID
	if own := m.Annotations[markConfig]; own != "" { // the node has made this pod itself, before the cluster knew it
		uid = own
	}
	return path.Join(strings.Join([]string{m.Namespace, m.Name, uid}, "_"), container)
}

// Logs reads the log of a container, however many times it is started again.
func (e *Engine) Logs(ctx context.Context, id string, _, follow bool, since time.Time, fn func(docker.Line) error) error {
	p, c, err := e.find(id)
	if err != nil {
		return err
	}
	over := func() bool {
		p, c, err := e.find(id)
		return !follow || err != nil || p.finished() && p.status(c.Name).State.Running == nil
	}
	return e.files.Follow(ctx, folder(&p, c.Name), since, over, fn)
}

// LastLine returns the last line that a container wrote before it ended.
func (e *Engine) LastLine(_ context.Context, id string, _ bool) (string, error) {
	p, c, err := e.find(id)
	if err != nil {
		return "", err
	}
	return e.files.LastLine(folder(&p, c.Name))
}

// Gateways are only in Swarm.
func (e *Engine) Gateways(context.Context) (map[string]string, error) {
	return map[string]string{}, nil
}
