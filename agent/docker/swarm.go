package docker

import (
	"context"
	"encoding/json"
	"io"
	"net/url"
	"time"
)

// maxTasks is the limit of a list of tasks. It is long but is read one by one: every task has the whole
// description of its service inside.
const maxTasks = 256 << 20

// Swarm is what an engine knows about its cluster.
type Swarm struct {
	NodeID           string
	LocalNodeState   string // active if it is in a cluster
	ControlAvailable bool   // it is a manager
	Cluster          *struct{ ID string }
}

// Swarm tells about the cluster of this machine.
func (c *Client) Swarm(ctx context.Context) (Swarm, error) {
	var out struct{ Swarm Swarm }
	return out.Swarm, c.json(ctx, "/info", nil, &out)
}

// Node is a machine of a cluster.
type Node struct {
	ID   string
	Spec struct{ Role, Availability string }

	Description struct {
		Hostname  string
		Resources struct {
			NanoCPUs    int64
			MemoryBytes int64
		}
		Engine struct{ EngineVersion string }
	}
	Status        struct{ State, Addr string }
	ManagerStatus *struct {
		Leader       bool
		Reachability string
		Addr         string
	}
}

// Nodes lists the machines of a cluster. Only a manager knows them.
func (c *Client) Nodes(ctx context.Context) ([]Node, error) {
	var out []Node
	return out, c.json(ctx, "/nodes", nil, &out)
}

// SwarmService is a service of a cluster. Its description has more, passwords in the environment
// among them. What is not here is thrown away while it is being read.
type SwarmService struct {
	ID   string
	Spec struct {
		Name   string
		Labels map[string]string
		Mode   struct {
			Replicated                       *struct{ Replicas *uint64 }
			Global, ReplicatedJob, GlobalJob *struct{}
		}
		TaskTemplate struct {
			ContainerSpec struct {
				Image  string
				Mounts []struct{ Type, Source string }
			}
		}
	}
	UpdateStatus  *struct{ State string }
	ServiceStatus *struct{ RunningTasks, DesiredTasks uint64 }
}

// Services lists the services of a cluster. Engines before 20.10 do not count their tasks.
func (c *Client) Services(ctx context.Context) ([]SwarmService, error) {
	var out []SwarmService
	return out, c.json(ctx, "/services", url.Values{"status": {"true"}}, &out)
}

// Task is a place of a service and what is going on there.
type Task struct {
	ID, ServiceID, NodeID string
	DesiredState          string
	Status                struct {
		Timestamp       time.Time
		State, Err      string
		ContainerStatus *struct{ ExitCode int }
	}
}

// Tasks calls fn for every task, also for the few old ones that Swarm remembers.
func (c *Client) Tasks(ctx context.Context, fn func(Task)) error {
	res, err := c.get(ctx, "/tasks", nil)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	dec := json.NewDecoder(io.LimitReader(res.Body, maxTasks))
	if _, err := dec.Token(); err != nil { // [
		return err
	}
	for dec.More() {
		var t Task
		if err := dec.Decode(&t); err != nil {
			return err
		}
		fn(t)
	}
	return nil
}
