// Package llmtest imitates the APIs of all model providers for tests: what the "model" says is
// decided by a function.
package llmtest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Key is the only key that the imitation accepts.
const Key = "sk-ant-imitation-key-0123456789"

// Said is a part of a conversation as the provider sees it.
type Said struct {
	Role    string // user or assistant
	Text    string
	Results []string
}

// Question is a request to the model.
type Question struct {
	Model  string
	System string
	Tools  []string
	Final  bool // tools are forbidden
	Said   []Said
	Raw    map[string]any
}

// Last is the text of the last message with a text.
func (q Question) Last() string {
	for i := len(q.Said) - 1; i >= 0; i-- {
		if q.Said[i].Role == "user" && q.Said[i].Text != "" {
			return q.Said[i].Text
		}
	}
	return ""
}

// Results are the answers of tools in the last message.
func (q Question) Results() []string {
	if len(q.Said) == 0 {
		return nil
	}
	return q.Said[len(q.Said)-1].Results
}

// Call is a use of a tool.
type Call struct {
	Name string
	Args string // JSON
}

// Answer is what the model says.
type Answer struct {
	Reasoning string
	Text      string
	Calls     []Call
	Refuse    bool
	Cut       bool // the connection breaks in the middle
	// Status and Error make the answer an error.
	Status int
	Error  string
	// Pause is before every piece.
	Pause time.Duration
}

// Usage of every request, for the checks of costs.
const (
	Input  = 1000
	Cached = 2000
	Write  = 500
	Output = 300
)

// Server is the imitation.
type Server struct {
	*httptest.Server
	mu        sync.Mutex
	brain     func(Question) Answer
	questions []Question
	models    []string
}

// New starts a server.
func New(t *testing.T, brain func(Question) Answer) *Server {
	s := NewServer(brain)
	t.Cleanup(s.Close)
	return s
}

// NewServer starts a server that is not bound to a test.
func NewServer(brain func(Question) Answer) *Server {
	s := &Server{brain: brain, models: []string{"qwen3:32b", "llama3.1:8b", "nomic-embed-text"}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Think replaces what decides about the answers.
func (s *Server) Think(brain func(Question) Answer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.brain = brain
}

// Questions returns what was asked since the last call.
func (s *Server) Questions() []Question {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.questions
	s.questions = nil
	return out
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("X-Api-Key") + r.Header.Get("X-Goog-Api-Key") + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	local := strings.HasSuffix(r.URL.Path, "/chat/completions")
	if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models") && key == "" {
		local = true
	}
	if key != Key && !local {
		fail(w, http.StatusUnauthorized, "invalid x-api-key")
		return
	}
	if r.Method == http.MethodGet {
		list := []map[string]string{}
		for _, id := range s.models {
			list = append(list, map[string]string{"id": id})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
		return
	}
	raw, _ := io.ReadAll(r.Body)
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	read, write := readAnthropic, writeAnthropic
	switch {
	case strings.HasSuffix(r.URL.Path, "/responses"):
		read, write = readResponses, writeResponses
	case local:
		read, write = readChat, writeChat
	case strings.Contains(r.URL.Path, ":streamGenerateContent"):
		read, write = readGoogle, writeGoogle
		name := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		body["model"] = strings.TrimSuffix(name, ":streamGenerateContent")
	}
	q := read(body)
	q.Model, q.Raw = text(body["model"]), body
	s.mu.Lock()
	s.questions = append(s.questions, q)
	brain := s.brain
	s.mu.Unlock()
	a := brain(q)
	if a.Status != 0 {
		fail(w, a.Status, a.Error)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	flush := http.NewResponseController(w)
	write(q, a, func(name string, event any) {
		if a.Pause > 0 {
			select {
			case <-r.Context().Done():
			case <-time.After(a.Pause):
			}
		}
		raw, _ := json.Marshal(event)
		if s, ok := event.(string); ok {
			raw = []byte(s)
		}
		if name != "" {
			_, _ = fmt.Fprintf(w, "event: %s\n", name)
		}
		_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
		_ = flush.Flush()
	})
}

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Should-Retry", "false")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": map[string]any{"type": "error", "code": status, "status": "ERROR", "message": message}})
}

type obj = map[string]any

