package llm

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
)

type openaiAPI struct{ client }

func (p openaiAPI) params(req Request, summary bool) responses.ResponseNewParams {
	out := responses.ResponseNewParams{
		Model: p.Model, Instructions: openai.String(req.System), MaxOutputTokens: openai.Int(req.MaxTokens),
		// Nothing stays at the provider, so the reasoning travels with the conversation.
		Store: openai.Bool(false), Include: []responses.ResponseIncludable{responses.ResponseIncludableReasoningEncryptedContent},
	}
	if req.Brief {
		out.Reasoning.Effort = shared.ReasoningEffortLow
	} else if summary {
		out.Reasoning.Summary = shared.ReasoningSummaryAuto
	}
	for _, t := range req.Tools {
		tool := responses.ToolParamOfFunction(t.Name, t.schema(), false)
		tool.OfFunction.Description = openai.String(t.Description)
		out.Tools = append(out.Tools, tool)
	}
	if req.Final && len(req.Tools) > 0 {
		out.ToolChoice.OfToolChoiceMode = openai.Opt(responses.ToolChoiceOptionsNone)
	}
	items := responses.ResponseInputParam{}
	for _, m := range req.Messages {
		if m.Turn != nil {
			if own, ok := m.Turn.raw.([]responses.ResponseInputItemUnionParam); ok {
				items = append(items, own...)
			} else {
				items = append(items, responses.ResponseInputItemParamOfMessage(m.Turn.Text, responses.EasyInputMessageRoleAssistant))
			}
			continue
		}
		for _, r := range m.Results {
			item := responses.ResponseInputItemParamOfFunctionCallOutput(r.Text)
			item.OfFunctionCallOutput.CallID = openai.String(r.ID)
			items = append(items, item)
		}
		if m.Text != "" {
			items = append(items, responses.ResponseInputItemParamOfMessage(m.Text, responses.EasyInputMessageRoleUser))
		}
	}
	out.Input.OfInputItemList = items
	return out
}

func openaiTurn(r responses.Response) *Turn {
	t := &Turn{Stop: StopEnd}
	var raw []responses.ResponseInputItemUnionParam
	var text strings.Builder
	for _, item := range r.Output {
		raw = append(raw, param.Override[responses.ResponseInputItemUnionParam](json.RawMessage(item.RawJSON())))
		switch item.Type {
		case "message":
			for _, c := range item.Content {
				text.WriteString(c.Text)
				if c.Refusal != "" {
					text.WriteString(c.Refusal)
				}
			}
		case "function_call":
			call := item.AsFunctionCall()
			t.Calls = append(t.Calls, Call{ID: call.CallID, Name: call.Name, Args: json.RawMessage(call.Arguments)})
			t.Stop = StopCalls
		}
	}
	t.Text, t.raw = text.String(), raw
	switch r.IncompleteDetails.Reason {
	case "max_output_tokens":
		t.Stop = StopLength
	case "content_filter":
		t.Stop = StopRefusal
	}
	return t
}

func (p openaiAPI) failure(ctx context.Context, err error) error {
	var bad *openai.Error
	if errors.As(err, &bad) && ctx.Err() == nil {
		return p.failed(err, bad.StatusCode, bad.Code+" "+bad.Type, bad.Message)
	}
	return broken(ctx, err)
}

func (p openaiAPI) Stream(ctx context.Context, req Request) iter.Seq2[Event, error] {
	return run(func(emit func(Event) bool) error {
		api := responses.NewResponseService(option.WithBaseURL(p.base+"/v1/"), option.WithAPIKey(p.Key), option.WithHTTPClient(p.http))
		err := p.stream(ctx, api, p.params(req, true), emit)
		// Summaries of the reasoning are only for organizations that have confirmed who they are.
		var bad *openai.Error
		if errors.As(err, &bad) && bad.StatusCode == 400 && (bad.Param == "reasoning.summary" || strings.Contains(bad.Message, "reasoning summar")) {
			err = p.stream(ctx, api, p.params(req, false), emit)
		}
		return err
	})
}

func (p openaiAPI) stream(ctx context.Context, api responses.ResponseService, req responses.ResponseNewParams, emit func(Event) bool) error {
	stream := api.NewStreaming(ctx, req)
	defer func() { _ = stream.Close() }()
	for stream.Next() {
		e := stream.Current()
		ok := true
		switch e.Type {
		case "response.output_text.delta", "response.refusal.delta":
			ok = emit(Event{Kind: Text, Text: e.Delta})
		case "response.reasoning_summary_text.delta":
			ok = emit(Event{Kind: Reasoning, Text: e.Delta})
		case "response.reasoning_summary_part.done":
			ok = emit(Event{Kind: Reasoning, Text: "\n\n"})
		case "error":
			return p.failed(errors.New(e.RawJSON()), 0, e.Code, e.Message)
		case "response.failed":
			return p.failed(errors.New(e.Response.Error.RawJSON()), 0, string(e.Response.Error.Code), e.Response.Error.Message)
		case "response.completed", "response.incomplete":
			u := e.Response.Usage
			in := u.InputTokensDetails
			tokens := Tokens{
				Input: u.InputTokens - in.CachedTokens - in.CacheWriteTokens, Cached: in.CachedTokens, Write: in.CacheWriteTokens, Output: u.OutputTokens,
			}
			emit(Event{Kind: End, Turn: openaiTurn(e.Response), Tokens: tokens, USD: cost(OpenAI, p.Model, tokens)})
			return nil
		}
		if !ok {
			return nil
		}
	}
	if err := stream.Err(); err != nil {
		return p.failure(ctx, err)
	}
	return errCut
}
