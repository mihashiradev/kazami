package kube

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Here is only what the agent needs. Variables, arguments and annotations of pods may hold passwords:
// what is not named here is dropped while an answer is being read.

// objectMeta is what every object has.
type objectMeta struct {
	Name, Namespace, UID, ResourceVersion, GenerateName string

	CreationTimestamp time.Time
	DeletionTimestamp *time.Time
	Labels            marks
	Annotations       marks
	OwnerReferences   []Owner
}

// Owner is the object that has made this one.
type Owner struct {
	Kind, Name string
	Controller bool
}

const (
	labelHash    = "pod-template-hash"
	labelRollout = "rollouts-pod-template-hash" // of Argo Rollouts
	labelManager = "node-role.kubernetes.io/control-plane"
	labelMaster  = "node-role.kubernetes.io/master"
	markMain     = "kubectl.kubernetes.io/default-container"
	markConfig   = "kubernetes.io/config.hash"
	markKazami   = "kazami."
)

// marks are the labels and annotations that the agent knows.
type marks map[string]string

// UnmarshalJSON leaves out the others: an annotation may repeat the whole object with its passwords.
func (m *marks) UnmarshalJSON(raw []byte) error {
	var all map[string]string
	if err := json.Unmarshal(raw, &all); err != nil {
		return err
	}
	*m = nil
	for name, v := range all {
		switch name {
		case labelHash, labelRollout, labelManager, labelMaster, markMain, markConfig:
		default:
			if !strings.HasPrefix(name, markKazami) {
				continue
			}
		}
		if *m == nil {
			*m = marks{}
		}
		(*m)[name] = v
	}
	return nil
}

func (m objectMeta) meta() objectMeta { return m }

// object is anything that a table can hold.
type object interface{ meta() objectMeta }

type has struct{} // something is there, and it does not matter what

// Pod is containers that work together on one node.
type Pod struct {
	Metadata objectMeta
	Spec     struct {
		NodeName, RestartPolicy    string
		HostNetwork                bool
		Containers, InitContainers []podContainer
		Volumes                    []struct {
			Name                  string
			PersistentVolumeClaim *struct{ ClaimName string }
		}
	}
	Status struct {
		Phase, Reason, PodIP                     string
		Conditions                               []condition
		ContainerStatuses, InitContainerStatuses []containerStatus
	}
}

func (p Pod) meta() objectMeta { return p.Metadata }

type podContainer struct {
	Name, Image, RestartPolicy string
	Ports                      []struct {
		ContainerPort, HostPort uint32
		Protocol                string
	}
	Resources      struct{ Limits struct{ Memory quantity } }
	ReadinessProbe *has
}

type condition struct {
	Type, Status, Reason, Message string
	LastTransitionTime            time.Time
}

type containerStatus struct {
	Name, ImageID, ContainerID string
	Ready                      bool
	RestartCount               uint32
	State, LastState           containerState
}

type containerState struct {
	Waiting *struct{ Reason, Message string }
	Running *struct{ StartedAt time.Time }
	// Terminated has a message too: it is the end of a log.
	Terminated *terminated
}

type terminated struct {
	ExitCode              int32
	Reason                string
	StartedAt, FinishedAt time.Time
}

const (
	phasePending   = "Pending"
	phaseSucceeded = "Succeeded"
	phaseFailed    = "Failed"
	yes            = "True"

	reasonOOM = "OOMKilled"
	always    = "Always"
)

func (p *Pod) finished() bool {
	return p.Status.Phase == phaseSucceeded || p.Status.Phase == phaseFailed
}

func (p *Pod) condition(kind string) condition {
	for _, c := range p.Status.Conditions {
		if c.Type == kind {
			return c
		}
	}
	return condition{}
}

// working returns the containers that the pod has while it works: others only prepare it.
func (p *Pod) working() []podContainer {
	out := p.Spec.Containers
	for _, c := range p.Spec.InitContainers {
		if c.RestartPolicy == always { // it works next to the others
			out = append(out[:len(out):len(out)], c)
		}
	}
	return out
}

func (p *Pod) status(name string) containerStatus {
	for _, list := range [][]containerStatus{p.Status.ContainerStatuses, p.Status.InitContainerStatuses} {
		for _, s := range list {
			if s.Name == name {
				return s
			}
		}
	}
	return containerStatus{}
}

// main is the name of the container that the pod is made for.
func (p *Pod) main() string {
	if name := p.Metadata.Annotations[markMain]; name != "" {
		return name
	}
	if len(p.Spec.Containers) == 0 {
		return ""
	}
	return p.Spec.Containers[0].Name
}

// Kinds of programs besides those that are owners themselves.
const (
	kindDeployment = "Deployment"
	kindReplicaSet = "ReplicaSet"
	kindStateful   = "StatefulSet"
	kindDaemon     = "DaemonSet"
	kindJob        = "Job"
	kindCron       = "CronJob"
	kindNode       = "Node"
	kindPod        = "Pod"
	kindStatic     = "Static"
)

func ownerOf(m objectMeta) Owner {
	for _, o := range m.OwnerReferences {
		if o.Controller {
			return o
		}
	}
	if len(m.OwnerReferences) > 0 {
		return m.OwnerReferences[0]
	}
	return Owner{}
}

var uuid = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// once reports whether the pod ends by itself.
func (p *Pod) once() bool { return p.Spec.RestartPolicy != always }

