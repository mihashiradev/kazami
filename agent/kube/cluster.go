package kube

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	reportEvery = 15 * time.Second
	// idleEvery is while clusters are turned off on the hub.
	idleEvery = time.Minute
	// firstWait is for the lists after the start: a part of them would look like a disaster.
	firstWait   = 20 * time.Second
	retryFirst  = time.Second
	retryMost   = 30 * time.Second
	retryDenied = time.Minute

	recent = 10 * time.Minute // failures that count
	// oneOff is how long a job that has ended is shown.
	oneOff      = 24 * time.Hour
	maxNodes    = 500
	maxServices = 2000
	maxVolumes  = 1000
	maxDetail   = 300
	maxNotes    = 200 // in one report
	maxNote     = 1000
	// noteAgain is how often the same warning is repeated: Kubernetes writes some of them every few seconds.
	noteAgain = 10 * time.Minute
)

// ClusterOptions of the agent of a cluster.
type ClusterOptions struct {
	Name    string // how its owner calls the cluster
	Project string
	Send    func(ctx context.Context, r *agentproto.ClusterReport) (*agentproto.ClusterResponse, error)
	Log     *slog.Logger
}

// Cluster watches a whole cluster and tells the hub about it.
type Cluster struct {
	ClusterOptions
	client *Client
	now    func() time.Time

	nodes    *table[Node]
	pods     *table[Pod]
	deploys  *table[workload]
	stateful *table[workload]
	daemons  *table[workload]
	jobs     *table[job]
	crons    *table[cronJob]
	claims   *table[claim]
	events   *table[event]

	mu     sync.Mutex
	denied map[string]bool
	ends   map[string]failure // the last failed end of a container
	past   map[string][]time.Time
	told   map[string]toldNote
	after  time.Time // notes that are not newer are on the hub already
	begun  bool      // the hub has told it
}

type failure struct{ at time.Time }

type toldNote struct {
	at    time.Time
	times uint32
}

// NewCluster makes the agent of a cluster.
func NewCluster(client *Client, o ClusterOptions) *Cluster {
	c := &Cluster{
		ClusterOptions: o, client: client, now: time.Now, denied: map[string]bool{}, ends: map[string]failure{}, past: map[string][]time.Time{}, told: map[string]toldNote{},
		nodes: newTable[Node](client, "/api/v1/nodes", nil), pods: newTable[Pod](client, "/api/v1/pods", nil),
		deploys: newTable[workload](client, "/apis/apps/v1/deployments", nil), stateful: newTable[workload](client, "/apis/apps/v1/statefulsets", nil),
		daemons: newTable[workload](client, "/apis/apps/v1/daemonsets", nil), jobs: newTable[job](client, "/apis/batch/v1/jobs", nil), crons: newTable[cronJob](client, "/apis/batch/v1/cronjobs", nil),
		claims: newTable[claim](client, "/api/v1/persistentvolumeclaims", nil), events: newTable[event](client, "/api/v1/events", url.Values{"fieldSelector": {"type=Warning"}}),
	}
	c.pods.changed = c.failed
	return c
}

// Run works until ctx is done.
func (c *Cluster) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	defer wg.Wait()
	all := []chan struct{}{
		keep(ctx, &wg, c, c.nodes), keep(ctx, &wg, c, c.pods), keep(ctx, &wg, c, c.deploys), keep(ctx, &wg, c, c.stateful), keep(ctx, &wg, c, c.daemons),
		keep(ctx, &wg, c, c.jobs), keep(ctx, &wg, c, c.crons), keep(ctx, &wg, c, c.claims), keep(ctx, &wg, c, c.events),
	}
	limit := time.After(firstWait)
	for _, ready := range all {
		select {
		case <-ready:
		case <-limit:
			limit = time.After(0)
		case <-ctx.Done():
			return nil
		}
	}
	id, last := "", ""
	for {
		pause := reportEvery
		err := func() (err error) {
			if id == "" {
				if id, err = c.client.ClusterID(ctx); err != nil {
					return err
				}
			}
			on, err := c.tell(ctx, id)
			if err == nil && !on {
				pause = idleEvery
			}
			return err
		}()
		text := ""
		if err != nil {
			text = err.Error()
		}
		if ctx.Err() == nil && text != last {
			if err != nil {
				c.Log.Warn("the cluster is not reported", "error", err)
			} else {
				c.Log.Info("the hub knows the cluster")
			}
		}
		last = text
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(pause):
		}
	}
}

