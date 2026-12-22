package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/llm/llmtest"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

var testNet = safenet.Net{AllowLoopback: true, Timeout: 5 * time.Second}

var everyone = []struct {
	provider, model string
	usd             float64 // of one answer of the imitation
}{
	{Anthropic, "claude-sonnet-5-6", (1000*2 + 2000*0.1 + 500*2.5 + 300*10) / 1e6},
	{Anthropic, "claude-haiku-5-5", (1000*0.1 + 2000*0.01 + 500*0.125 + 300*0.5) / 1e6},
	{OpenAI, "gpt-6.2-sol", (1000*2 + 2000*0.1 + 500*2.5 + 300*10) / 1e6},
	{Google, "gemini-4-carbon", (1000*4 + 2000*0.2 + 300*20) / 1e6},
	{Local, "qwen3:32b", 0},
}

func open(s *llmtest.Server, provider, model string) Provider {
	a := Access{Provider: provider, Model: model, Key: llmtest.Key, Endpoint: s.URL}
	if provider == Local {
		a.Key, a.Endpoint, a.BaseURL = "", "", s.URL+"/v1"
	}
	return a.Open(testNet)
}

var testTools = []Tool{{Name: "look", Description: "Looks", Properties: map[string]any{"at": map[string]any{"type": "string"}}, Required: []string{"at"}}, {Name: "now"}}

// listen collects a turn.
func listen(ctx context.Context, p Provider, req Request) (text, reasoning string, end Event, err error) {
	for e, err := range p.Stream(ctx, req) {
		if err != nil {
			return text, reasoning, end, err
		}
		switch e.Kind {
		case Text:
			text += e.Text
		case Reasoning:
			reasoning += e.Text
		case End:
			end = e
		}
	}
	return text, reasoning, end, nil
}

func TestConversation(t *testing.T) {
	for _, tc := range everyone {
		t.Run(tc.model, func(t *testing.T) {
			s := llmtest.New(t, func(q llmtest.Question) llmtest.Answer {
				if len(q.Results()) == 0 {
					return llmtest.Answer{
						Reasoning: "I have to look at both of them first", Text: "Let me see what is there",
						Calls: []llmtest.Call{{Name: "look", Args: `{"at":"a"}`}, {Name: "look", Args: `{"at":"b"}`}},
					}
				}
				return llmtest.Answer{Reasoning: "Now it is clear", Text: "It is **fine**: " + strings.Join(q.Results(), ", ")}
			})
			p := open(s, tc.provider, tc.model)
			req := Request{System: "You are a test", Tools: testTools, MaxTokens: 1000, Messages: []Message{
				{Text: "Hello"}, {Turn: &Turn{Text: "Hi there"}}, {Text: "What is there?"},
			}}
			text, reasoning, end, err := listen(t.Context(), p, req)
			require.NoError(t, err)
			require.Equal(t, "Let me see what is there", text)
			require.Equal(t, "I have to look at both of them first", reasoning)
			require.Equal(t, text, end.Turn.Text)
			require.Equal(t, StopCalls, end.Turn.Stop)
			require.Len(t, end.Turn.Calls, 2)
			require.NotEqual(t, end.Turn.Calls[0].ID, end.Turn.Calls[1].ID)
			require.Equal(t, "look", end.Turn.Calls[1].Name)
			require.JSONEq(t, `{"at":"b"}`, string(end.Turn.Calls[1].Args))
			require.InDelta(t, tc.usd, end.USD, 1e-9)
			require.EqualValues(t, llmtest.Input, end.Tokens.Input)
			require.EqualValues(t, llmtest.Cached, end.Tokens.Cached)
			require.EqualValues(t, llmtest.Output, end.Tokens.Output)

			q := s.Questions()[0]
			require.Equal(t, tc.model, q.Model)
			require.Equal(t, "You are a test", q.System)
			require.Equal(t, []string{"look", "now"}, q.Tools)
			require.Equal(t, "Hi there", q.Said[1].Text)
			require.Equal(t, "assistant", q.Said[1].Role)
			require.Equal(t, "What is there?", q.Last())

			req.Messages = append(req.Messages, Message{Turn: end.Turn}, Message{Results: []Result{
				{ID: end.Turn.Calls[0].ID, Name: "look", Text: "one"}, {ID: end.Turn.Calls[1].ID, Name: "look", Text: "two", Error: true},
			}})
			req.Final = true
			text, _, end, err = listen(t.Context(), p, req)
			require.NoError(t, err)
			require.Equal(t, "It is **fine**: one, two", text)
			require.Equal(t, StopEnd, end.Turn.Stop)
			require.Empty(t, end.Turn.Calls)
			q = s.Questions()[0]
			require.True(t, q.Final)
			// The reasoning goes back signed.
			if raw, _ := json.Marshal(q.Raw); tc.provider != Local {
				require.Contains(t, string(raw), map[string]string{Anthropic: `"signature":"signed"`, OpenAI: `"encrypted_content":"signed"`, Google: `"thoughtSignature":"c2lnbmVk"`}[tc.provider])
			}
		})
	}
}

