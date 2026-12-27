// Package anthropic is the connection to the Anthropic Messages API through the official Go SDK (spec 040).
package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

const maxTokens = 32000

type capability struct{ adaptive, effort bool }

type Client struct {
	client sdk.Client
	mu     sync.Mutex
	caps   map[string]capability
}

// New opens a client with the key; an empty key lets the SDK find its own credentials
// (ANTHROPIC_API_KEY, ANTHROPIC_AUTH_TOKEN, the ant CLI profile).
func New(key string, opts ...option.RequestOption) *Client {
	if key != "" {
		opts = append([]option.RequestOption{option.WithAPIKey(key)}, opts...)
	}
	return &Client{client: sdk.NewClient(opts...), caps: map[string]capability{}}
}

func (c *Client) remember(id string, m sdk.ModelInfo) capability {
	known := capability{adaptive: m.Capabilities.Thinking.Types.Adaptive.Supported, effort: m.Capabilities.Effort.Supported}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.caps[id] = known
	return known
}

func (c *Client) Models(ctx context.Context) ([]conn.Model, error) {
	var models []conn.Model
	pager := c.client.Models.ListAutoPaging(ctx, sdk.ModelListParams{})
	for pager.Next() {
		m := pager.Current()
		c.remember(m.ID, m)
		models = append(models, conn.Model{Slug: m.ID, ContextWindow: int(m.MaxInputTokens)})
	}
	if err := pager.Err(); err != nil {
		return nil, classify(err)
	}
	return models, nil
}

func (c *Client) capability(ctx context.Context, model string) capability {
	c.mu.Lock()
	known, ok := c.caps[model]
	c.mu.Unlock()
	if ok {
		return known
	}
	info, err := c.client.Models.Get(ctx, model, sdk.ModelGetParams{})
	if err != nil {
		return capability{} // unknown: send neither, the model's defaults apply
	}
	return c.remember(model, *info)
}

var efforts = map[string]sdk.OutputConfigEffort{"small": sdk.OutputConfigEffortLow, "default": sdk.OutputConfigEffortMedium, "large": sdk.OutputConfigEffortHigh}

// messages groups the items: model items of one response form one assistant message, results and user text one user message.
// A reasoning item holds the whole assistant message as the API returned it, and replaces the text and calls rebuilt from items.
func messages(items []conn.Item) []sdk.MessageParam {
	var out []sdk.MessageParam
	var role string
	var blocks []sdk.ContentBlockParamUnion
	var raw json.RawMessage
	flush := func() {
		switch {
		case raw != nil:
			out = append(out, param.Override[sdk.MessageParam](raw))
		case len(blocks) > 0 && role == "assistant" && len(out) == 0:
			// A compaction summary opens the history; the API wants a user turn first.
			out = append(out, sdk.NewUserMessage(blocks...))
		case len(blocks) > 0 && role == "assistant":
			out = append(out, sdk.NewAssistantMessage(blocks...))
		case len(blocks) > 0:
			out = append(out, sdk.NewUserMessage(blocks...))
		}
		blocks, raw = nil, nil
	}
	for _, item := range items {
		next := "user"
		if item.Type == conn.AssistantText || item.Type == conn.ToolCall || item.Type == conn.Reasoning {
			next = "assistant"
		}
		if next != role {
			flush()
			role = next
		}
		switch item.Type {
		case conn.UserText, conn.AssistantText:
			if item.Text != "" {
				blocks = append(blocks, sdk.NewTextBlock(item.Text))
			}
		case conn.ToolCall:
			input := item.Arguments
			if !json.Valid(input) || len(input) == 0 || input[0] != '{' {
				input = json.RawMessage(`{}`)
			}
			blocks = append(blocks, sdk.NewToolUseBlock(item.CallID, input, item.Name))
		case conn.ToolResult:
			blocks = append(blocks, sdk.NewToolResultBlock(item.CallID, item.Output, item.IsError))
		case conn.Reasoning:
			if len(item.Raw) > 0 && item.Raw[0] == '{' { // a list is ChatGPT's, from before /model
				raw = item.Raw
			}
		}
	}
	flush()
	return out
}