// keep follows a kind of objects, whatever happens to the connection.
func keep[T object](ctx context.Context, wg *sync.WaitGroup, c *Cluster, t *table[T]) (ready chan struct{}) {
	ready = make(chan struct{})
	var once sync.Once
	name := t.path[strings.LastIndexByte(t.path, '/')+1:]
	wg.Go(func() {
		pause := retryFirst
		for ctx.Err() == nil {
			began := time.Now()
			err := t.follow(ctx, func() {
				c.deny(name, false)
				once.Do(func() { close(ready) })
			})
			if ctx.Err() != nil {
				return
			}
			if time.Since(began) > retryMost {
				pause = retryFirst
			}
			wait := pause
			pause = min(2*pause, retryMost)
			if code := statusOf(err); code == http.StatusForbidden || code == http.StatusUnauthorized {
				if c.deny(name, true) {
					c.Log.Warn("the cluster does not let the agent read this", "resource", name, "error", err)
				}
				t.clear()
				once.Do(func() { close(ready) })
				wait = retryDenied
			} else {
				c.Log.Debug("the connection to the cluster is broken", "resource", name, "error", err)
			}
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
		}
	})
	return ready
}

func (c *Cluster) deny(name string, on bool) (news bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	news = c.denied[name] != on
	if on {
		c.denied[name] = true
	} else {
		delete(c.denied, name)
	}
	return news
}

// tell sends one report.
func (c *Cluster) tell(ctx context.Context, id string) (on bool, err error) {
	r := c.report()
	r.Kind, r.Id, r.Name, r.ProjectHint = agentproto.ClusterKubernetes, id, c.Name, c.Project
	var sent map[string]toldNote
	if c.begun {
		r.Notes, sent = c.notes()
	}
	answer, err := c.Send(ctx, r)
	if err != nil {
		return false, err
	}
	if !c.begun { // the first answer tells what the hub has had before the agent was started
		c.begun, c.after = answer.GetOn(), time.UnixMilli(answer.GetNotesAtMs())
	}
	maps.Copy(c.told, sent)
	return answer.GetOn(), nil
}

// failed remembers when containers end with an error: the pod itself knows only the last time.
func (c *Cluster) failed(old, now *Pod) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if now == nil {
		for _, s := range old.Status.ContainerStatuses {
			delete(c.ends, idOf(old, s.Name))
		}
		return
	}
	name, _ := now.program()
	who := now.Metadata.Namespace + "/" + name
	for _, s := range now.Status.ContainerStatuses {
		for _, end := range []*terminated{s.LastState.Terminated, s.State.Terminated} {
			if end == nil || end.ExitCode == 0 || now.Metadata.DeletionTimestamp != nil {
				continue
			}
			id := idOf(now, s.Name)
			if end.FinishedAt.After(c.ends[id].at) {
				c.ends[id] = failure{end.FinishedAt}
				c.past[who] = append(c.past[who], end.FinishedAt)
			}
		}
	}
}

// failures counts the recent ones by program.
func (c *Cluster) failures() map[string]uint32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]uint32{}
	since := c.now().Add(-recent)
	for who, list := range c.past {
		list = slices.DeleteFunc(list, func(at time.Time) bool { return at.Before(since) })
		if c.past[who] = list; len(list) == 0 {
			delete(c.past, who)
			continue
		}
		out[who] = uint32(min(len(list), 1<<20))
	}
	return out
}

// program is a program of the cluster with its pods.
type program struct {
	*agentproto.ClusterService
	pods   []*Pod
	owners []string // kind/name of what makes its pods, for their warnings
}

