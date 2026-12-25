package agent

import "context"

// Scheduler limits how many agents of a session work at once (FR-012). An agent holds a slot while it works and
// gives it back while it waits for its own subagents, so a chain of delegations never waits on itself.
type Scheduler struct{ slots chan struct{} }

func NewScheduler(limit int) *Scheduler { return &Scheduler{slots: make(chan struct{}, max(limit, 1))} }

// Acquire waits for a slot until ctx ends.
func (s *Scheduler) Acquire(ctx context.Context) error {
	if s == nil {
		return nil
	}
	select {
	case s.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Scheduler) Release() {
	if s != nil {
		<-s.slots
	}
}
