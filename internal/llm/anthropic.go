package llm

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

type anthropicAPI struct{ client }

func (p anthropicAPI) params(req Request) anthropic.BetaMessageNewParams {
	cache := anthropic.NewBetaCacheControlEphemeralParam()
	out := anthropic.BetaMessageNewParams{
		Model: p.Model, MaxTokens: req.MaxTokens, CacheControl: cache,
		System:   []anthropic.BetaTextBlockParam{{Text: req.System, CacheControl: cache}},
		Thinking: anthropic.BetaThinkingConfigParamUnion{OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{Display: anthropic.BetaThinkingConfigAdaptiveDisplaySummarized}},
	}
	if req.Brief {
		out.OutputConfig.Effort = anthropic.BetaOutputConfigEffortLow
		out.Thinking.OfAdaptive.Display = anthropic.BetaThinkingConfigAdaptiveDisplayOmitted
	}
	// Questions about attacks and failed logins may look like an attack themselves. The provider
	// hands a declined one over to another of its models. The small one has no such thing.
	if m, _ := Known(Anthropic, p.Model); !m.Fast {
		out.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		out.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	for _, t := range req.Tools {
		schema := anthropic.BetaToolInputSchemaParam{Properties: t.Properties, Required: t.Required, ExtraFields: map[string]any{"additionalProperties": false}}
		tool := anthropic.BetaToolUnionParamOfTool(schema, t.Name)
		tool.OfTool.Description = anthropic.String(t.Description)
		out.Tools = append(out.Tools, tool)
	}
	if req.Final && len(req.Tools) > 0 {
		out.ToolChoice = anthropic.BetaToolChoiceUnionParam{OfNone: &anthropic.BetaToolChoiceNoneParam{}}
	}
	for _, m := range req.Messages {
		if m.Turn != nil {
			if own, ok := m.Turn.raw.(anthropic.BetaMessageParam); ok {
				out.Messages = append(out.Messages, own)
			} else {
				out.Messages = append(out.Messages, anthropic.BetaMessageParam{
					Role: anthropic.BetaMessageParamRoleAssistant, Content: []anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(m.Turn.Text)},
				})
			}
			continue
		}
		var parts []anthropic.BetaContentBlockParamUnion
		for _, r := range m.Results {
			parts = append(parts, anthropic.NewBetaToolResultBlock(r.ID, r.Text, r.Error))
		}
		if m.Text != "" {
			parts = append(parts, anthropic.NewBetaTextBlock(m.Text))
		}
		out.Messages = append(out.Messages, anthropic.NewBetaUserMessage(parts...))
	}
	return out
}

// returned prepares a turn for the next request. After a handover in the middle of a turn the
// reasoning and the calls of the first model have to go.
func returned(m anthropic.BetaMessage) anthropic.BetaMessageParam {
	last := -1
	for i, b := range m.Content {
		if b.Type == "fallback" {
			last = i
		}
	}
	out := m.ToParam()
	if last < 0 {
		return out
	}
	kept := out.Content[:0]
	for i, b := range out.Content {
		if kind := m.Content[i].Type; i > last || kind == "text" || kind == "fallback" {
			kept = append(kept, b)
		}
	}
	out.Content = kept
	return out
}

func anthropicTurn(m anthropic.BetaMessage) *Turn {
	t := &Turn{raw: returned(m)}
	var text strings.Builder
	for _, b := range m.Content {
		switch b.Type {
		case "text":
			text.WriteString(b.Text)
		case "fallback":
			t.Calls = nil // the calls of the first model do not count
		case "tool_use":
			t.Calls = append(t.Calls, Call{ID: b.ID, Name: b.Name, Args: json.RawMessage(b.Input)})
		}
	}
	t.Text = text.String()
	switch m.StopReason {
	case anthropic.BetaStopReasonRefusal:
		t.Stop = StopRefusal
	case anthropic.BetaStopReasonMaxTokens, anthropic.BetaStopReasonModelContextWindowExceeded:
		t.Stop = StopLength
	case anthropic.BetaStopReasonToolUse:
		t.Stop = StopCalls
	default:
		t.Stop = StopEnd
	}
	return t
}

func (p anthropicAPI) spent(m anthropic.BetaMessage) (all Tokens, usd float64) {
	add := func(model string, t Tokens) {
		all.Add(t)
		usd += cost(Anthropic, model, t)
	}
	for _, i := range m.Usage.Iterations { // one for every model that has worked on the turn
		add(i.Model, Tokens{Input: i.InputTokens, Cached: i.CacheReadInputTokens, Write: i.CacheCreationInputTokens, Output: i.OutputTokens})
	}
	if len(m.Usage.Iterations) == 0 {
		u := m.Usage
		add(p.Model, Tokens{Input: u.InputTokens, Cached: u.CacheReadInputTokens, Write: u.CacheCreationInputTokens, Output: u.OutputTokens})
	}
	return all, usd
}

func (p anthropicAPI) Stream(ctx context.Context, req Request) iter.Seq2[Event, error] {
	return run(func(emit func(Event) bool) error {
		api := anthropic.NewBetaMessageService(option.WithBaseURL(p.base), option.WithAPIKey(p.Key), option.WithHTTPClient(p.http))
		stream := api.NewStreaming(ctx, p.params(req))
		defer func() { _ = stream.Close() }()
		var all anthropic.BetaMessage
		ended := false
		for stream.Next() {
			e := stream.Current()
			if err := all.Accumulate(e); err != nil {
				return &Error{Msg: errCut.Msg, Err: err}
			}
			ended = ended || e.Type == "message_stop"
			if e.Type != "content_block_delta" {
				continue
			}
			ok := true
			switch e.Delta.Type {
			case "text_delta":
				ok = emit(Event{Kind: Text, Text: e.Delta.Text})
			case "thinking_delta":
				ok = emit(Event{Kind: Reasoning, Text: e.Delta.Thinking})
			}
			if !ok {
				return nil
			}
		}
		if err := stream.Err(); err != nil {
			var bad *anthropic.Error
			if errors.As(err, &bad) && ctx.Err() == nil {
				var body struct {
					Error struct {
						Message string `json:"message"`
					} `json:"error"`
				}
				_ = json.Unmarshal([]byte(bad.RawJSON()), &body) // without a text there is still the status
				return p.failed(err, bad.StatusCode, string(bad.Type()), body.Error.Message)
			}
			return broken(ctx, err)
		}
		if !ended {
			return errCut
		}
		tokens, usd := p.spent(all)
		emit(Event{Kind: End, Turn: anthropicTurn(all), Tokens: tokens, USD: usd})
		return nil
	})
}
