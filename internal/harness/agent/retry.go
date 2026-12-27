package agent

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

// retryWaits is how long to wait before each new try of a request.
var retryWaits = [...]time.Duration{2 * time.Second, 8 * time.Second}

// stream sends a request again when the network or the service fails before any part of the answer arrived, so no
// text shows twice and no tool runs twice.
func (l Loop) stream(ctx context.Context, request conn.Request, emit func(conn.Event) error) error {
	for try := 0; ; try++ {
		started := false
		err := l.Connection.Stream(ctx, request, func(event conn.Event) error {
			started = true
			return emit(event)
		})
		if started || ctx.Err() != nil || try == len(retryWaits) || !transient(err) {
			return err
		}
		wait := retryWaits[try]
		if l.Log != nil {
			if logErr := l.Log.Append("request_retried", l.Turn, map[string]any{"error_code": ErrorCode(err), "try": try + 1, "wait_ms": wait.Milliseconds()}); logErr != nil {
				return fmt.Errorf("%w: %w", ErrSessionWrite, logErr)
			}
		}
		if l.Warn != nil {
			l.Warn(fmt.Sprintf("%v; trying again in %s (%d of %d)", err, wait, try+1, len(retryWaits)))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

func transient(err error) bool {
	var e *conn.Error
	return errors.As(err, &e) && !e.NoRetry && (e.Category == conn.Network || e.Category == conn.Unavailable)
}
