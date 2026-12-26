// Package clusters tells the hub about the cluster that the machine belongs to. It does nothing until
// the hub asks: most machines are in no cluster.
package clusters

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	every     = 15 * time.Second
	callLimit = 20 * time.Second
	active    = "active"
)

// Engine is what a manager of Swarm can answer.
type Engine interface {
	Swarm(ctx context.Context) (docker.Swarm, error)
	Nodes(ctx context.Context) ([]docker.Node, error)
	Services(ctx context.Context) ([]docker.SwarmService, error)
	Tasks(ctx context.Context, fn func(docker.Task)) error
}

// Options of a collector.
type Options struct {
	Engine Engine
	Send   func(ctx context.Context, r *agentproto.ClusterReport) error
	// Changed is called when the place of the machine has changed.
	Changed func()
	Log     *slog.Logger
}

// Collector follows the cluster.
type Collector struct {
	o    Options
	wake chan struct{}

	mu     sync.Mutex
	conf   *agentproto.ClusterConfig
	member *agentproto.Member
	failed string
}

// New makes a collector.
func New(o Options) *Collector { return &Collector{o: o, wake: make(chan struct{}, 1)} }

// Apply takes the settings of the hub.
func (c *Collector) Apply(conf *agentproto.ClusterConfig) {
	c.mu.Lock()
	same := proto.Equal(c.conf, conf)
	c.conf = conf
	if !conf.GetOn() {
		c.member = nil
	}
	c.mu.Unlock()
	if !same {
		select {
		case c.wake <- struct{}{}:
		default:
		}
	}
}

// Member is the place of the machine in its cluster, nil if nobody asks and empty if there is none.
func (c *Collector) Member() *agentproto.Member {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.member
}

// Run works until ctx is done. While clusters are off it only waits.
func (c *Collector) Run(ctx context.Context) error {
	for {
		c.mu.Lock()
		on, speak := c.conf.GetOn(), c.conf.GetSpeak()
		c.mu.Unlock()
		var next <-chan time.Time
		if on {
			c.look(ctx, speak)
			next = time.After(every)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-c.wake:
		case <-next:
		}
	}
}

func (c *Collector) look(ctx context.Context, speak bool) {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	info, err := c.o.Engine.Swarm(ctx)
	if err != nil {
		return // the report tells that there is no Docker
	}
	now := &agentproto.Member{} // it is in no cluster
	if info.LocalNodeState == active && info.NodeID != "" {
		now = &agentproto.Member{Kind: agentproto.ClusterSwarm, NodeId: info.NodeID}
		if info.ControlAvailable && info.Cluster != nil {
			now.ClusterId = info.Cluster.ID
		}
	}
	c.mu.Lock()
	changed := !proto.Equal(c.member, now) && c.conf.GetOn()
	if changed {
		// A manager without a leader does not know the cluster for a moment. It is still the same one.
		if now.GetKind() != "" && info.ControlAvailable && now.GetClusterId() == "" && c.member.GetNodeId() == now.GetNodeId() {
			now.ClusterId = c.member.GetClusterId()
		}
		changed = !proto.Equal(c.member, now)
		c.member = now
	}
	member := c.member
	c.mu.Unlock()
	if changed {
		c.o.Changed()
	}
	if !speak || member.GetClusterId() == "" || !info.ControlAvailable {
		return
	}
	r, err := c.read(ctx)
	if err == nil {
		r.Kind, r.Id = member.GetKind(), member.GetClusterId()
		err = c.o.Send(ctx, r)
	}
	text := ""
	if err != nil && ctx.Err() == nil {
		text = err.Error()
	}
	if text != "" && text != c.failed {
		c.o.Log.Warn("the cluster is not reported", "error", err)
	}
	c.failed = text
}

func (c *Collector) read(ctx context.Context) (*agentproto.ClusterReport, error) {
	nodes, err := c.o.Engine.Nodes(ctx)
	if err != nil {
		if strings.Contains(err.Error(), "leader") || strings.Contains(err.Error(), "quorum") {
			return &agentproto.ClusterReport{Problem: agentproto.ClusterNoLeader}, nil
		}
		return nil, err
	}
	services, err := c.o.Engine.Services(ctx)
	if err != nil {
		return nil, err
	}
	b := newBuilder(time.Now(), nodes, services)
	if err := c.o.Engine.Tasks(ctx, b.task); err != nil {
		return nil, err
	}
	return b.report(), nil
}
