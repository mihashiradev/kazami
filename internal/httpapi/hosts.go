package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/presets"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
)

const (
	// A proxy closes a connection where nothing happens.
	eventsPing = 20 * time.Second
	// eventsLife ends a stream, so that the browser comes again and its rights are checked anew.
	eventsLife = 5 * time.Minute
)

func (a *api) hosts(ctx context.Context, c *call, _ orgPath) (list[hosts.Host], error) {
	items, err := a.Hosts.List(ctx, c.org)
	return list[hosts.Host]{items}, err
}

func (a *api) host(ctx context.Context, c *call, in orgItemPath) (hosts.Host, error) {
	return a.Hosts.Get(ctx, c.org, in.ID)
}

func (a *api) hostStorage(ctx context.Context, c *call, in orgItemPath) (list[hosts.Storage], error) {
	items, err := a.Hosts.Storage(ctx, c.org, in.ID)
	return list[hosts.Storage]{items}, err
}

type hostProcessesIn struct {
	orgItemPath
	Container string `query:"container" json:"-" description:"Name of a container, all processes of the host by default"`
	From      string `query:"from" json:"-" description:"Unix time in seconds or RFC 3339, five minutes before the end by default"`
	To        string `query:"to" json:"-" description:"Now by default"`
}

func (a *api) hostProcesses(ctx context.Context, c *call, in hostProcessesIn) (hosts.Processes, error) {
	to, err := telemetry.ParseTime("to", in.To, a.Now())
	if err != nil {
		return hosts.Processes{}, err
	}
	from, err := telemetry.ParseTime("from", in.From, to.Add(-5*time.Minute))
	if err != nil {
		return hosts.Processes{}, err
	}
	return a.Hosts.Processes(ctx, c.org, in.ID, in.Container, from, to)
}

func (a *api) clusters(ctx context.Context, c *call, _ orgPath) (hosts.Clusters, error) {
	return a.Hosts.ClusterList(ctx, c.org)
}

func (a *api) clusterEvents(ctx context.Context, c *call, in orgItemPath) (list[hosts.ClusterEvent], error) {
	items, err := a.Hosts.ClusterEvents(ctx, c.org, in.ID)
	return list[hosts.ClusterEvent]{items}, err
}

type renameClusterIn struct {
	orgItemPath
	Name string `json:"name" minLength:"1" maxLength:"60"`
}

func (a *api) renameCluster(ctx context.Context, c *call, in renameClusterIn) (empty, error) {
	err := a.Hosts.RenameCluster(ctx, c.who, c.org, in.ID, in.Name)
	if err == nil {
		a.Ingest.Forget(c.org.Org.ID) // metrics of the nodes of Kubernetes have this name
	}
	return empty{}, err
}

func (a *api) forgetCluster(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	err := a.Hosts.ForgetCluster(ctx, c.who, c.org, in.ID)
	if err == nil {
		a.Ingest.Forget(c.org.Org.ID)
	}
	return empty{}, err
}

type updateHostIn struct {
	orgItemPath
	hosts.Patch
}

func (a *api) updateHost(ctx context.Context, c *call, in updateHostIn) (hosts.Host, error) {
	h, err := a.Hosts.Update(ctx, c.who, c.org, in.ID, in.Patch)
	if err == nil {
		a.Ingest.Forget(c.org.Org.ID)
	}
	return h, err
}

type hostLogsIn struct {
	orgItemPath
	Containers bool            `json:"containers"`
	System     bool            `json:"system"`
	Files      []hosts.LogFile `json:"files,omitempty" description:"The whole list. Without it the files stay as they are"`
}

func (a *api) setHostLogs(ctx context.Context, c *call, in hostLogsIn) (hosts.Host, error) {
	return a.Hosts.SetLogs(ctx, c.who, c.org, in.ID, hosts.Logs{Containers: in.Containers, System: in.System, Files: in.Files})
}

func (a *api) removeHost(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	err := a.Hosts.Remove(ctx, c.who, c.org, in.ID)
	if err == nil {
		a.Ingest.Forget(c.org.Org.ID)
	}
	return empty{}, err
}

type containersIn struct {
	orgPath
	Host string `query:"host" json:"-" description:"Name of a host; all hosts if it is empty"`
}

func (a *api) containers(ctx context.Context, c *call, in containersIn) (list[hosts.Container], error) {
	items, err := a.Hosts.Containers(ctx, c.org, in.Host)
	return list[hosts.Container]{items}, err
}

type containerPath struct {
	orgItemPath
	Name string `path:"name" json:"-" description:"Name of the container"`
}

func (a *api) container(ctx context.Context, c *call, in containerPath) (hosts.Container, error) {
	return a.Hosts.Container(ctx, c.org, in.ID, in.Name)
}

func (a *api) containerEvents(ctx context.Context, c *call, in containerPath) (list[hosts.Event], error) {
	items, err := a.Hosts.Events(ctx, c.org, in.ID, in.Name)
	return list[hosts.Event]{items}, err
}

