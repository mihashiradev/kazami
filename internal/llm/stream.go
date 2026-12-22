package llm

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

// Tool is something that a model may ask the hub to do.
type Tool struct {
	Name        string
	Description string
	Properties  map[string]any // JSON Schema by the name of a parameter
	Required    []string
}

func (t Tool) schema() map[string]any {
	required := t.Required
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": t.Properties, "required": required, "additionalProperties": false}
}

// Call is a request of a model to run a tool.
type Call struct {
	ID   string
	Name string
	Args json.RawMessage
}

// Result is the answer of a tool.
type Result struct {
	ID    string
	Name  string
	Text  string
	Error bool
}

// Message is a part of a conversation: a question, results of tools, or a turn of the model.
type Message struct {
	Text    string
	Results []Result
	// Turn is set for what the model has said.
	Turn *Turn
}

// Turn is what a model has said in one go.
type Turn struct {
	Text  string
	Calls []Call
	Stop  Stop
	// raw is the turn in the format of its provider. It goes back unchanged: the reasoning in it
	// is signed.
	raw any
}

// Stop is why a turn has ended.
type Stop string

// Reasons.
const (
	StopEnd     Stop = "end"
	StopCalls   Stop = "calls"
	StopLength  Stop = "length"  // there was no room for the whole answer
	StopRefusal Stop = "refusal" // the provider or the model declined
)

// Request is a turn of a conversation to be made.
type Request struct {
	System    string
	Tools     []Tool
	Messages  []Message
	MaxTokens int64
	// Final forbids to use tools: the model has to answer now.
	Final bool
	// Brief is for short tasks: little reasoning, and nobody will see it.
	Brief bool
}

// Kind is the kind of an event.
type Kind int

// Kinds.
const (
	Text      Kind = iota // a piece of the answer
	Reasoning             // a piece of the summary of the reasoning
	End                   // the whole turn and what it has cost, always the last
)

// Event is a piece of a turn.
type Event struct {
	Kind   Kind
	Text   string
	Turn   *Turn
	Tokens Tokens
	USD    float64
}

// Provider talks to models.
type Provider interface {
	Stream(ctx context.Context, req Request) iter.Seq2[Event, error]
}

// Open makes a client for the chosen model.
func (a Access) Open(n safenet.Net) Provider {
	c := client{Access: a, base: a.endpoint(), http: n.Streaming()}
	switch a.Provider {
	case Anthropic:
		return anthropicAPI{c}
	case Google:
		return googleAPI{c}
	case OpenAI:
		return openaiAPI{c}
	}
	return chatAPI{c}
}

type client struct {
	Access
	base string
	http *http.Client
}

// run turns a function that emits events into a sequence. emit returns false when nobody listens
// any more.
func run(fn func(emit func(Event) bool) error) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {
		listens := true
		err := fn(func(e Event) bool {
			listens = listens && yield(e, nil)
			return listens
		})
		if err != nil && listens {
			yield(Event{}, err)
		}
	}
}

// Ask collects a whole turn.
func Ask(ctx context.Context, p Provider, req Request) (Event, error) {
	for e, err := range p.Stream(ctx, req) {
		if err != nil {
			return Event{}, err
		}
		if e.Kind == End {
			return e, nil
		}
	}
	return Event{}, errCut
}

// Error is a failure of a provider with a text for people.
type Error struct {
	Msg apperr.Msg
	Err error // for the log
}

func (e *Error) Error() string { return "model provider: " + e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// errCut means that the stream ended before the turn did.
var errCut = &Error{Msg: apperr.M("llm.fail.cut"), Err: errors.New("the stream was cut off")}

const maxDetail = 300

// failed explains an answer of a provider that is an error. code is its own name of the error.
func (a Access) failed(err error, status int, code, text string) error {
	low := strings.ToLower(code + " " + text)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	var m apperr.Msg
	switch {
	case has("credit balance", "insufficient_quota", "billing"):
		m = apperr.M("llm.fail.credits")
	case has("prompt is too long", "context_length", "context length", "context window", "exceeds the maximum number of tokens"), status == http.StatusRequestEntityTooLarge:
		m = apperr.M("llm.fail.long")
	case has("data retention"):
		m = apperr.M("llm.fail.retention", "model", a.Model)
	case status == http.StatusUnauthorized, status == http.StatusForbidden, has("api key not valid", "api_key_invalid"):
		m = apperr.M("llm.fail.key")
	case status == http.StatusNotFound:
		m = apperr.M("llm.fail.model", "model", a.Model)
	case status == http.StatusTooManyRequests, has("rate_limit"):
		m = apperr.M("llm.fail.limit")
	case status >= http.StatusInternalServerError, has("overloaded", "server_error"):
		m = apperr.M("llm.fail.busy")
	case text != "":
		m = apperr.M("llm.fail.rejected", "text", cutText(strings.Join(strings.Fields(text), " "), maxDetail))
	default:
		m = apperr.M("llm.fail.status", "status", status)
	}
	return &Error{Msg: m, Err: err}
}

// broken explains a failure without an answer.
func broken(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	m := apperr.M("llm.fail.cut")
	if reason := check.Network(err); reason != nil {
		m = *reason
	}
	return &Error{Msg: m, Err: err}
}

func cutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
