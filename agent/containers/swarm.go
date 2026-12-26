package containers

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// Swarm never starts a container again: it makes a new one, which it calls a task, and keeps up to
// five old ones. So a service that has been updated twice looks like three containers, two of them
// dead. We show one container for every place of a service, and its name does not change.
const (
	labelStack      = "com.docker.stack.namespace"
	labelService    = "com.docker.swarm.service.name"
	labelTask       = "com.docker.swarm.task.id"
	labelNode       = "com.docker.swarm.node.id"
	labelProject    = "com.docker.compose.project"
	labelPart       = "com.docker.compose.service"
	labelPodProject = "io.podman.compose.project"
	labelPodPart    = "io.podman.compose.service"
	labelActions    = "kazami.actions"
	labelLogs       = "kazami.logs"
	labelScrapePort = "kazami.scrape.port"
	labelScrapePath = "kazami.scrape.path"
	labelType       = "kazami.type"

	maxType          = 40
	failedTaskStays  = 10 * time.Minute // Swarm may have moved it to another machine
	podInfraEnd      = "-infra"
	podInfraImage    = "pause"
	stackServiceJoin = "_"
)

// Swarm reports whether the container is a task of a service.
func (c *Container) Swarm() bool { return c.Labels[labelTask] != "" }

// placed reports whether a new container comes to the place of an old one, and both may be there for a
// while: in Swarm and in Kubernetes.
func (c *Container) placed() bool { return c.Swarm() || c.Pod != nil }

// Name returns the name of the container. A task "shop_api.2.rou2us406hg1" is called "shop_api.2",
// and a task of a service that runs on every machine is called as the service.
func (c *Container) Name() string {
	name := c.Summary.Name()
	if c.Swarm() {
		name = strings.TrimSuffix(name, "."+c.Labels[labelTask])
		name = strings.TrimSuffix(name, "."+c.Labels[labelNode])
	}
	return name
}

func (c *Container) label(names ...string) string {
	for _, name := range names {
		if v := c.Labels[name]; v != "" {
			return v
		}
	}
	return ""
}

// Compose returns the project of Compose, the stack of Swarm or the namespace of Kubernetes, empty if there
// is none.
func (c *Container) Compose() string {
	if c.Pod != nil {
		return c.Pod.Namespace
	}
	return c.label(labelProject, labelStack, labelPodProject)
}

// stackLabel is what Compose is called in metrics.
func (c *Container) stackLabel() string {
	if c.Pod != nil {
		return "namespace"
	}
	return "compose"
}

// RuntimeID is the id by which the kernel knows the container.
func (c *Container) RuntimeID() string {
	if c.Pod != nil {
		return c.Pod.Container
	}
	return c.ID
}

// Service returns the name of the service inside of the project or stack.
func (c *Container) Service() string {
	if c.Pod != nil {
		return c.Pod.Program
	}
	if name := c.Labels[labelService]; name != "" {
		return strings.TrimPrefix(name, c.Labels[labelStack]+stackServiceJoin)
	}
	return c.label(labelPart, labelPodPart)
}

func (c *Container) forbids(label string) bool {
	switch strings.ToLower(c.Labels[label]) {
	case "false", "0", "off":
		return true
	}
	return false
}

// NoLogs reports whether the owner of a container asked not to collect its log.
func (c *Container) NoLogs() bool { return c.forbids(labelLogs) }

// NoActions reports whether the owner of a container forbade to start and stop it.
func (c *Container) NoActions() bool { return c.forbids(labelActions) }

// Scrape returns the port and the path of the metrics of a container if its owner asks to read them.
func (c *Container) Scrape() (port uint32, path string) {
	n, err := strconv.ParseUint(strings.TrimSpace(c.Labels[labelScrapePort]), 10, 16)
	if err != nil || n == 0 {
		return 0, ""
	}
	return uint32(n), cmp.Or(strings.TrimSpace(c.Labels[labelScrapePath]), agentproto.ScrapePath)
}

// Type is what the owner of a container says that its program is.
func (c *Container) Type() string {
	kind := strings.ToLower(strings.TrimSpace(c.Labels[labelType]))
	return kind[:min(len(kind), maxType)]
}

// Group is what a container is called as a target.
func (c *Container) Group() string { return agentproto.GroupOf(c.Name(), c.Compose(), c.Service()) }

// Program is the label service: the name of the service, or of the container if it is alone.
func (c *Container) Program() string { return cmp.Or(c.Service(), c.Name()) }

// infra reports whether this is the container that Podman makes for the network of a pod.
func infra(image, name string) bool {
	return strings.HasSuffix(name, podInfraEnd) && (image == "" || strings.Contains(image, podInfraImage))
}

// newer reports whether a is the present task of a place and b is an old one.
func newer(a, b *Container) bool {
	if a.Running() != b.Running() {
		return a.Running()
	}
	if a.Created != b.Created {
		return a.Created > b.Created
	}
	return a.ID > b.ID
}

// places finds the present task of every place of a service.
func places(list map[string]*Container) map[string]*Container {
	out := map[string]*Container{}
	for _, c := range list {
		if !c.placed() {
			continue
		}
		name := c.Name()
		if now := out[name]; now == nil || newer(c, now) {
			out[name] = c
		}
	}
	return out
}

// replaced counts the tasks that failed and got a successor: for Swarm this is a restart.
func (t *Tracker) replaced(list map[string]*Container) {
	now := places(list)
	for name := range t.crashes {
		if now[name] == nil {
			delete(t.crashes, name)
		}
	}
	for _, c := range list {
		if name := c.Name(); c.placed() && !c.counted && c.failed() && now[name] != c {
			c.counted = true
			t.crashes[name]++
		}
	}
}

// Current is All without the past of Swarm and Kubernetes: old tasks, and tasks that work on another machine
// now.
func (t *Tracker) Current() ([]Container, string, error) {
	all, version, err := t.All()
	list := make(map[string]*Container, len(all))
	for i := range all {
		list[all[i].ID] = &all[i]
	}
	now := places(list)
	return slices.DeleteFunc(all, func(c Container) bool {
		if !c.placed() {
			return false
		}
		if now[c.Name()].ID != c.ID {
			return true
		}
		if c.Summary.State != "exited" && c.Summary.State != "dead" {
			return false
		}
		return !c.failed() || time.Since(c.Details.State.FinishedAt) > failedTaskStays
	}), version, err
}