func (c *Cluster) report() *agentproto.ClusterReport {
	nodes, _ := c.nodes.all()
	pods, _ := c.pods.all()
	events, _ := c.events.all()
	out := &agentproto.ClusterReport{}
	failures := c.failures()

	programs := c.programs()
	down := map[string]bool{}
	tasks := map[string]uint32{}
	for id := range pods {
		p := new(pods[id])
		name, kind := p.program()
		if p.Status.Phase == "Running" {
			tasks[p.Spec.NodeName]++
		}
		who := p.Metadata.Namespace + "/" + name
		s := programs[who]
		if s == nil {
			if p.finished() || kind == kindJob || kind == kindCron { // the list of jobs tells about them
				continue
			}
			s = &program{ClusterService: &agentproto.ClusterService{Id: who, Stack: p.Metadata.Namespace, Name: name, Kind: kind, Mode: agentproto.ModeReplicated}}
			if len(p.Spec.Containers) > 0 {
				s.Image = p.Spec.Containers[0].Image
			}
			switch {
			case kind == kindStatic:
				s.Mode = agentproto.ModeGlobal
			case p.once():
				s.Mode = agentproto.ModeJob
			}
			programs[who] = s
		}
		// If nobody has told how many it needs, it is as many as there are.
		if s.owners == nil && !p.finished() && p.Metadata.DeletionTimestamp == nil {
			s.Desired++
			if p.condition("Ready").Status == yes {
				s.Running++
			}
		}
		s.pods = append(s.pods, p)
	}
	for _, n := range nodes {
		one := nodeOf(&n)
		one.Tasks = tasks[one.GetName()]
		down[one.GetId()] = one.GetState() != agentproto.NodeReady
		out.Nodes = append(out.Nodes, one)
		if one.GetManager() || out.GetVersion() == "" {
			out.Version = one.GetVersion()
		}
	}
	last := lastEvents(events)
	for who, s := range programs {
		s.finish(c.now(), down, last)
		s.Failures = failures[who]
		out.Services = append(out.Services, s.ClusterService)
	}
	out.Volumes = c.volumes(programs)
	c.mu.Lock()
	out.Denied = slices.Sorted(maps.Keys(c.denied))
	c.mu.Unlock()
	slices.SortFunc(out.GetNodes(), func(a, b *agentproto.ClusterNode) int { return cmp.Compare(a.GetName(), b.GetName()) })
	slices.SortFunc(out.GetServices(), func(a, b *agentproto.ClusterService) int {
		return cmp.Or(cmp.Compare(a.GetStack(), b.GetStack()), cmp.Compare(a.GetName(), b.GetName()))
	})
	out.Nodes = out.GetNodes()[:min(len(out.GetNodes()), maxNodes)]
	out.Services = out.GetServices()[:min(len(out.GetServices()), maxServices)]
	return out
}

func nodeOf(n *Node) *agentproto.ClusterNode {
	labels := n.Metadata.Labels
	_, manager := labels[labelManager]
	_, master := labels[labelMaster]
	one := &agentproto.ClusterNode{
		Id: n.Metadata.Name, Name: n.Metadata.Name, Manager: manager || master, State: agentproto.NodeDown, Availability: agentproto.NodeActive, Address: n.address(),
		Version: n.Status.NodeInfo.KubeletVersion, Cores: n.Status.Capacity.CPU.number(), MemoryBytes: n.Status.Capacity.Memory.bytes(),
	}
	if n.Spec.Unschedulable {
		one.Availability = agentproto.NodePause
	}
	for _, c := range n.Status.Conditions {
		if c.Status != yes {
			continue
		}
		switch c.Type {
		case "Ready":
			one.State = agentproto.NodeReady
		case "MemoryPressure":
			one.Pressure = append(one.Pressure, agentproto.PressureMemory)
		case "DiskPressure":
			one.Pressure = append(one.Pressure, agentproto.PressureDisk)
		case "PIDPressure":
			one.Pressure = append(one.Pressure, agentproto.PressurePIDs)
		}
	}
	return one
}

