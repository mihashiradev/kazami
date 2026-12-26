package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/agent/containers"
	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

type m = map[string]any

// fake is the API of a cluster. Its lists can be changed, and whoever watches learns it.
type fake struct {
	t   *testing.T
	srv *httptest.Server

	mu      sync.Mutex
	version int
	lists   map[string]map[string]m
	watch   map[string][]chan m
	refused map[string]int
	asked   []string
}

func newFake(t *testing.T) (*fake, *Client) {
	f := &fake{t: t, lists: map[string]map[string]m{}, watch: map[string][]chan m{}, refused: map[string]int{}}
	f.srv = httptest.NewServer(f)
	t.Cleanup(f.srv.Close)
	return f, newClient(f.srv.URL, nil, func() (string, error) { return "secret", nil })
}

func (f *fake) put(path string, objects ...m) {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range objects {
		meta := o["metadata"].(m)
		id := meta["uid"].(string)
		f.version++
		meta["resourceVersion"] = fmt.Sprint(f.version)
		kind := "MODIFIED"
		if f.lists[path] == nil {
			f.lists[path] = map[string]m{}
		}
		if f.lists[path][id] == nil {
			kind = "ADDED"
		}
		f.lists[path][id] = o
		for _, c := range f.watch[path] {
			c <- m{"type": kind, "object": o}
		}
	}
}

func (f *fake) drop(path, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.lists[path][id]
	delete(f.lists[path], id)
	for _, c := range f.watch[path] {
		c <- m{"type": "DELETED", "object": o}
	}
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer secret" || r.Method != http.MethodGet {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := r.URL.Path
	f.mu.Lock()
	f.asked = append(f.asked, r.URL.String())
	if code := f.refused[path]; code != 0 {
		f.mu.Unlock()
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(m{"message": "not for you"})
		return
	}
	if r.URL.Query().Get("watch") != "" {
		c := make(chan m, 100)
		f.watch[path] = append(f.watch[path], c)
		f.mu.Unlock()
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case e := <-c:
				_ = json.NewEncoder(w).Encode(e)
				w.(http.Flusher).Flush()
			}
		}
	}
	defer f.mu.Unlock()
	if base, name := filepath.Split(path); f.lists[path] == nil && f.lists[strings.TrimSuffix(base, "/")] != nil {
		for _, o := range f.lists[strings.TrimSuffix(base, "/")] {
			if o["metadata"].(m)["name"] == name {
				_ = json.NewEncoder(w).Encode(o)
				return
			}
		}
	}
	items := []m{}
	for _, o := range f.lists[path] {
		items = append(items, o)
	}
	_ = json.NewEncoder(w).Encode(m{"metadata": m{"resourceVersion": fmt.Sprint(f.version)}, "items": items})
}

const (
	podsPath   = "/api/v1/pods"
	nodesPath  = "/api/v1/nodes"
	spacesPath = "/api/v1/namespaces"
	eventsPath = "/api/v1/events"
	deployPath = "/apis/apps/v1/deployments"
)

func (f *fake) cluster() {
	f.put(spacesPath, m{"metadata": m{"uid": "cluster-1", "name": "kube-system"}})
	node := func(name string, ready string, more m) m {
		o := m{
			"metadata": m{"uid": name, "name": name, "labels": m{}}, "spec": m{},
			"status": m{
				"capacity": m{"cpu": "4", "memory": "8Gi"}, "conditions": []m{{"type": "Ready", "status": ready}, {"type": "DiskPressure", "status": "False"}},
				"addresses": []m{{"type": "Hostname", "address": name}, {"type": "InternalIP", "address": "10.0.0.1"}},
				"nodeInfo":  m{"kubeletVersion": "v1.36.4", "containerRuntimeVersion": "containerd://2.1.0"},
			},
		}
		for k, v := range more {
			o[k] = v
		}
		return o
	}
	first := node("n1", "True", nil)
	first["metadata"].(m)["labels"] = m{labelManager: ""}
	f.put(nodesPath, first, node("n2", "Unknown", m{"spec": m{"unschedulable": true}}))
}

var born = time.Now().Add(-time.Hour).UTC().Truncate(time.Second)