type actIn struct {
	containerPath
	Action string `json:"action" enum:"start,stop,restart"`
}

func (a *api) actOnContainer(ctx context.Context, c *call, in actIn) (empty, error) {
	return empty{}, a.Hosts.Act(ctx, c.who, c.org, in.ID, in.Name, in.Action)
}

func (a *api) services(ctx context.Context, c *call, _ orgPath) (list[hosts.Program], error) {
	items, err := a.Hosts.Programs(ctx, c.org)
	return list[hosts.Program]{items}, err
}

func (a *api) service(ctx context.Context, c *call, in orgItemPath) (hosts.Program, error) {
	return a.Hosts.Program(ctx, c.org, in.ID)
}

func (a *api) serviceEvents(ctx context.Context, c *call, in orgItemPath) (list[hosts.ProgramEvent], error) {
	items, err := a.Hosts.ProgramEvents(ctx, c.org, in.ID)
	return list[hosts.ProgramEvent]{items}, err
}

type changeServiceIn struct {
	orgItemPath
	Joined *bool   `json:"joined,omitempty" description:"One service for all hosts of the project, or one for every host"`
	Type   *string `json:"type,omitempty" enum:"auto,none,postgres,mysql,redis,nginx" description:"What the program is; auto forgets the choice of a person. For all services with this name in the project"`
}

func (a *api) changeService(ctx context.Context, c *call, in changeServiceIn) (hosts.Program, error) {
	if in.Type != nil {
		p, err := a.Hosts.SetType(ctx, c.who, c.org, in.ID, *in.Type)
		if err != nil || in.Joined == nil {
			return p, err
		}
	}
	if in.Joined != nil {
		return a.Hosts.Join(ctx, c.who, c.org, in.ID, *in.Joined)
	}
	return a.Hosts.Program(ctx, c.org, in.ID)
}

type linkSourceIn struct {
	orgItemPath
	Service string `json:"service" description:"Id of a service made of containers; empty if it is not known"`
}

func (a *api) linkSource(ctx context.Context, c *call, in linkSourceIn) (hosts.Program, error) {
	p, err := a.Hosts.Link(ctx, c.who, c.org, in.ID, in.Service)
	if err == nil {
		a.Ingest.ForgetSources(c.org.Org.ID)
	}
	return p, err
}

func (a *api) presets(context.Context, *call, orgPath) (list[presets.Preset], error) {
	return list[presets.Preset]{presets.All}, nil
}

const eventAlive = ": still here\n\n"

// openEvents begins a stream of server-sent events. send returns false when the page is closed.
func openEvents(c *call) (send func(text string) bool) {
	h := c.w.Header()
	h.Set("Content-Type", typeEvents)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx would hold the events back
	c.w.WriteHeader(http.StatusOK)
	flush := http.NewResponseController(c.w)
	return func(text string) bool {
		_, err := c.w.Write([]byte(text))
		return err == nil && flush.Flush() == nil
	}
}

func eventText(e any) string {
	raw, _ := json.Marshal(e) // plain fields always encode
	return "data: " + string(raw) + "\n\n"
}

// mayHear reports whether the caller may know that something has changed.
func (a *api) mayHear(m *core.Membership, e live.Event) bool {
	switch {
	case e.Topic == live.Notifications:
		return m.Perms.Allow(authz.Notifications, authz.Read)
	case e.Topic == live.Sources:
		return m.Perms.Allow(authz.Sources, authz.Read) || len(m.Projects) > 0
	case e.Topic == live.Checks:
		return m.Perms.Allow(authz.Hosts, authz.Read) || len(m.Projects) > 0
	case e.Topic == live.Dashboards:
		return m.Perms.Allow(authz.Dashboards, authz.Read) || len(m.Projects) > 0
	case e.Topic == live.Alerts:
		return m.Perms.Allow(authz.Alerts, authz.Read) || len(m.Projects) > 0
	case e.Project != "":
		return m.InProject(e.Project).Allow(authz.Hosts, authz.Read)
	}
	return m.Perms.Allow(authz.Hosts, authz.Read)
}

// events tells a page what to read again. The first event of a stream has no project and topic:
// something may have been missed before it.
func (a *api) events(ctx context.Context, c *call, _ orgPath) error {
	sub, stop := a.Live.Subscribe(c.org.Org.ID)
	defer stop()
	send := openEvents(c)
	event := func(e live.Event) bool { return send(eventText(e)) }
	if !event(live.Event{}) {
		return nil
	}
	ping, life := time.NewTicker(eventsPing), time.NewTimer(eventsLife)
	defer ping.Stop()
	defer life.Stop()
	for {
		ok := true
		select {
		case <-ctx.Done():
			return nil
		case <-life.C:
			return nil
		case <-ping.C:
			ok = send(eventAlive)
		case <-sub.Missed:
			ok = event(live.Event{})
		case e, open := <-sub.C:
			if !open {
				return nil
			}
			if a.mayHear(c.org, e) {
				ok = event(e)
			}
		}
		if !ok {
			return nil // the page is closed
		}
	}
}
