// Package conn defines the provider-neutral model interface used by the harness.
package conn

import (
	"context"
	"encoding/json"
	"errors"
)

type Model struct {
	Slug          string `json:"slug"`
	ContextWindow int    `json:"context_window,omitempty"`
	// Efforts are the effort levels the model is known to take: some of low, medium and high; empty when unknown.
	Efforts []string `json:"efforts,omitempty"`
}
type ItemType string

const (
	UserText      ItemType = "user_text"
	AssistantText ItemType = "assistant_text"
	ToolCall      ItemType = "tool_call"
	ToolResult    ItemType = "tool_result"
	// Reasoning is opaque model state only the connection that made it reads back (spec 040).
	Reasoning ItemType = "reasoning"
)

type Item struct {
	Type      ItemType        `json:"type"`
	Text      string          `json:"text,omitempty"`
	CallID    string          `json:"call_id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	Output    string          `json:"output,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	Raw       json.RawMessage `json:"raw,omitempty"`
}
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}
type Request struct {
	Model        string
	Effort       string // low, medium or high; empty sends none, and the provider's default applies
	Instructions string
	Tools        []Tool
	Items        []Item
}
type EventType string

const (
	TextDelta    EventType = "text_delta"
	ToolCallDone EventType = "tool_call_done"
	// ReasoningDone carries a Reasoning item's Raw: the whole response as the provider sent it.
	ReasoningDone EventType = "reasoning_done"
	Final         EventType = "final"
)

type Status string

const (
	Completed         Status = "completed"
	Incomplete        Status = "incomplete"
	Failed            Status = "failed"
	StreamInterrupted Status = "stream_interrupted"
)

type Usage struct {
	InputTokens      int  `json:"input_tokens"`
	OutputTokens     int  `json:"output_tokens"`
	CacheReadTokens  int  `json:"cache_read_input_tokens,omitempty"`
	CacheWriteTokens int  `json:"cache_creation_input_tokens,omitempty"`
	Unknown          bool `json:"-"` // the provider did not report usage; JSON shows usage_known: false
}

func (u Usage) MarshalJSON() ([]byte, error) {
	type plain Usage
	value := struct {
		plain
		Known *bool `json:"usage_known,omitempty"`
	}{plain: plain(u)}
	if u.Unknown {
		value.Known = new(bool)
	}
	return json.Marshal(value)
}

func (u *Usage) Add(o Usage) {
	u.InputTokens += o.InputTokens
	u.OutputTokens += o.OutputTokens
	u.CacheReadTokens += o.CacheReadTokens
	u.CacheWriteTokens += o.CacheWriteTokens
	u.Unknown = u.Unknown || o.Unknown
}

type Event struct {
	Type      EventType
	Text      string
	CallID    string
	Name      string
	Arguments json.RawMessage
	Raw       json.RawMessage
	Status    Status
	Usage     Usage
	ErrorCode string
}
type Category string

const (
	NotConnected  Category = "not_connected"
	LoginRequired Category = "login_required"
	NotEligible   Category = "not_eligible"
	UsageLimit    Category = "usage_limit"
	Unavailable   Category = "unavailable"
	BadRequest    Category = "bad_request"
	Network       Category = "network"
	Refused       Category = "refused"
)

type Error struct {
	Category Category
	Code     string
	Provider string // set by Router; empty for ChatGPT before spec 040
	Cause    error
	NoRetry  bool // sending the same request again would fail, and cost, the same
}

func (e *Error) Error() string {
	text := e.Code
	if text == "" {
		text = string(e.Category)
	}
	if e.Cause != nil {
		text += ": " + e.Cause.Error() // the provider's reason; connections keep keys out of it
	}
	return text
}
func (e *Error) Unwrap() error { return e.Cause }
func IsCategory(err error, category Category) bool {
	var e *Error
	return errors.As(err, &e) && e.Category == category
}

type Connection interface {
	Models(context.Context) ([]Model, error)
	Stream(context.Context, Request, func(Event) error) error
}