// pod makes a pod of a Deployment that works. Its variables and annotations have a password.
func pod(name, app string, change ...func(m)) m {
	o := m{
		"metadata": m{
			"uid": "uid-" + name, "name": name, "namespace": "shop", "creationTimestamp": born, "labels": m{"app": app, labelHash: "7d9f8c", "kazami.type": "redis"},
			"annotations":     m{"kubectl.kubernetes.io/last-applied-configuration": "S3cret"},
			"ownerReferences": []m{{"kind": "ReplicaSet", "name": app + "-7d9f8c", "controller": true}},
		},
		"spec": m{
			"nodeName": "n1", "restartPolicy": "Always",
			"containers": []m{{"name": "app", "image": "shop/" + app + ":1", "env": []m{{"name": "DB_PASSWORD", "value": "S3cret"}}, "args": []string{"--password=S3cret"}, "resources": m{"limits": m{"memory": "64Mi"}}, "ports": []m{{"containerPort": 8080}}}},
		},
		"status": m{
			"phase": "Running", "podIP": "10.42.0.7", "conditions": []m{{"type": "Ready", "status": "True"}},
			"containerStatuses": []m{{"name": "app", "ready": true, "restartCount": 0, "containerID": "containerd://abc", "state": m{"running": m{"startedAt": born}}}},
		},
	}
	for _, fn := range change {
		fn(o)
	}
	return o
}

func status(phase, ready string, state, last m, restarts int) func(m) {
	return func(o m) {
		o["status"] = m{
			"phase": phase, "conditions": []m{{"type": "Ready", "status": ready}},
			"containerStatuses": []m{{"name": "app", "ready": ready == "True", "restartCount": restarts, "containerID": "containerd://abc", "state": state, "lastState": last}},
		}
	}
}

func bornLater(o m) { o["metadata"].(m)["creationTimestamp"] = born.Add(time.Minute) }

func TestNamesOfPrograms(t *testing.T) {
	read := func(o m) *Pod {
		raw, err := json.Marshal(o)
		require.NoError(t, err)
		var p Pod
		require.NoError(t, json.Unmarshal(raw, &p))
		require.NotContains(t, fmt.Sprintf("%+v", p), "S3cret")
		return &p
	}
	owner := func(kind, name string, labels m) func(m) {
		return func(o m) {
			meta := o["metadata"].(m)
			meta["ownerReferences"], meta["labels"] = []m{{"kind": kind, "name": name, "controller": true}}, labels
		}
	}
	for want, p := range map[string]m{
		"web Deployment":            pod("web-7d9f8c-x2x5k", "web"),
		"roll Deployment":           pod("roll-55-a", "x", owner("ReplicaSet", "roll-55", m{labelRollout: "55"})),
		"alone ReplicaSet":          pod("alone-x", "x", owner("ReplicaSet", "alone", nil)),
		"db StatefulSet":            pod("db-0", "x", owner("StatefulSet", "db", nil)),
		"backup CronJob":            pod("backup-29971729-qhdm4", "x", owner("Job", "backup-29971729", nil)),
		"migrate-42 Job":            pod("migrate-42-abcde", "x", owner("Job", "migrate-42", nil)),
		"kube-apiserver Static":     pod("kube-apiserver-n1", "x", owner("Node", "n1", nil)),
		"main Cluster":              pod("main-1", "x", owner("Cluster", "main", nil)),
		"shell Pod":                 pod("shell", "x", func(o m) { delete(o["metadata"].(m), "ownerReferences") }),
		"helper-pod-create-pvc Pod": pod("helper-pod-create-pvc-148e786a-93bd-4779-85bd-84ccc48a8e5b", "x", func(o m) { delete(o["metadata"].(m), "ownerReferences") }),
		"runner Pod":                pod("runner-x7k2p", "x", func(o m) { delete(o["metadata"].(m), "ownerReferences"); o["metadata"].(m)["generateName"] = "runner-" }),
	} {
		name, kind := read(p).program()
		require.Equal(t, want, name+" "+kind)
	}
	for text, want := range map[quantity]float64{"500m": 0.5, "4": 4, "128Mi": 128 << 20, "2G": 2e9, "1e3": 1000, "": 0, "junk": 0} {
		require.InDelta(t, want, text.number(), 1e-9, text)
	}
}

func namesOf(t *testing.T, tr *containers.Tracker) (out []string) {
	t.Helper()
	all, _, err := tr.Current()
	require.NoError(t, err)
	for i := range all {
		out = append(out, all[i].Name()+" "+all[i].Pod.Name+" "+all[i].Summary.State)
	}
	return out
}

