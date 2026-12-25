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
}
type ItemType string

const (
	UserText      ItemType = "user_text"
	AssistantText ItemType = "assistant_text"
	ToolCall      ItemType = "tool_call"
	ToolResult    ItemType = "tool_result"
)

type Item struct {
	Type      ItemType        `json:"type"`
	Text      string          `json:"text,omitempty"`
	CallID    string          `json:"call_id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	Output    string          `json:"output,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
}
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}
type Request struct {
	Model        string
	Instructions string
	Tools        []Tool
	Items        []Item
}
type EventType string

const (
	TextDelta    EventType = "text_delta"
	ToolCallDone EventType = "tool_call_done"
	Final        EventType = "final"
)

type Status string

const (
	Completed         Status = "completed"
	Incomplete        Status = "incomplete"
	Failed            Status = "failed"
	StreamInterrupted Status = "stream_interrupted"
)

type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}
type Event struct {
	Type      EventType
	Text      string
	CallID    string
	Name      string
	Arguments json.RawMessage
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
)

type Error struct {
	Category Category
	Code     string
	Cause    error
}

func (e *Error) Error() string {
	if e.Code != "" {
		return e.Code
	}
	return string(e.Category)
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
