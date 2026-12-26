// Package agentproto is what the agent and the hub agree on: messages, addresses and headers.
package agentproto

import "time"

// Addresses of the hub that agents use, relative to its public address.
const (
	PathReport  = "/agent/v1/report"
	PathActions = "/agent/v1/actions"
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
)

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
