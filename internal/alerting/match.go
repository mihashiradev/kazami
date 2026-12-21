// Package alerting holds the logic of alerts without any storage: how a rule becomes an alert,
// which routes an alert takes and when a message is due.
package alerting

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Labels that a rule itself puts on its alerts.
const (
	LabelName     = "alertname"
	LabelSeverity = "severity"
	LabelProject  = "project"
)

// Severities, from the most important one.
const (
	Critical = "critical"
	Warning  = "warning"
	Info     = "info"
)

// Severities lists all of them.
var Severities = []string{Critical, Warning, Info}

const (
	maxMatchers = 20
	maxValue    = 1000
)

var reLabel = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_.]{0,127}$`)

// ErrMatcher means that a condition cannot be understood.
var ErrMatcher = errors.New("wrong condition")

// Matcher is a condition on a label. A label that is not there has an empty value.
type Matcher struct {
	Label string `json:"label"`
	Op    string `json:"op" enum:"=,!=,=~,!~"`
	Value string `json:"value"`
}

func (m Matcher) String() string { return fmt.Sprintf("%s%s%q", m.Label, m.Op, m.Value) }

// Matchers are conditions that must all be true.
type Matchers []Matcher

// Check tidies the conditions and reports a wrong one.
func (ms Matchers) Check() (Matchers, error) {
	if len(ms) > maxMatchers {
		return nil, ErrMatcher
	}
	out := make(Matchers, 0, len(ms))
	for _, m := range ms {
		m.Label = strings.TrimSpace(m.Label)
		if !reLabel.MatchString(m.Label) || !slices.Contains([]string{"=", "!=", "=~", "!~"}, m.Op) || len(m.Value) > maxValue || !utf8.ValidString(m.Value) {
			return nil, fmt.Errorf("%w: %s", ErrMatcher, m)
		}
		if strings.HasSuffix(m.Op, "~") {
			if _, err := m.regexp(); err != nil {
				return nil, fmt.Errorf("%w: %s", ErrMatcher, m)
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func (m Matcher) regexp() (*regexp.Regexp, error) { return regexp.Compile("^(?:" + m.Value + ")$") }

// Match reports whether labels fit all conditions.
func (ms Matchers) Match(labels map[string]string) bool {
	for _, m := range ms {
		have, ok := labels[m.Label], false
		switch m.Op {
		case "=":
			ok = have == m.Value
		case "!=":
			ok = have != m.Value
		default:
			re, err := m.regexp()
			ok = err == nil && re.MatchString(have) == (m.Op == "=~")
		}
		if !ok {
			return false
		}
	}
	return true
}
