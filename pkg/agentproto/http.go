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