func TestStops(t *testing.T) {
	for _, tc := range everyone {
		t.Run(tc.model, func(t *testing.T) {
			s := llmtest.New(t, nil)
			p := open(s, tc.provider, tc.model)
			ask := func(a llmtest.Answer) (Event, error) {
				s.Think(func(llmtest.Question) llmtest.Answer { return a })
				_, _, end, err := listen(t.Context(), p, Request{System: "s", MaxTokens: 100, Messages: []Message{{Text: "?"}}, Brief: true})
				return end, err
			}
			end, err := ask(llmtest.Answer{Text: "I can’t", Refuse: true})
			require.NoError(t, err)
			require.Equal(t, StopRefusal, end.Turn.Stop)

			for _, c := range []struct {
				answer llmtest.Answer
				want   string
			}{
				{llmtest.Answer{Text: "Half of an answer", Cut: true}, "llm.fail.cut"},
				{llmtest.Answer{Status: 401, Error: "bad key"}, "llm.fail.key"},
				{llmtest.Answer{Status: 404, Error: "no such model"}, "llm.fail.model"},
				{llmtest.Answer{Status: 400, Error: "Your credit balance is too low"}, "llm.fail.credits"},
				{llmtest.Answer{Status: 400, Error: "prompt is too long: 2000000 tokens"}, "llm.fail.long"},
				{llmtest.Answer{Status: 400, Error: "this model requires 30-day data retention"}, "llm.fail.retention"},
				{llmtest.Answer{Status: 400, Error: "strange parameter"}, "llm.fail.rejected"},
			} {
				_, err := ask(c.answer)
				var e *Error
				require.ErrorAs(t, err, &e, c.want)
				require.Equal(t, c.want, e.Msg.Key, e.Err)
			}
		})
	}
}

// Whoever asks may leave at any moment.
func TestStopListening(t *testing.T) {
	reason := errors.New("enough")
	for _, tc := range everyone {
		t.Run(tc.model, func(t *testing.T) {
			t.Parallel()
			s := llmtest.New(t, func(llmtest.Question) llmtest.Answer {
				return llmtest.Answer{Text: strings.Repeat("a long story ", 500), Pause: 20 * time.Millisecond}
			})
			p := open(s, tc.provider, tc.model)
			req := Request{System: "s", MaxTokens: 100, Messages: []Message{{Text: "?"}}}
			for range p.Stream(t.Context(), req) { //nolint:errcheck // nobody listens to the rest
				break
			}
			ctx, cancel := context.WithCancelCause(t.Context())
			time.AfterFunc(100*time.Millisecond, func() { cancel(reason) })
			_, _, _, err := listen(ctx, p, req)
			require.ErrorIs(t, err, reason)
		})
	}
}

// OpenAI gives summaries of the reasoning only to some organizations.
func TestWithoutSummaries(t *testing.T) {
	s := llmtest.New(t, func(q llmtest.Question) llmtest.Answer {
		if r, _ := q.Raw["reasoning"].(map[string]any); r["summary"] != nil {
			return llmtest.Answer{Status: 400, Error: "Your organization must be verified to generate reasoning summaries"}
		}
		return llmtest.Answer{Text: "Fine"}
	})
	text, _, _, err := listen(t.Context(), open(s, OpenAI, "gpt-6.2-sol"), Request{System: "s", MaxTokens: 100, Messages: []Message{{Text: "?"}}})
	require.NoError(t, err)
	require.Equal(t, "Fine", text)
}

// After a handover in the middle only the texts of the first model may go back, and both models
// are paid for.
func TestHandover(t *testing.T) {
	var m anthropic.BetaMessage
	require.NoError(t, json.Unmarshal([]byte(`{"role":"assistant","model":"claude-opus-5-5","stop_reason":"tool_use","content":[
		{"type":"thinking","thinking":"","signature":"first"},{"type":"text","text":"Look: "},{"type":"tool_use","id":"t1","name":"look","input":{}},
		{"type":"fallback","from":{"model":"claude-opus-5-6"},"to":{"model":"claude-opus-5-5"},"trigger":{"type":"refusal","category":"cyber"}},
		{"type":"thinking","thinking":"","signature":"second"},{"type":"tool_use","id":"t2","name":"look","input":{"at":"b"}}],
		"usage":{"input_tokens":1,"output_tokens":1,"iterations":[
			{"type":"message","model":"claude-opus-5-6","input_tokens":1000000,"output_tokens":0,"cache_read_input_tokens":0,"cache_creation_input_tokens":0},
			{"type":"fallback_message","model":"claude-opus-4-8","input_tokens":1000000,"output_tokens":100000,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}]}}`), &m))
	turn := anthropicTurn(m)
	require.Len(t, turn.Calls, 1)
	require.Equal(t, "t2", turn.Calls[0].ID)
	raw, err := json.Marshal(turn.raw)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "first")
	require.NotContains(t, string(raw), "t1")
	for _, kept := range []string{"Look: ", "fallback", "second", "t2"} {
		require.Contains(t, string(raw), kept)
	}
	tokens, usd := anthropicAPI{}.spent(m)
	require.EqualValues(t, 2_000_000, tokens.Input)
	require.InDelta(t, 4+5+2.5, usd, 1e-9)
}

func TestCatalog(t *testing.T) {
	for _, p := range Providers[:3] {
		list := Models(p)
		require.Len(t, list, 3)
		fast, recommended := 0, 0
		for _, m := range list {
			require.Positive(t, m.InputUSD)
			require.Greater(t, m.OutputUSD, m.InputUSD)
			if m.Fast {
				fast++
			}
			if m.Recommended {
				recommended++
			}
		}
		require.Equal(t, []int{1, 1}, []int{fast, recommended})
	}
	require.Equal(t, Low, LocalModel("llama3.1:8b").Quality)
	require.Equal(t, Low, LocalModel("gemma-3-4b-it").Quality)
	require.Equal(t, Mid, LocalModel("qwen3:32b").Quality)
	require.Equal(t, Mid, LocalModel("mistral-large").Quality)
	require.InDelta(t, 200_000*0.5/1e6, cost(Anthropic, "claude-haiku-5-5", Tokens{Input: 200_000}), 1e-9)
	require.Zero(t, cost(Local, "x", Tokens{Input: 1e6}))
}