// A new pod takes the place of an old one, so its name goes on.
func TestPlaces(t *testing.T) {
	f, c := newFake(t)
	f.cluster()
	f.put(podsPath, pod("api-7d9f8c-a", "api"), pod("api-7d9f8c-b", "api", bornLater), pod("wait-7d9f8c-a", "wait", status("Pending", "False", m{"waiting": m{"reason": "ContainerCreating"}}, nil, 0)))
	e := NewEngine(c, "n1", "prod", t.TempDir())
	tr := containers.New(e, slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { _ = tr.Run(ctx) }()
	is := func(want ...string) {
		t.Helper()
		require.Eventually(t, func() bool { all, _, err := tr.Current(); return err == nil && len(all) == len(want) }, 5*time.Second, 20*time.Millisecond)
		require.EventuallyWithT(t, func(c *assert.CollectT) { assert.Equal(c, want, namesOf(t, tr)) }, 5*time.Second, 50*time.Millisecond)
	}
	is("shop_api.1 api-7d9f8c-a running", "shop_api.2 api-7d9f8c-b running")
	require.True(t, proto.Equal(&agentproto.Member{Kind: "kubernetes", NodeId: "n1", ClusterId: "cluster-1", ClusterName: "prod"}, e.Member()))

	f.drop(podsPath, "uid-api-7d9f8c-a")
	f.put(podsPath, pod("api-7d9f8c-c", "api", bornLater))
	is("shop_api.1 api-7d9f8c-c running", "shop_api.2 api-7d9f8c-b running")

	// The one that crashes waits for the next try. It is the same container for the hub.
	end := born.Add(2 * time.Minute)
	f.put(podsPath, pod("api-7d9f8c-c", "api", bornLater, status("Running", "False", m{"waiting": m{"reason": "CrashLoopBackOff"}}, m{"terminated": m{"exitCode": 137, "reason": "OOMKilled", "startedAt": born, "finishedAt": end}}, 4)))
	is("shop_api.1 api-7d9f8c-c restarting", "shop_api.2 api-7d9f8c-b running")
	all, version, _ := tr.Current()
	require.Equal(t, "containerd 2.1.0", version)
	r := all[0].Report()
	require.Equal(t, []any{"shop", "api", "api-7d9f8c-c", uint32(4), int32(137), true, true, "redis", uint64(64 << 20)}, []any{r.GetComposeProject(), r.GetComposeService(), r.GetPod(), r.GetRestartCount(), r.GetExitCode(), r.GetOomKilled(), r.GetLocked(), r.GetType(), r.GetMemoryLimitBytes()})
	require.Equal(t, "abc", all[0].RuntimeID())
	raw, err := json.Marshal(r)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "S3cret")

	// A finished run of a job gives its place to the next one.
	run := func(name string, change ...func(m)) m {
		return pod(name, "x", append(change, func(o m) {
			o["metadata"].(m)["ownerReferences"] = []m{{"kind": "Job", "name": strings.TrimSuffix(name, "-a"), "controller": true}}
		})...)
	}
	f.drop(podsPath, "uid-api-7d9f8c-c")
	f.drop(podsPath, "uid-api-7d9f8c-b")
	f.put(podsPath, run("backup-29971728-a"))
	is("shop_backup.1 backup-29971728-a running")
	f.put(podsPath, run("backup-29971728-a", status("Succeeded", "False", m{"terminated": m{"exitCode": 0, "startedAt": born, "finishedAt": end}}, nil, 0)))
	is()
	f.put(podsPath, run("backup-29971729-a", bornLater))
	is("shop_backup.1 backup-29971729-a running")
}

