package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

// Session is one open conversation: it keeps the log, and its lock, from the first turn to Close.
type Session struct {
	Loop Loop // connection, model, limits and tool callbacks shared by every turn
	Log  *session.Log
}

// Turn runs one user message. History, instructions, tools and the turn number come from the log,
// so a resumed session and a live one behave the same.
func (s *Session) Turn(ctx context.Context, prompt string) (Result, string, error) {
	events, _, err := session.Read(s.Log.Path)
	if err != nil {
		return Result{}, "failed", err
	}
	projection := session.Project(events)
	loop := s.Loop
	loop.Log, loop.History, loop.Turn = s.Log, projection.Items, 1
	if projection.Instructions != "" {
		loop.Instructions = projection.Instructions
	}
	if len(projection.Tools) > 0 {
		loop.Tools = projection.Tools
	}
	for _, event := range events {
		if event.Type == "user_message" {
			loop.Turn++
		}
	}
	result, err := loop.Run(ctx, prompt)
	s.Loop.Skill = nil // the log has it now, also when the turn failed
	if err == nil {
		s.Loop.CompactNow = false // done once; a failed turn keeps the request for the next
	}
	outcome, code := "completed", ""
	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		outcome = "interrupted"
	case errors.Is(err, ErrMaxSteps):
		outcome = "max_steps"
	default:
		outcome, code = "failed", ErrorCode(err)
	}
	if appendErr := s.Log.Append("turn_finished", loop.Turn, map[string]any{"outcome": outcome, "steps": result.Steps, "error_code": code}); appendErr != nil {
		return result, "failed", fmt.Errorf("%w: %w", ErrSessionWrite, appendErr)
	}
	return result, outcome, err
}

func (s *Session) Close() error { return s.Log.Close() }

// ErrorCode names a failed turn for the log and the JSON result.
func ErrorCode(err error) string {
	switch {
	case conn.IsCategory(err, conn.UsageLimit):
		return "agent-usage-limit"
	case conn.IsCategory(err, conn.Unavailable):
		return "agent-service-unavailable"
	case conn.IsCategory(err, conn.Network):
		return "agent-network-error"
	case conn.IsCategory(err, conn.LoginRequired):
		return "agent-login-required"
	case conn.IsCategory(err, conn.NotEligible):
		return "agent-plan-not-eligible"
	case conn.IsCategory(err, conn.NotConnected):
		return "agent-not-connected"
	case conn.IsCategory(err, conn.Refused):
		return "agent-model-refused"
	case errors.Is(err, ErrSessionWrite):
		return "agent-session-write-failed"
	case errors.Is(err, ErrStreamInterrupted):
		return "agent-stream-interrupted"
	case errors.As(err, new(*rolemodels.NoModelError)):
		return "agent-role-without-model"
	default:
		return "agent-model-failed"
	}
}