// program tells whose pod this is. The agent of a node and the agent of the cluster call a program in the
// same way, though the first one sees only pods.
func (p *Pod) program() (name, kind string) {
	m := p.Metadata
	owner := ownerOf(m)
	switch owner.Kind {
	case "":
		if base := strings.TrimRight(m.GenerateName, "-."); base != "" {
			return base, kindPod
		}
		// Programs that make pods themselves put a random id into the name.
		if base := strings.Trim(uuid.ReplaceAllString(m.Name, ""), "-."); base != "" {
			return base, kindPod
		}
		return m.Name, kindPod
	case kindNode:
		return strings.TrimSuffix(m.Name, "-"+p.Spec.NodeName), kindStatic
	case kindReplicaSet:
		for _, label := range []string{labelHash, labelRollout} {
			if hash := m.Labels[label]; hash != "" {
				if base, ok := strings.CutSuffix(owner.Name, "-"+hash); ok {
					return base, kindDeployment
				}
			}
		}
	case kindJob:
		if base := ofCron(owner.Name); base != "" {
			return base, kindCron
		}
	}
	return owner.Name, owner.Kind
}

// cronDigits is how long the time in the name of a run is: minutes since 1970.
const cronDigits = 8

// ofCron finds the schedule that has made a job, empty if a person has.
func ofCron(job string) string {
	i := strings.LastIndexByte(job, '-')
	if i <= 0 || len(job)-i-1 != cronDigits {
		return ""
	}
	if _, err := strconv.ParseUint(job[i+1:], 10, 64); err != nil {
		return ""
	}
	return job[:i]
}

// Node is a machine of a cluster.
type Node struct {
	Metadata objectMeta
	Spec     struct{ Unschedulable bool }
	Status   struct {
		Capacity   struct{ CPU, Memory quantity }
		Conditions []condition
		Addresses  []struct{ Type, Address string }
		NodeInfo   struct{ KubeletVersion, ContainerRuntimeVersion string }

		DaemonEndpoints struct{ KubeletEndpoint struct{ Port int } }
	}
}

func (n Node) meta() objectMeta { return n.Metadata }

func (n *Node) address() string {
	for _, a := range n.Status.Addresses {
		if a.Type == "InternalIP" {
			return a.Address
		}
	}
	return ""
}

// workload is a Deployment, a StatefulSet or a DaemonSet.
type workload struct {
	Metadata objectMeta
	Spec     struct {
		Replicas *uint32
		Paused   bool
		Template struct{ Spec podTemplate }
	}
	Status struct {
		ObservedGeneration, Replicas, ReadyReplicas, UpdatedReplicas uint32
		// Of a DaemonSet.
		DesiredNumberScheduled, NumberReady, UpdatedNumberScheduled uint32
	}
}

func (w workload) meta() objectMeta { return w.Metadata }

type podTemplate struct{ Containers []struct{ Image string } }

func (t podTemplate) image() string {
	if len(t.Containers) == 0 {
		return ""
	}
	return t.Containers[0].Image
}

type job struct {
	Metadata objectMeta
	Spec     struct{ Template struct{ Spec podTemplate } }
	Status   struct {
		Active                    uint32
		StartTime, CompletionTime time.Time
		Conditions                []condition
	}
}

func (j job) meta() objectMeta { return j.Metadata }

func (j *job) is(kind string) bool {
	for _, c := range j.Status.Conditions {
		if c.Type == kind && c.Status == yes {
			return true
		}
	}
	return false
}

type cronJob struct {
	Metadata objectMeta
	Spec     struct {
		Schedule    string
		Suspend     bool
		JobTemplate struct {
			Spec struct{ Template struct{ Spec podTemplate } }
		}
	}
	Status struct{ LastScheduleTime, LastSuccessfulTime time.Time }
}

func (c cronJob) meta() objectMeta { return c.Metadata }

type claim struct {
	Metadata objectMeta
	Spec     struct{ StorageClassName string }
	Status   struct {
		Phase    string
		Capacity struct{ Storage quantity }
	}
}

func (c claim) meta() objectMeta { return c.Metadata }

type event struct {
	Metadata       objectMeta
	InvolvedObject struct{ Kind, Namespace, Name string }
	Reason         string
	Message        string
	Count          uint32
	FirstTimestamp time.Time
	LastTimestamp  time.Time
	EventTime      time.Time
	Series         *struct {
		Count            uint32
		LastObservedTime time.Time
	}
	Source struct{ Host string }
}

func (e event) meta() objectMeta { return e.Metadata }

// last is when it has happened the last time.
func (e *event) last() time.Time {
	at := e.LastTimestamp
	if e.Series != nil && e.Series.LastObservedTime.After(at) {
		at = e.Series.LastObservedTime
	}
	for _, other := range []time.Time{e.EventTime, e.FirstTimestamp, e.Metadata.CreationTimestamp} {
		if at.IsZero() {
			at = other
		}
	}
	return at
}

func (e *event) times() uint32 {
	n := max(1, e.Count)
	if e.Series != nil {
		n = max(n, e.Series.Count)
	}
	return n
}

// quantity is a number as people write it in Kubernetes: 500m, 1.5, 128Mi, 2G.
type quantity string

var units = map[string]float64{
	"m": 1e-3, "": 1, "k": 1e3, "M": 1e6, "G": 1e9, "T": 1e12, "P": 1e15, "E": 1e18,
	"Ki": 1 << 10, "Mi": 1 << 20, "Gi": 1 << 30, "Ti": 1 << 40, "Pi": 1 << 50, "Ei": 1 << 60,
}

func (q quantity) number() float64 {
	text := string(q)
	if v, err := strconv.ParseFloat(text, 64); err == nil { // 1e3 too
		return v
	}
	end := strings.TrimLeft(text, "+-.0123456789")
	v, err := strconv.ParseFloat(strings.TrimSuffix(text, end), 64)
	if unit, ok := units[end]; ok && err == nil {
		return v * unit
	}
	return 0
}

func (q quantity) bytes() uint64 {
	return uint64(min(max(0, q.number()), math.MaxInt64))
}