func TestLogsOfPods(t *testing.T) {
	f, c := newFake(t)
	f.cluster()
	f.put(podsPath, pod("api-7d9f8c-a", "api"))
	root := t.TempDir()
	dir := filepath.Join(root, "var/log/pods/shop_api-7d9f8c-a_uid-api-7d9f8c-a/app")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	at := time.Now().UTC().Add(-time.Second)
	line := func(n int, stream, tag, text string) string {
		return at.Add(time.Duration(n)*time.Millisecond).Format(time.RFC3339Nano) + " " + stream + " " + tag + " " + text + "\n"
	}
	write := func(name, text string) {
		o, err := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		require.NoError(t, err)
		_, err = o.WriteString(text)
		require.NoError(t, err)
		require.NoError(t, o.Close())
	}
	write("0.log", line(-5, "stdout", "F", "too old")+line(1, "stdout", "F", "one")+line(2, "stderr", "P", "tw"))
	e := NewEngine(c, "n1", "", root)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { _ = e.pods.follow(ctx, func() {}) }()
	id := "uid-api-7d9f8c-a/app"
	require.Eventually(t, func() bool { _, _, err := e.find(id); return err == nil }, 5*time.Second, 10*time.Millisecond)
	var mu sync.Mutex
	var got []string
	done := make(chan error, 1)
	go func() {
		done <- e.Logs(ctx, id, false, true, at, func(l docker.Line) error {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, fmt.Sprintf("%s %v %v", l.Text, l.Stderr, l.Partial))
			return nil
		})
	}()
	is := func(want ...string) {
		t.Helper()
		require.EventuallyWithT(t, func(c *assert.CollectT) { mu.Lock(); defer mu.Unlock(); assert.Equal(c, want, got) }, 8*time.Second, 50*time.Millisecond)
	}
	is("one false false", "tw true true")
	// The node puts the file aside, and then the container is started again.
	write("0.log", line(3, "stderr", "F", "o")+line(4, "stdout", "F", "not fini"))
	is("one false false", "tw true true", "o true false", "not fini false false")
	require.NoError(t, os.Rename(filepath.Join(dir, "0.log"), filepath.Join(dir, "0.log.20260102-030405")))
	write("0.log", line(5, "stdout", "F", "after"))
	write("1.log", line(6, "stdout", "F", "again")+line(7, "stderr", "F", "no database")+line(8, "stdout", "F", "bye"))
	is("one false false", "tw true true", "o true false", "not fini false false", "after false false", "again false false", "no database true false", "bye false false")
	last, err := e.LastLine(ctx, id, false)
	require.NoError(t, err)
	require.Equal(t, "no database", last)
	f.drop(podsPath, "uid-api-7d9f8c-a")
	require.NoError(t, <-done, "the pod is over, and so is its log")
}

