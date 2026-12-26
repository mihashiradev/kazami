package alerting

import (
	"strconv"
	"strings"
)

// Cause is why something has failed, as far as it was known when the alert fired.
type Cause struct {
	Reason string `json:"reason" enum:"no_place,image,exit,oom,start,health,node,other" description:"As in the trouble of a service of a cluster; oom means that memory ran out"`
	// Code is the exit code of a program, 0 if there is none.
	Code   int    `json:"code"`
	Detail string `json:"detail" description:"In the words of Docker or of the cluster"`
	Line   string `json:"line" description:"What the program wrote last. Empty for those who may not read logs"`
}

// ReasonOOM means that memory ran out. Other reasons are those of agentproto.ClusterTrouble.
const ReasonOOM = "oom"

const (
	exitText = "exit "
	oomText  = "OOMKilled"
)

// CauseOf reads the reason of a cluster: agents write exit codes into the detail.
func CauseOf(reason, detail string) Cause {
	c := Cause{Reason: reason, Detail: detail}
	if detail == oomText {
		return Cause{Reason: ReasonOOM}
	}
	if code, ok := strings.CutPrefix(detail, exitText); ok {
		if n, err := strconv.Atoi(code); err == nil {
			c.Code, c.Detail = n, ""
		}
	}
	return c
}