// programs lists what the cluster has to keep working.
func (c *Cluster) programs() map[string]*program {
	out := map[string]*program{}
	add := func(m objectMeta, kind, mode, image string) *program {
		s := &program{
			ClusterService: &agentproto.ClusterService{Id: m.Namespace + "/" + m.Name, Stack: m.Namespace, Name: m.Name, Kind: kind, Mode: mode, Image: image},
			owners:         []string{kind + "/" + m.Name},
		}
		out[s.GetId()] = s
		return s
	}
	for kind, t := range map[string]*table[workload]{kindDeployment: c.deploys, kindStateful: c.stateful, kindDaemon: c.daemons} {
		list, _ := t.all()
		for _, w := range list {
			if kind == kindDaemon {
				s := add(w.Metadata, kind, agentproto.ModeGlobal, w.Spec.Template.Spec.image())
				s.Desired, s.Running = w.Status.DesiredNumberScheduled, min(w.Status.NumberReady, w.Status.DesiredNumberScheduled)
				if w.Status.UpdatedNumberScheduled < w.Status.DesiredNumberScheduled {
					s.Update = agentproto.UpdateRuns
				}
				continue
			}
			s := add(w.Metadata, kind, agentproto.ModeReplicated, w.Spec.Template.Spec.image())
			if s.Desired = 1; w.Spec.Replicas != nil {
				s.Desired = *w.Spec.Replicas
			}
			s.Running = min(w.Status.ReadyReplicas, s.GetDesired()) // an update makes a new one first
			switch {
			case w.Spec.Paused:
				s.Update = agentproto.UpdatePaused
			case w.Status.UpdatedReplicas < s.GetDesired() || w.Status.Replicas > w.Status.UpdatedReplicas:
				s.Update = agentproto.UpdateRuns
			}
		}
	}
	crons, _ := c.crons.all()
	for _, w := range crons {
		s := add(w.Metadata, kindCron, agentproto.ModeCron, w.Spec.JobTemplate.Spec.Template.Spec.image())
		s.Job = &agentproto.ClusterJob{Schedule: w.Spec.Schedule, Suspended: w.Spec.Suspend, StartedAtMs: millis(w.Status.LastScheduleTime), SucceededAtMs: millis(w.Status.LastSuccessfulTime)}
	}
	jobs, _ := c.jobs.all()
	runs := map[string]time.Time{} // the last one of a schedule
	for _, j := range jobs {
		name, kind := j.Metadata.Name, kindJob
		if o := ownerOf(j.Metadata); o.Kind == kindCron && ofCron(name) == o.Name {
			name, kind = o.Name, kindCron
		}
		s := out[j.Metadata.Namespace+"/"+name]
		began := j.Status.StartTime
		if began.IsZero() {
			began = j.Metadata.CreationTimestamp
		}
		switch {
		case kind == kindCron && s == nil: // the schedule has just been deleted, or it is not to be read
			continue
		case s == nil:
			if (j.is("Complete") || j.is("Failed")) && c.now().Sub(began) > oneOff {
				continue
			}
			s = add(j.Metadata, kindJob, agentproto.ModeJob, j.Spec.Template.Spec.image())
			s.Job = &agentproto.ClusterJob{StartedAtMs: millis(began), SucceededAtMs: millis(j.Status.CompletionTime), Failed: j.is("Failed")}
		case s.GetJob() == nil: // another program has this name
			continue
		case began.After(runs[s.GetId()]):
			runs[s.GetId()] = began
			s.Job.Failed = j.is("Failed")
		}
		s.owners = append(s.owners, kindJob+"/"+j.Metadata.Name)
		s.Desired += j.Status.Active
		s.Running += j.Status.Active // it ends by itself, so nothing is missing
	}
	return out
}

func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// finish tells where the program works and what stops it.
func (s *program) finish(now time.Time, down map[string]bool, events map[string]event) {
	for _, p := range s.pods {
		if node := p.Spec.NodeName; p.Status.Phase == "Running" && !slices.Contains(s.GetNodes(), node) {
			s.Nodes = append(s.Nodes, node)
		}
	}
	slices.Sort(s.GetNodes())
	missing := s.GetDesired() - min(s.GetRunning(), s.GetDesired())
	if s.GetMode() == agentproto.ModeJob || s.GetMode() == agentproto.ModeCron {
		missing = 0
		for _, p := range s.pods { // a run that cannot begin
			if t := p.trouble(now, down, events); p.Status.Phase == phasePending && t != nil && t.GetReason() != agentproto.TroubleStarting {
				missing++
			}
		}
		s.Running -= min(missing, s.GetRunning())
	}
	if missing == 0 && s.GetUpdate() != agentproto.UpdateRuns {
		return
	}
	var worst *agentproto.ClusterTrouble
	for _, p := range s.pods {
		if t := p.trouble(now, down, events); t != nil && (worst == nil || rank(t) < rank(worst)) {
			worst = t
		}
	}
	if missing == 0 {
		// The old version still works, but the new one does not start.
		if worst != nil && worst.GetReason() != agentproto.TroubleStarting {
			s.Update, s.Trouble = agentproto.UpdateStuck, worst
		}
		return
	}
	if worst == nil && len(s.pods) < int(s.GetDesired()) { // there is not even a pod: a quota or a rule forbids it
		for _, owner := range s.owners {
			if e, ok := events[s.GetStack()+"/"+owner+"#FailedCreate"]; ok {
				worst = &agentproto.ClusterTrouble{Reason: agentproto.TroubleStart, Detail: wire.Clip(e.Message, maxDetail)}
			}
		}
	}
	if worst == nil {
		worst = &agentproto.ClusterTrouble{Reason: agentproto.TroubleStarting}
	}
	worst.Count = missing
	s.Trouble = worst
}