func text(v any) string {
	s, _ := v.(string)
	return s
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func dict(v any) obj {
	m, _ := v.(obj)
	return m
}

// pieces cuts a text so that the reader has to put it together.
func pieces(s string) (out []string) {
	words := strings.SplitAfter(s, " ")
	for i := 0; i < len(words); i += 3 {
		out = append(out, strings.Join(words[i:min(i+3, len(words))], ""))
	}
	if s == "" {
		return nil
	}
	return out
}

func readAnthropic(b obj) (q Question) {
	for _, t := range list(b["system"]) {
		q.System += text(dict(t)["text"])
	}
	for _, t := range list(b["tools"]) {
		q.Tools = append(q.Tools, text(dict(t)["name"]))
	}
	q.Final = text(dict(b["tool_choice"])["type"]) == "none"
	for _, m := range list(b["messages"]) {
		said := Said{Role: text(dict(m)["role"])}
		for _, c := range list(dict(m)["content"]) {
			said.Text += text(dict(c)["text"])
			for _, r := range list(dict(c)["content"]) {
				said.Results = append(said.Results, text(dict(r)["text"]))
			}
		}
		q.Said = append(q.Said, said)
	}
	return q
}

func writeAnthropic(q Question, a Answer, send func(string, any)) {
	usage := obj{"input_tokens": Input, "cache_read_input_tokens": Cached, "cache_creation_input_tokens": Write, "output_tokens": 1}
	send("message_start", obj{"type": "message_start", "message": obj{"id": "msg_1", "type": "message", "role": "assistant", "model": q.Model, "content": []any{}, "stop_reason": nil, "usage": usage}})
	n := 0
	block := func(start obj, deltas ...obj) {
		send("content_block_start", obj{"type": "content_block_start", "index": n, "content_block": start})
		for _, d := range deltas {
			send("content_block_delta", obj{"type": "content_block_delta", "index": n, "delta": d})
		}
		send("content_block_stop", obj{"type": "content_block_stop", "index": n})
		n++
	}
	deltas := func(kind, field, s string) (out []obj) {
		for _, p := range pieces(s) {
			out = append(out, obj{"type": kind, field: p})
		}
		return out
	}
	block(obj{"type": "thinking", "thinking": "", "signature": ""}, append(deltas("thinking_delta", "thinking", a.Reasoning), obj{"type": "signature_delta", "signature": "signed"})...)
	if a.Text != "" {
		block(obj{"type": "text", "text": ""}, deltas("text_delta", "text", a.Text)...)
	}
	if a.Cut {
		return
	}
	stop := "end_turn"
	for i, c := range a.Calls {
		stop = "tool_use"
		block(obj{"type": "tool_use", "id": fmt.Sprintf("toolu_%d_%d", len(q.Said), i), "name": c.Name, "input": obj{}}, obj{"type": "input_json_delta", "partial_json": c.Args})
	}
	if a.Refuse {
		stop = "refusal"
	}
	send("message_delta", obj{"type": "message_delta", "delta": obj{"stop_reason": stop, "stop_sequence": nil}, "usage": obj{"output_tokens": Output}})
	send("message_stop", obj{"type": "message_stop"})
}

func readResponses(b obj) (q Question) {
	q.System = text(b["instructions"])
	for _, t := range list(b["tools"]) {
		q.Tools = append(q.Tools, text(dict(t)["name"]))
	}
	q.Final = text(b["tool_choice"]) == "none"
	for _, item := range list(b["input"]) {
		i := dict(item)
		switch text(i["type"]) {
		case "function_call_output":
			if n := len(q.Said); n > 0 && q.Said[n-1].Role == "user" {
				q.Said[n-1].Results = append(q.Said[n-1].Results, text(i["output"]))
			} else {
				q.Said = append(q.Said, Said{Role: "user", Results: []string{text(i["output"])}})
			}
		case "", "message":
			said := Said{Role: text(i["role"]), Text: text(i["content"])}
			for _, c := range list(i["content"]) {
				said.Text += text(dict(c)["text"])
			}
			q.Said = append(q.Said, said)
		case "function_call":
			q.Said = append(q.Said, Said{Role: "assistant"})
		}
	}
	return q
}

func writeResponses(q Question, a Answer, send func(string, any)) {
	output := []any{obj{"type": "reasoning", "id": "rs_1", "summary": []any{obj{"type": "summary_text", "text": a.Reasoning}}, "encrypted_content": "signed"}}
	for _, p := range pieces(a.Reasoning) {
		send("", obj{"type": "response.reasoning_summary_text.delta", "delta": p})
	}
	for _, p := range pieces(a.Text) {
		send("", obj{"type": "response.output_text.delta", "delta": p})
	}
	if a.Cut {
		return
	}
	if a.Text != "" {
		output = append(output, obj{"type": "message", "id": "msg_1", "role": "assistant", "status": "completed", "content": []any{obj{"type": "output_text", "text": a.Text, "annotations": []any{}}}})
	}
	for i, c := range a.Calls {
		output = append(output, obj{"type": "function_call", "id": fmt.Sprintf("fc_%d", i), "call_id": fmt.Sprintf("call_%d_%d", len(q.Said), i), "name": c.Name, "arguments": c.Args, "status": "completed"})
	}
	kind, res := "response.completed", obj{
		"id": "resp_1", "status": "completed", "model": q.Model, "output": output,
		"usage": obj{"input_tokens": Input + Cached + Write, "input_tokens_details": obj{"cached_tokens": Cached, "cache_write_tokens": Write}, "output_tokens": Output},
	}
	if a.Refuse {
		kind, res["status"], res["incomplete_details"] = "response.incomplete", "incomplete", obj{"reason": "content_filter"}
	}
	send("", obj{"type": kind, "response": res})
}

func readChat(b obj) (q Question) {
	for _, t := range list(b["tools"]) {
		q.Tools = append(q.Tools, text(dict(dict(t)["function"])["name"]))
	}
	q.Final = len(q.Tools) == 0
	for _, item := range list(b["messages"]) {
		m := dict(item)
		switch role := text(m["role"]); role {
		case "system":
			q.System = text(m["content"])
		case "tool":
			if n := len(q.Said); n > 0 && q.Said[n-1].Role == "user" {
				q.Said[n-1].Results = append(q.Said[n-1].Results, text(m["content"]))
			} else {
				q.Said = append(q.Said, Said{Role: "user", Results: []string{text(m["content"])}})
			}
		default:
			q.Said = append(q.Said, Said{Role: role, Text: text(m["content"])})
		}
	}
	return q
}

func writeChat(q Question, a Answer, send func(string, any)) {
	delta := func(d obj, reason any) {
		send("", obj{"id": "1", "object": "chat.completion.chunk", "model": q.Model, "choices": []any{obj{"index": 0, "delta": d, "finish_reason": reason}}})
	}
	for _, p := range pieces(a.Reasoning) {
		delta(obj{"role": "assistant", "content": "", "reasoning": p}, nil)
	}
	for _, p := range pieces(a.Text) {
		delta(obj{"content": p}, nil)
	}
	if a.Cut {
		return
	}
	reason := "stop"
	for i, c := range a.Calls { // like Ollama: every call at once, all with the same index
		reason = "tool_calls"
		delta(obj{"tool_calls": []any{obj{"index": 0, "id": fmt.Sprintf("call_%d_%d", len(q.Said), i), "type": "function", "function": obj{"name": c.Name, "arguments": c.Args}}}}, nil)
	}
	if a.Refuse {
		reason = "content_filter"
	}
	delta(obj{}, reason)
	send("", obj{"id": "1", "object": "chat.completion.chunk", "model": q.Model, "choices": []any{}, "usage": obj{"prompt_tokens": Input + Cached, "completion_tokens": Output, "prompt_tokens_details": obj{"cached_tokens": Cached}}})
	send("", "[DONE]")
}

func readGoogle(b obj) (q Question) {
	for _, p := range list(dict(b["systemInstruction"])["parts"]) {
		q.System += text(dict(p)["text"])
	}
	for _, t := range list(b["tools"]) {
		for _, f := range list(dict(t)["functionDeclarations"]) {
			q.Tools = append(q.Tools, text(dict(f)["name"]))
		}
	}
	q.Final = text(dict(dict(b["toolConfig"])["functionCallingConfig"])["mode"]) == "NONE"
	for _, c := range list(b["contents"]) {
		said := Said{Role: strings.Replace(text(dict(c)["role"]), "model", "assistant", 1)}
		for _, p := range list(dict(c)["parts"]) {
			said.Text += text(dict(p)["text"])
			if r := dict(dict(p)["functionResponse"]); r != nil {
				answer := dict(r["response"])
				said.Results = append(said.Results, text(answer["output"])+text(answer["error"]))
			}
		}
		q.Said = append(q.Said, said)
	}
	return q
}

func writeGoogle(_ Question, a Answer, send func(string, any)) {
	parts := func(reason any, list ...any) {
		c := obj{"content": obj{"role": "model", "parts": list}, "index": 0}
		if reason != nil {
			c["finishReason"] = reason
		}
		send("", obj{
			"candidates":    []any{c},
			"usageMetadata": obj{"promptTokenCount": Input + Cached, "cachedContentTokenCount": Cached, "candidatesTokenCount": Output - 100, "thoughtsTokenCount": 100},
		})
	}
	for _, p := range pieces(a.Reasoning) {
		parts(nil, obj{"text": p, "thought": true})
	}
	for _, p := range pieces(a.Text) {
		parts(nil, obj{"text": p})
	}
	if a.Cut {
		return
	}
	for i, c := range a.Calls {
		parts(nil, obj{"functionCall": obj{"id": fmt.Sprintf("f%d", i), "name": c.Name, "args": json.RawMessage(c.Args)}, "thoughtSignature": "c2lnbmVk"})
	}
	if a.Refuse {
		parts("SAFETY")
		return
	}
	parts("STOP", obj{"text": ""})
}
