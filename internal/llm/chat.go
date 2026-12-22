package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

// chatAPI is for one's own servers: Ollama, vLLM, LM Studio and others know only the older API
// of OpenAI, each in its own way.
type chatAPI struct{ client }

func (p chatAPI) params(req Request) openai.ChatCompletionNewParams {
	out := openai.ChatCompletionNewParams{
		Model: p.Model, MaxTokens: openai.Int(req.MaxTokens), StreamOptions: openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)},
		Messages: []openai.ChatCompletionMessageParamUnion{openai.SystemMessage(req.System)},
	}
	if !req.Final { // not every server knows how to forbid tools
		for _, t := range req.Tools {
			out.Tools = append(out.Tools, openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
				Name: t.Name, Description: openai.String(t.Description), Parameters: t.schema(),
			}))
		}
	}
	for _, m := range req.Messages {
		if m.Turn != nil {
			said := openai.ChatCompletionAssistantMessageParam{}
			if m.Turn.Text != "" {
				said.Content.OfString = openai.String(m.Turn.Text)
			}
			for _, c := range m.Turn.Calls {
				said.ToolCalls = append(said.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
					ID: c.ID, Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: c.Name, Arguments: string(c.Args)},
				}})
			}
			out.Messages = append(out.Messages, openai.ChatCompletionMessageParamUnion{OfAssistant: &said})
			continue
		}
		for _, r := range m.Results {
			out.Messages = append(out.Messages, openai.ToolMessage(r.Text, r.ID))
		}
		if m.Text != "" {
			out.Messages = append(out.Messages, openai.UserMessage(m.Text))
		}
	}
	return out
}

// calls puts the pieces of calls together. Some servers give all calls the same index, some give
// them no id.
type calls struct {
	list []Call
	args []string
	at   map[int64]int
}

func (c *calls) add(d openai.ChatCompletionChunkChoiceDeltaToolCall) {
	i, ok := c.at[d.Index]
	if !ok || d.ID != "" && c.list[i].ID != "" && d.ID != c.list[i].ID {
		i = len(c.list)
		c.list, c.args = append(c.list, Call{}), append(c.args, "")
		c.at[d.Index] = i
	}
	if d.ID != "" {
		c.list[i].ID = d.ID
	}
	c.list[i].Name += d.Function.Name
	c.args[i] += d.Function.Arguments
}

func (c *calls) done() []Call {
	for i := range c.list {
		if c.list[i].ID == "" {
			c.list[i].ID = fmt.Sprintf("call_%d", i+1)
		}
		if c.list[i].Args = json.RawMessage(c.args[i]); len(c.list[i].Args) == 0 {
			c.list[i].Args = json.RawMessage("{}")
		}
	}
	return c.list
}

// thoughts reads the reasoning, which is not a part of the API of OpenAI.
func thoughts(d openai.ChatCompletionChunkChoiceDelta) string {
	for _, name := range []string{"reasoning", "reasoning_content"} {
		var text string
		if f, ok := d.JSON.ExtraFields[name]; ok && json.Unmarshal([]byte(f.Raw()), &text) == nil && text != "" {
			return text
		}
	}
	return ""
}

func (p chatAPI) Stream(ctx context.Context, req Request) iter.Seq2[Event, error] {
	return run(func(emit func(Event) bool) error {
		opts := []option.RequestOption{option.WithBaseURL(p.base + "/v1/"), option.WithHTTPClient(p.http)}
		if p.Key != "" {
			opts = append(opts, option.WithAPIKey(p.Key))
		}
		api := openai.NewChatCompletionService(opts...)
		stream := api.NewStreaming(ctx, p.params(req))
		defer func() { _ = stream.Close() }()
		var text strings.Builder
		found := calls{at: map[int64]int{}}
		turn, tokens, reason := &Turn{Stop: StopEnd}, Tokens{}, ""
		for stream.Next() {
			e := stream.Current()
			if e.Usage.PromptTokens > 0 {
				cached := e.Usage.PromptTokensDetails.CachedTokens
				tokens = Tokens{Input: e.Usage.PromptTokens - cached, Cached: cached, Output: e.Usage.CompletionTokens}
			}
			if len(e.Choices) == 0 {
				continue
			}
			c := e.Choices[0]
			if c.FinishReason != "" {
				reason = c.FinishReason
			}
			for _, call := range c.Delta.ToolCalls {
				found.add(call)
			}
			ok := true
			if s := thoughts(c.Delta); s != "" {
				ok = emit(Event{Kind: Reasoning, Text: s})
			}
			if ok && c.Delta.Content != "" {
				text.WriteString(c.Delta.Content)
				ok = emit(Event{Kind: Text, Text: c.Delta.Content})
			}
			if !ok {
				return nil
			}
		}
		if err := stream.Err(); err != nil {
			var bad *openai.Error
			if errors.As(err, &bad) && ctx.Err() == nil {
				return p.failed(err, bad.StatusCode, bad.Code+" "+bad.Type, bad.Message)
			}
			return broken(ctx, err)
		}
		if reason == "" {
			return errCut
		}
		turn.Text, turn.Calls = text.String(), found.done()
		switch {
		case len(turn.Calls) > 0:
			turn.Stop = StopCalls
		case reason == "length":
			turn.Stop = StopLength
		case reason == "content_filter":
			turn.Stop = StopRefusal
		}
		emit(Event{Kind: End, Turn: turn, Tokens: tokens})
		return nil
	})
}