var ranks = []string{
	agentproto.TroubleImage, agentproto.TroubleExit, agentproto.TroubleStart, agentproto.TroubleNoPlace, agentproto.TroubleNode, agentproto.TroubleHealth, agentproto.TroubleOther, agentproto.TroubleStarting,
}

// rank puts what a person has to repair before what may pass.
func rank(t *agentproto.ClusterTrouble) int { return slices.Index(ranks, t.GetReason()) }

// trouble explains why a pod does not work, nil if it does.
func (p *Pod) trouble(now time.Time, down map[string]bool, events map[string]event) *agentproto.ClusterTrouble {
	say := func(reason, detail string) *agentproto.ClusterTrouble {
		return &agentproto.ClusterTrouble{Reason: reason, Detail: wire.Clip(detail, maxDetail)}
	}
	if p.finished() || p.Metadata.DeletionTimestamp != nil || p.condition("Ready").Status == yes {
		return nil
	}
	if place := p.condition("PodScheduled"); place.Status == "False" {
		// After the first sentence it tells what else the scheduler has tried.
		detail, _, _ := strings.Cut(place.Message, ". ")
		return say(agentproto.TroubleNoPlace, detail)
	}
	if down[p.Spec.NodeName] {
		return say(agentproto.TroubleNode, p.Spec.NodeName)
	}
	var out *agentproto.ClusterTrouble
	add := func(t *agentproto.ClusterTrouble) {
		if out == nil || rank(t) < rank(out) {
			out = t
		}
	}
	for _, s := range slices.Concat(p.Status.InitContainerStatuses, p.Status.ContainerStatuses) {
		reason, message := "", ""
		if w := s.State.Waiting; w != nil {
			reason, message = w.Reason, w.Message
		}
		end := s.ended()
		switch {
		case strings.Contains(reason, "Image"), reason == "RegistryUnavailable":
			if reason == "ImagePullBackOff" { // it tells only that it waits
				if e, ok := events[p.Metadata.Namespace+"/Pod/"+p.Metadata.Name+"#Failed"]; ok && strings.Contains(e.Message, "pull") {
					message = e.Message
				}
			}
			message = plainText(message)
			if i := strings.LastIndex(message, `": `); i >= 0 { // every program on the way has added its words
				message = message[i+len(`": `):]
			}
			add(say(agentproto.TroubleImage, message))
		case strings.HasSuffix(reason, "Error"): // CreateContainerConfigError and others
			add(say(agentproto.TroubleStart, plainText(message)))
		case s.State.Running == nil && end != nil && end.ExitCode != 0:
			detail := "exit " + strconv.Itoa(int(end.ExitCode))
			if end.Reason == reasonOOM {
				detail = reasonOOM
			}
			add(say(agentproto.TroubleExit, detail))
		case s.State.Running != nil && !s.Ready && now.Sub(s.State.Running.StartedAt) > slowStart:
			detail := ""
			if e, ok := events[p.Metadata.Namespace+"/Pod/"+p.Metadata.Name+"#Unhealthy"]; ok {
				detail = strings.TrimRight(e.Message, ": \n")
			}
			add(say(agentproto.TroubleHealth, detail))
		}
	}
	if out != nil {
		return out
	}
	for _, why := range []string{"FailedMount", "FailedAttachVolume", "FailedCreatePodSandBox"} {
		if e, ok := events[p.Metadata.Namespace+"/Pod/"+p.Metadata.Name+"#"+why]; ok && now.Sub(e.last()) < recent {
			return say(agentproto.TroubleStart, e.Message)
		}
	}
	return say(agentproto.TroubleStarting, "")
}

// plainText drops what programs say to each other.
func plainText(message string) string {
	message = strings.TrimPrefix(message, "Failed to pull image ")
	if _, rest, ok := strings.Cut(message, " desc = "); ok {
		return rest
	}
	return message
}

