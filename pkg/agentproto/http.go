// Package agentproto is what the agent and the hub agree on: messages, addresses and headers.
package agentproto

import (
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Addresses of the hub that agents use, relative to its public address.
const (
	PathReport  = "/agent/v1/report"
	PathReady   = "/readyz" // whether the hub works, open to everybody
	PathActions = "/agent/v1/actions"
	PathCluster = "/agent/v1/cluster"
	PathMetrics = "/api/v1/write"
	PathLogs    = "/otlp/v1/logs"
)

// Headers of requests and answers.
const (
	// HeaderHost carries the id of the host.
	HeaderHost = "X-Kazami-Host-Id"
	// HeaderBatch is the id of a batch. A repeated batch has the same one.
	HeaderBatch = "X-Kazami-Batch"
	// HeaderReplay is "1" if the hub may have this batch already.
	HeaderReplay = "X-Kazami-Replay"
	// HeaderSource is the id of the source if a batch holds metrics that the agent has read from
	// another program.
	HeaderSource = "X-Kazami-Source"
	// HeaderBoot is in every answer to an agent. A new value means that the hub was restarted.
	HeaderBoot = "X-Kazami-Boot"
)

// Kinds of Action. There is nothing else that an agent can do with a container.
const (
	ActionStart   = "start"
	ActionStop    = "stop"
	ActionRestart = "restart"
)

// ActionWait is how long the hub holds a question of an agent. Proxies close silent connections
// after a minute, and the agent waits for 30 seconds.
const ActionWait = 20 * time.Second

// Codes of Problem.
const (
	ProblemDocker     = "docker_unavailable"
	ProblemKubernetes = "kubernetes_unavailable" // the agent works in a cluster, but does not see its pods
	ProblemMetrics    = "metrics"
	ProblemSMART      = "smart"
	ProblemLogs       = "logs"
	ProblemJournal    = "journal"
	ProblemRejected   = "rejected"
	ProblemBufferFull = "buffer_full"
)

// Whether an agent reads targets, see AgentInfo.
const (
	ScrapeOn  = "on"
	ScrapeOff = "off"
)

// Codes of ScrapeStatus.
const (
	// ScrapeGone means that there is no such container, ScrapeStopped that it does not run.
	ScrapeGone    = "gone"
	ScrapeStopped = "stopped"
	// ScrapeNoWay means that the machine has no way to the network of the container.
	ScrapeNoWay = "no_way"
	// ScrapeForbidden means that the address is not one of the machine, and its owner has not allowed it.
	ScrapeForbidden = "forbidden"
	ScrapeDNS       = "dns"
	ScrapeRefused   = "refused"
	ScrapeTimeout   = "timeout"
	ScrapeTLS       = "tls"
	ScrapeHTTP      = "http" // the detail is the status
	ScrapeFormat    = "format"
	ScrapeTooBig    = "too_big"
	ScrapeTooMany   = "too_many" // series
	ScrapeFailed    = "failed"

	// These are only for programs with a type.

	ScrapePassword = "password"
	ScrapeGrant    = "grant"    // the user may not read statistics; a part of the metrics may still come
	ScrapeDenied   = "denied"   // the database does not let anybody in from the machine
	ScrapeDatabase = "database" // there is no such database
	ScrapeFull     = "full"     // no free connections
	ScrapeSecret   = "secret"   // the file with the password cannot be read
	// ScrapeExporter means that the exporter does not work. The detail is kernel, missing or empty.
	ScrapeExporter = "exporter"
)

// Clusters, see Member and ClusterReport.
const (
	ClusterSwarm      = "swarm"
	ClusterKubernetes = "kubernetes"
	// ClusterNoLeader means that most of the managers are away.
	ClusterNoLeader = "no_leader"

	NodeReady = "ready"
	NodeDown  = "down"

	NodeActive = "active"
	NodePause  = "pause"
	NodeDrain  = "drain"

	PressureMemory = "memory"
	PressureDisk   = "disk"
	PressurePIDs   = "pids"

	VolumeBound   = "bound"
	VolumePending = "pending"
	VolumeLost    = "lost"
)

// What ClusterService.update may be.
const (
	UpdateRuns     = "updating"
	UpdatePaused   = "paused"
	UpdateRollback = "rollback"
	// UpdateStuck means that the old version works, but the new one does not start.
	UpdateStuck = "stuck"
)

// Modes of ClusterService.
const (
	ModeReplicated = "replicated"
	ModeGlobal     = "global"
	ModeJob        = "job"
	ModeCron       = "cron"
)

// Reasons of ClusterTrouble.
const (
	TroubleNoPlace  = "no_place" // no node fits
	TroubleImage    = "image"    // the image cannot be downloaded
	TroubleExit     = "exit"     // the program ends right after the start
	TroubleStart    = "start"    // the container cannot be started
	TroubleHealth   = "health"   // the health check fails
	TroubleNode     = "node"     // the node does not respond
	TroubleStarting = "starting" // nothing is wrong yet
	TroubleOther    = "other"
)

// Whether an agent checks addresses for the hub, see AgentInfo.
const (
	ChecksOn  = "on"
	ChecksOff = "off"
)

// What an agent collects about processes, see AgentInfo.
const (
	ProcessesOn   = "on"
	ProcessesArgs = "args" // with the arguments of programs
	ProcessesOff  = "off"
)

// Codes of CheckResult, besides those of ScrapeStatus: forbidden, dns, refused, timeout, tls, http and
// failed.
const (
	ProbeCert      = "cert"      // the detail is one of Cert…
	ProbeText      = "text"      // the detail is missing or found
	ProbeRecord    = "record"    // of DNS; the detail is missing or other
	ProbeRedirects = "redirects" // there are too many of them
	// ProbeNoPing means that the system does not let the program send packets of ICMP.
	ProbeNoPing = "no_ping"
)

// What is wrong with a certificate.
const (
	CertExpired = "expired"
	CertName    = "name"    // it is for another site
	CertUnknown = "unknown" // nobody trusts who has signed it
)

// Types of programs that an agent knows how to read, see ScrapeTarget.
const (
	TypePostgres = "postgres"
	TypeMySQL    = "mysql"
	TypeRedis    = "redis"
	TypeNginx    = "nginx"
)

// Whether an agent reads files with logs, see AgentInfo.
const (
	LogFilesOn  = "on"
	LogFilesOff = "off"
)

// Codes of LogFilesStatus.
const (
	LogFilesNone = "none" // nothing fits the mask
	// LogFilesForbidden means that the owner of the machine has not allowed this folder.
	LogFilesForbidden = "forbidden"
	LogFilesDenied    = "denied"   // the system does not let the agent read it
	LogFilesOutside   = "outside"  // a link leads out of the allowed folder
	LogFilesBinary    = "binary"   // it is not a text
	LogFilesTooMany   = "too_many" // only the newest files are read
	LogFilesBehind    = "behind"   // they grow faster than they are read, a part was left out
	LogFilesFailed    = "failed"
)

// LogFolder is the folder that every agent may read unless its owner forbids it.
const LogFolder = "/var/log"

const (
	maxLogPath = 300
	// Every one of them multiplies the folders that have to be looked through.
	maxLogMasks = 3
)

// ValidLogPath checks the path of a file with a log. Every part of it may be a mask for path.Match.
func ValidLogPath(p string) bool {
	if len(p) > maxLogPath || !path.IsAbs(p) || path.Clean(p) != p || p == "/" || !utf8.ValidString(p) || strings.ContainsFunc(p, unicode.IsControl) {
		return false
	}
	if _, err := path.Match(p, ""); err != nil {
		return false
	}
	masks := 0
	for part := range strings.SplitSeq(p, "/") {
		if strings.ContainsAny(part, "*?[") {
			masks++
		}
	}
	return masks <= maxLogMasks
}

// SecretFolder is where files with passwords are on a machine, see ScrapeTarget.secret_file.
const SecretFolder = "/etc/kazami/secrets" //nolint:gosec // it is a path

var secretFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// ValidSecretFile checks the name of a file with a password.
func ValidSecretFile(name string) bool { return secretFile.MatchString(name) }

// Types lists them all.
var Types = []string{TypePostgres, TypeMySQL, TypeRedis, TypeNginx}

// ServiceSeparator joins the project and the service in ScrapeTarget.container. Names of
// containers cannot have it.
const ServiceSeparator = "/"

// GroupOf is what a container is called as a target and as a service: "project/service" if it belongs
// to a service, because its other containers are the same program. Otherwise it is its name.
func GroupOf(name, project, service string) string {
	if service != "" {
		return project + ServiceSeparator + service
	}
	return name
}

// ScrapePath is where metrics are if nobody tells another path.
const ScrapePath = "/metrics"
