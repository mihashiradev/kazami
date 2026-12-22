package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"

	"google.golang.org/genai"
)

type googleAPI struct{ client }

func (p googleAPI) config(req Request) *genai.GenerateContentConfig {
	out := &genai.GenerateContentConfig{
		SystemInstruction: &genai.Content{Parts: []*genai.Part{{Text: req.System}}},
		MaxOutputTokens:   int32(min(req.MaxTokens, 1<<20)), //nolint:gosec // it is limited
		ThinkingConfig:    &genai.ThinkingConfig{IncludeThoughts: !req.Brief},
	}
	if req.Brief {
		out.ThinkingConfig.ThinkingLevel = genai.ThinkingLevelLow
	}
	var list []*genai.FunctionDeclaration
	for _, t := range req.Tools {
		list = append(list, &genai.FunctionDeclaration{Name: t.Name, Description: t.Description, ParametersJsonSchema: t.schema()})
	}
	if len(list) > 0 {
		out.Tools = []*genai.Tool{{FunctionDeclarations: list}}
		if req.Final {
			out.ToolConfig = &genai.ToolConfig{FunctionCallingConfig: &genai.FunctionCallingConfig{Mode: genai.FunctionCallingConfigModeNone}}
		}
	}
	return out
}

func googleContents(messages []Message) (out []*genai.Content) {
	for _, m := range messages {
		if m.Turn != nil {
			own, ok := m.Turn.raw.(*genai.Content)
			if !ok {
				own = &genai.Content{Role: genai.RoleModel, Parts: []*genai.Part{{Text: m.Turn.Text}}}
			}
			out = append(out, own)
			continue
		}
		c := &genai.Content{Role: genai.RoleUser}
		for _, r := range m.Results {
			key := "output"
			if r.Error {
				key = "error"
			}
			c.Parts = append(c.Parts, &genai.Part{FunctionResponse: &genai.FunctionResponse{ID: r.ID, Name: r.Name, Response: map[string]any{key: r.Text}}})
		}
		if m.Text != "" {
			c.Parts = append(c.Parts, &genai.Part{Text: m.Text})
		}
		out = append(out, c)
	}
	return out
}

// join adds a part to a turn. Pieces of one text become one part; a signature closes it.
func join(c *genai.Content, part *genai.Part) {
	if n := len(c.Parts); n > 0 && part.Text != "" {
		last := c.Parts[n-1]
		if last.Text != "" && last.Thought == part.Thought && last.ThoughtSignature == nil {
			last.Text += part.Text
			last.ThoughtSignature = part.ThoughtSignature
			return
		}
	}
	own := *part
	c.Parts = append(c.Parts, &own)
}

// declined are the reasons to stop that mean that the provider did not like the conversation.
var declined = []genai.FinishReason{
	genai.FinishReasonSafety, genai.FinishReasonRecitation, genai.FinishReasonBlocklist, genai.FinishReasonProhibitedContent, genai.FinishReasonSPII,
}

func googleTurn(c *genai.Content, reason genai.FinishReason) *Turn {
	t := &Turn{Stop: StopEnd, raw: c}
	var text strings.Builder
	for i, part := range c.Parts {
		if part.Text != "" && !part.Thought {
			text.WriteString(part.Text)
		}
		if f := part.FunctionCall; f != nil {
			args, _ := json.Marshal(f.Args) // it came from JSON
			if f.Args == nil {
				args = []byte("{}")
			}
			id := f.ID
			if id == "" {
				id = fmt.Sprintf("call_%d", i+1)
			}
			t.Calls = append(t.Calls, Call{ID: id, Name: f.Name, Args: args})
		}
	}
	t.Text = text.String()
	switch {
	case slices.Contains(declined, reason):
		t.Stop = StopRefusal
	case reason == genai.FinishReasonMaxTokens:
		t.Stop = StopLength
	case len(t.Calls) > 0:
		t.Stop = StopCalls
	}
	return t
}

func (p googleAPI) Stream(ctx context.Context, req Request) iter.Seq2[Event, error] {
	return run(func(emit func(Event) bool) error {
		attempts := int32(3)
		api, err := genai.NewClient(ctx, &genai.ClientConfig{
			APIKey: p.Key, Backend: genai.BackendGeminiAPI, HTTPClient: p.http,
			HTTPOptions: genai.HTTPOptions{BaseURL: p.base, APIVersion: "v1beta", RetryOptions: &genai.HTTPRetryOptions{Attempts: &attempts}},
		})
		if err != nil {
			return &Error{Msg: errCut.Msg, Err: err}
		}
		all := &genai.Content{Role: genai.RoleModel}
		var reason genai.FinishReason
		var tokens Tokens
		for e, err := range api.Models.GenerateContentStream(ctx, p.Model, googleContents(req.Messages), p.config(req)) {
			if err != nil {
				var bad genai.APIError
				if errors.As(err, &bad) && ctx.Err() == nil {
					return p.failed(err, bad.Code, bad.Status, bad.Message)
				}
				return broken(ctx, err)
			}
			if u := e.UsageMetadata; u != nil { // the last one is about the whole turn
				tokens = Tokens{
					Input: int64(u.PromptTokenCount - u.CachedContentTokenCount), Cached: int64(u.CachedContentTokenCount),
					Output: int64(u.CandidatesTokenCount + u.ThoughtsTokenCount),
				}
			}
			if e.PromptFeedback != nil && e.PromptFeedback.BlockReason != "" {
				reason = genai.FinishReasonProhibitedContent
			}
			if len(e.Candidates) == 0 {
				continue
			}
			c := e.Candidates[0]
			if c.FinishReason != "" {
				reason = c.FinishReason
			}
			if c.Content == nil {
				continue
			}
			for _, part := range c.Content.Parts {
				join(all, part)
				kind := Text
				if part.Thought {
					kind = Reasoning
				}
				if part.Text != "" && !emit(Event{Kind: kind, Text: part.Text}) {
					return nil
				}
			}
		}
		if reason == "" {
			return errCut
		}
		emit(Event{Kind: End, Turn: googleTurn(all, reason), Tokens: tokens, USD: cost(Google, p.Model, tokens)})
		return nil
	})
}
