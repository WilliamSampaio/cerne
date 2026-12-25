// Package fake provides a scripted model connection for deterministic tests.
package fake

import (
	"context"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"sync"
)

type Step struct {
	Check  func(conn.Request) error
	Events []conn.Event
	Err    error
}
type Connection struct {
	mu       sync.Mutex
	models   []conn.Model
	steps    []Step
	requests []conn.Request
}

func New(models []conn.Model, steps []Step) *Connection {
	return &Connection{models: models, steps: steps}
}
func (c *Connection) Models(context.Context) ([]conn.Model, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]conn.Model(nil), c.models...), nil
}
func (c *Connection) Stream(ctx context.Context, r conn.Request, emit func(conn.Event) error) error {
	c.mu.Lock()
	if len(c.steps) == 0 {
		c.mu.Unlock()
		return fmt.Errorf("fake: unexpected request")
	}
	step := c.steps[0]
	c.steps = c.steps[1:]
	c.requests = append(c.requests, r)
	c.mu.Unlock()
	if step.Check != nil {
		if err := step.Check(r); err != nil {
			return err
		}
	}
	for _, event := range step.Events {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := emit(event); err != nil {
			return err
		}
	}
	return step.Err
}
func (c *Connection) Requests() []conn.Request {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]conn.Request(nil), c.requests...)
}

// Func answers each request with a function, for agents that call the model in parallel.
type Func func(context.Context, conn.Request) ([]conn.Event, error)

func (f Func) Models(context.Context) ([]conn.Model, error) { return nil, nil }

func (f Func) Stream(ctx context.Context, r conn.Request, emit func(conn.Event) error) error {
	events, err := f(ctx, r)
	for _, event := range events {
		if err := emit(event); err != nil {
			return err
		}
	}
	return err
}