func (c *Client) Stream(ctx context.Context, r conn.Request, emit func(conn.Event) error) error {
	params := sdk.MessageNewParams{
		Model:        sdk.Model(r.Model),
		MaxTokens:    maxTokens,
		Messages:     messages(r.Items),
		CacheControl: sdk.NewCacheControlEphemeralParam(),
	}
	if r.Instructions != "" {
		params.System = []sdk.TextBlockParam{{Text: r.Instructions}}
	}
	for _, tool := range r.Tools {
		params.Tools = append(params.Tools, sdk.ToolUnionParam{OfTool: &sdk.ToolParam{
			Name:        tool.Name,
			Description: sdk.String(tool.Description),
			InputSchema: param.Override[sdk.ToolInputSchemaParam](tool.Schema),
		}})
	}
	caps := c.capability(ctx, r.Model)
	if caps.adaptive {
		params.Thinking = sdk.ThinkingConfigParamUnion{OfAdaptive: &sdk.ThinkingConfigAdaptiveParam{}}
	}
	if effort, ok := efforts[r.Class]; ok && caps.effort {
		params.OutputConfig = sdk.OutputConfigParam{Effort: effort}
	} else if caps.effort {
		params.OutputConfig = sdk.OutputConfigParam{Effort: sdk.OutputConfigEffortMedium}
	}
	stream := c.client.Messages.NewStreaming(ctx, params)
	defer stream.Close()
	message := sdk.Message{}
	for stream.Next() {
		event := stream.Current()
		if err := message.Accumulate(event); err != nil {
			return &conn.Error{Category: conn.Network, Cause: err}
		}
		if delta, ok := event.AsAny().(sdk.ContentBlockDeltaEvent); ok {
			if text, ok := delta.Delta.AsAny().(sdk.TextDelta); ok && text.Text != "" {
				if err := emit(conn.Event{Type: conn.TextDelta, Text: text.Text}); err != nil {
					return err
				}
			}
		}
	}
	if err := stream.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return classify(err)
	}
	var calls []sdk.ToolUseBlock
	for _, block := range message.Content {
		if call, ok := block.AsAny().(sdk.ToolUseBlock); ok {
			calls = append(calls, call)
		}
	}
	status := conn.Completed
	switch message.StopReason {
	case sdk.StopReasonRefusal:
		return &conn.Error{Category: conn.Refused, Code: "agent-model-refused", Cause: fmt.Errorf("the model declined the request (%s)", message.StopDetails.Category)}
	case sdk.StopReasonMaxTokens:
		if len(calls) > 0 {
			return &conn.Error{Category: conn.Network, Cause: errors.New("response cut")}
		}
		status = conn.Incomplete
	}
	assistant, err := json.Marshal(message.ToParam())
	if err != nil {
		return err
	}
	if err := emit(conn.Event{Type: conn.ReasoningDone, Raw: assistant}); err != nil {
		return err
	}
	for _, call := range calls {
		if err := emit(conn.Event{Type: conn.ToolCallDone, CallID: call.ID, Name: call.Name, Arguments: call.Input}); err != nil {
			return err
		}
	}
	u := message.Usage
	return emit(conn.Event{Type: conn.Final, Status: status, Usage: conn.Usage{
		InputTokens:      int(u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens),
		OutputTokens:     int(u.OutputTokens),
		CacheReadTokens:  int(u.CacheReadInputTokens),
		CacheWriteTokens: int(u.CacheCreationInputTokens),
	}})
}

func classify(err error) error {
	var apiErr *sdk.Error
	if !errors.As(err, &apiErr) {
		return &conn.Error{Category: conn.Network, Cause: err}
	}
	category := conn.BadRequest
	switch {
	case apiErr.StatusCode == 401 || apiErr.StatusCode == 403 || apiErr.Type() == "authentication_error" || apiErr.Type() == "permission_error":
		category = conn.LoginRequired
	case apiErr.StatusCode == 429 || apiErr.Type() == "rate_limit_error":
		category = conn.UsageLimit
	case apiErr.StatusCode >= 500 || apiErr.Type() == "overloaded_error" || apiErr.Type() == "api_error":
		category = conn.Unavailable
	}
	message := apiErr.Message
	if len(message) > 300 {
		message = message[:300]
	}
	return &conn.Error{Category: category, Cause: fmt.Errorf("anthropic status %d %s", apiErr.StatusCode, message)}
}