// lastEvents finds the last warning about every object, and about every object for every reason.
func lastEvents(all map[string]event) map[string]event {
	out := map[string]event{}
	for _, e := range all {
		o := e.InvolvedObject
		key := o.Namespace + "/" + o.Kind + "/" + o.Name
		if o.Kind == kindReplicaSet { // its Deployment is what people know
			if i := strings.LastIndexByte(o.Name, '-'); i > 0 {
				key = o.Namespace + "/" + kindDeployment + "/" + o.Name[:i]
			}
		}
		for _, k := range []string{key, key + "#" + e.Reason} {
			if was, ok := out[k]; !ok || was.last().Before(e.last()) {
				out[k] = e
			}
		}
	}
	return out
}

func (c *Cluster) volumes(programs map[string]*program) []*agentproto.ClusterVolume {
	users := map[string][]string{}
	for _, s := range programs {
		for _, p := range s.pods {
			for _, v := range p.Spec.Volumes {
				if v.PersistentVolumeClaim == nil || p.finished() {
					continue
				}
				key := p.Metadata.Namespace + "/" + v.PersistentVolumeClaim.ClaimName
				if !slices.Contains(users[key], s.GetName()) {
					users[key] = append(users[key], s.GetName())
				}
			}
		}
	}
	claims, _ := c.claims.all()
	var out []*agentproto.ClusterVolume
	for _, v := range claims {
		m := v.Metadata
		one := &agentproto.ClusterVolume{Stack: m.Namespace, Name: m.Name, State: agentproto.VolumePending, CapacityBytes: v.Status.Capacity.Storage.bytes(), Class: v.Spec.StorageClassName, Services: users[m.Namespace+"/"+m.Name]}
		slices.Sort(one.GetServices())
		switch v.Status.Phase {
		case "Bound":
			one.State = agentproto.VolumeBound
		case "Lost":
			one.State = agentproto.VolumeLost
		}
		out = append(out, one)
	}
	slices.SortFunc(out, func(a, b *agentproto.ClusterVolume) int {
		return cmp.Or(cmp.Compare(a.GetStack(), b.GetStack()), cmp.Compare(a.GetName(), b.GetName()))
	})
	return out[:min(len(out), maxVolumes)]
}

// notes finds the warnings that the hub does not have yet.
func (c *Cluster) notes() (out []*agentproto.ClusterNote, sent map[string]toldNote) {
	events, _ := c.events.all()
	maps.DeleteFunc(c.told, func(id string, _ toldNote) bool { _, ok := events[id]; return !ok })
	pods, _ := c.pods.all()
	byName := map[string]*Pod{}
	for id := range pods {
		p := new(pods[id])
		byName[p.Metadata.Namespace+"/"+p.Metadata.Name] = p
	}
	list := slices.SortedFunc(maps.Values(events), func(a, b event) int { return a.last().Compare(b.last()) })
	sent = map[string]toldNote{}
	for _, e := range list {
		at, id := e.last(), e.Metadata.UID
		was, known := c.told[id]
		if !known && !at.After(c.after) || known && (e.times() <= was.times || at.Sub(was.at) < noteAgain) {
			continue
		}
		if len(out) == maxNotes {
			break
		}
		sent[id] = toldNote{at, e.times()}
		o := e.InvolvedObject
		n := &agentproto.ClusterNote{AtMs: at.UnixMilli(), Reason: e.Reason, Message: wire.Clip(e.Message, maxNote), Object: o.Kind + "/" + o.Name, Stack: o.Namespace, Node: e.Source.Host, Count: e.times()}
		switch o.Kind {
		case kindPod:
			n.Pod = o.Name
			if p := byName[o.Namespace+"/"+o.Name]; p != nil {
				n.Service, _ = p.program()
				n.Node = cmp.Or(p.Spec.NodeName, n.GetNode())
			}
		case kindNode:
			n.Node = o.Name
		case kindReplicaSet:
			n.Service, _, _ = cutLast(o.Name)
		case kindDeployment, kindStateful, kindDaemon, kindCron:
			n.Service = o.Name
		case kindJob:
			n.Service = cmp.Or(ofCron(o.Name), o.Name)
		}
		out = append(out, n)
	}
	return out, sent
}

func cutLast(name string) (base, end string, ok bool) {
	i := strings.LastIndexByte(name, '-')
	if i < 0 {
		return name, "", false
	}
	return name[:i], name[i+1:], true
}