func TestCluster(t *testing.T) {
	f, c := newFake(t)
	f.cluster()
	f.refused["/apis/batch/v1/jobs"] = http.StatusForbidden
	deploy := func(name string, want, ready, updated int) m {
		return m{
			"metadata": m{"uid": "d-" + name, "name": name, "namespace": "shop"}, "spec": m{"replicas": want, "template": m{"spec": m{"containers": []m{{"image": "shop/" + name + ":1"}}}}},
			"status": m{"replicas": want, "readyReplicas": ready, "updatedReplicas": updated},
		}
	}
	now := time.Now().UTC()
	ended := m{"terminated": m{"exitCode": 3, "startedAt": now, "finishedAt": now}}
	f.put(deployPath, deploy("ok", 1, 1, 1), deploy("crash", 1, 0, 1), deploy("image", 2, 2, 1), deploy("place", 2, 0, 2), deploy("sick", 1, 0, 1), deploy("quota", 1, 0, 1), deploy("off", 0, 0, 0))
	f.put("/api/v1/persistentvolumeclaims", m{"metadata": m{"uid": "v1", "name": "data", "namespace": "shop"}, "spec": m{"storageClassName": "fast"}, "status": m{"phase": "Bound", "capacity": m{"storage": "1Gi"}}})
	f.put(podsPath,
		pod("ok-7d9f8c-a", "ok", func(o m) {
			o["spec"].(m)["volumes"] = []m{{"name": "d", "persistentVolumeClaim": m{"claimName": "data"}}}
		}),
		pod("crash-7d9f8c-a", "crash", status("Running", "False", m{"waiting": m{"reason": "CrashLoopBackOff"}}, ended, 5)),
		pod("image-7d9f8c-a", "image"),
		pod("image-7d9f8c-b", "image", status("Pending", "False", m{"waiting": m{"reason": "ErrImagePull", "message": `rpc error: code = NotFound desc = failed to pull and unpack image "x/image:2": failed to resolve reference "x/image:2": x/image:2: not found`}}, nil, 0)),
		pod("place-7d9f8c-a", "place", func(o m) {
			o["spec"].(m)["nodeName"] = ""
			o["status"] = m{"phase": "Pending", "conditions": []m{{"type": "PodScheduled", "status": "False", "reason": "Unschedulable", "message": "0/2 nodes are available: 2 Insufficient memory. preemption: none"}}}
		}),
		pod("sick-7d9f8c-a", "sick", status("Running", "False", m{"running": m{"startedAt": born}}, nil, 0)),
		pod("shell", "x", func(o m) { delete(o["metadata"].(m), "ownerReferences") }),
	)
	warn := func(id, kind, name, reason, message string, at time.Time, count int) m {
		return m{"metadata": m{"uid": id, "name": id, "namespace": "shop"}, "involvedObject": m{"kind": kind, "namespace": "shop", "name": name}, "reason": reason, "message": message, "lastTimestamp": at, "count": count}
	}
	f.put(eventsPath, warn("e1", "ReplicaSet", "quota-7d9f8c", "FailedCreate", "exceeded quota", now, 1), warn("e2", "Pod", "crash-7d9f8c-a", "BackOff", "Back-off restarting", now.Add(-time.Second), 3), warn("e0", "Pod", "gone", "Old", "before the hub", now.Add(-time.Hour), 1))

	reports := make(chan *agentproto.ClusterReport, 10)
	w := NewCluster(c, ClusterOptions{Name: "prod", Project: "shop", Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Send: func(_ context.Context, r *agentproto.ClusterReport) (*agentproto.ClusterResponse, error) {
		reports <- r
		return &agentproto.ClusterResponse{On: true, NotesAtMs: now.Add(-time.Minute).UnixMilli()}, nil
	}})
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { defer close(stopped); _ = w.Run(ctx) }()
	r := <-reports
	cancel()
	<-stopped
	ctx = t.Context()
	require.Equal(t, []any{"kubernetes", "cluster-1", "prod", "shop", "v1.36.4"}, []any{r.GetKind(), r.GetId(), r.GetName(), r.GetProjectHint(), r.GetVersion()})
	require.Equal(t, []string{"jobs"}, r.GetDenied())
	require.Empty(t, r.GetNotes(), "the hub tells first which ones it has")
	n1, n2 := r.GetNodes()[0], r.GetNodes()[1]
	require.Equal(t, []any{"n1", true, "ready", "active", 4.0, uint64(8 << 30), "10.0.0.1", uint32(5)}, []any{n1.GetId(), n1.GetManager(), n1.GetState(), n1.GetAvailability(), n1.GetCores(), n1.GetMemoryBytes(), n1.GetAddress(), n1.GetTasks()})
	require.Equal(t, []any{"down", "pause"}, []any{n2.GetState(), n2.GetAvailability()})
	got := map[string]string{}
	for _, s := range r.GetServices() {
		got[s.GetName()] = fmt.Sprintf("%s %d/%d %s %s|%s|%d", s.GetKind(), s.GetRunning(), s.GetDesired(), s.GetUpdate(), s.GetTrouble().GetReason(), s.GetTrouble().GetDetail(), s.GetTrouble().GetCount())
	}
	require.Equal(t, map[string]string{
		"ok": "Deployment 1/1  ||0", "crash": "Deployment 0/1  exit|exit 3|1", "image": "Deployment 2/2 stuck image|x/image:2: not found|0", "off": "Deployment 0/0  ||0",
		"place": "Deployment 0/2  no_place|0/2 nodes are available: 2 Insufficient memory|2", "sick": "Deployment 0/1  health||1", "quota": "Deployment 0/1  start|exceeded quota|1", "shell": "Pod 1/1  ||0",
	}, got)
	require.Equal(t, uint32(1), r.GetServices()[0].GetFailures(), r.GetServices()[0].GetName())
	require.Equal(t, []string{"ok"}, r.GetVolumes()[0].GetServices())
	require.Equal(t, uint64(1<<30), r.GetVolumes()[0].GetCapacityBytes())
	raw, err := proto.Marshal(r)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "S3cret")

	// Warnings go once, and those that the hub had before the agent was started do not go at all.
	on, err := w.tell(ctx, "cluster-1")
	require.NoError(t, err)
	require.True(t, on)
	notes := (<-reports).GetNotes()
	require.Len(t, notes, 2)
	require.Equal(t, []any{"BackOff", "crash", "crash-7d9f8c-a", "n1", uint32(3)}, []any{notes[0].GetReason(), notes[0].GetService(), notes[0].GetPod(), notes[0].GetNode(), notes[0].GetCount()})
	require.Equal(t, "quota", notes[1].GetService())
	_, err = w.tell(ctx, "cluster-1")
	require.NoError(t, err)
	require.Empty(t, (<-reports).GetNotes())
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, url := range f.asked {
		require.NotContains(t, url, "secrets")
		require.NotContains(t, url, "configmaps")
	}
}
