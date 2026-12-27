package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

func TestRequestIsSentAgainOnlyWhenItIsSafe(t *testing.T) {
	network := &conn.Error{Category: conn.Network}
	unavailable := &conn.Error{Category: conn.Unavailable}
	text := conn.Event{Type: conn.TextDelta, Text: "hi"}
	answer := fake.Step{Events: []conn.Event{text, {Type: conn.Final, Status: conn.Completed}}}
	for name, test := range map[string]struct {
		steps    []fake.Step
		requests int
		ok       bool
		wait     time.Duration
	}{
		"recovers on the third try": {[]fake.Step{{Err: network}, {Err: unavailable}, answer}, 3, true, 10 * time.Second},
		"gives up after two more":   {[]fake.Step{{Err: network}, {Err: network}, {Err: network}, answer}, 3, false, 10 * time.Second},
		"part of the answer came":   {[]fake.Step{{Events: []conn.Event{text}, Err: network}, answer}, 1, false, 0},
		"usage limit":               {[]fake.Step{{Err: &conn.Error{Category: conn.UsageLimit}}, answer}, 1, false, 0},
		"login":                     {[]fake.Step{{Err: &conn.Error{Category: conn.LoginRequired}}, answer}, 1, false, 0},
		"answer cut by its length":  {[]fake.Step{{Err: &conn.Error{Category: conn.Network, NoRetry: true}}, answer}, 1, false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				model := fake.New(nil, test.steps)
				warned, start := 0, time.Now()
				result, err := Loop{Connection: model, Model: "test", Warn: func(string) { warned++ }}.Run(t.Context(), "hello")
				if (err == nil) != test.ok || len(model.Requests()) != test.requests || warned != test.requests-1 || time.Since(start) != test.wait {
					t.Fatalf("err=%v requests=%d warned=%d waited=%s", err, len(model.Requests()), warned, time.Since(start))
				}
				if test.ok && result.Text != "hi" {
					t.Fatalf("text %q", result.Text)
				}
			})
		})
	}
}

func TestInterruptStopsTheWaitForANewTry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		model := fake.New(nil, []fake.Step{{Err: &conn.Error{Category: conn.Network}}})
		start := time.Now()
		_, err := Loop{Connection: model, Model: "test", Warn: func(string) { cancel() }}.Run(ctx, "hello")
		if !errors.Is(err, context.Canceled) || time.Since(start) != 0 {
			t.Fatalf("err=%v waited=%s", err, time.Since(start))
		}
	})
}

// TestARetryIsInTheLog: the log tells why an answer took longer, and the conversation it rebuilds does not change.
func TestARetryIsInTheLog(t *testing.T) {
	log, err := session.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	old := retryWaits
	retryWaits = [...]time.Duration{time.Millisecond, time.Millisecond}
	defer func() { retryWaits = old }()
	model := fake.New(nil, []fake.Step{{Err: &conn.Error{Category: conn.Network}}, {Events: []conn.Event{{Type: conn.TextDelta, Text: "hi"}, {Type: conn.Final, Status: conn.Completed}}}})
	if _, err := (Loop{Connection: model, Model: "test", Log: log, Turn: 1}).Run(t.Context(), "hello"); err != nil {
		t.Fatal(err)
	}
	events, _, err := session.Read(log.Path)
	if err != nil {
		t.Fatal(err)
	}
	retried := 0
	for _, event := range events {
		if event.Type == "request_retried" {
			retried++
			if !strings.Contains(string(event.Data), `"error_code":"agent-network-error"`) {
				t.Fatalf("data=%s", event.Data)
			}
		}
	}
	if items := session.Project(events).Items; retried != 1 || len(items) != 2 {
		t.Fatalf("retried=%d items=%+v", retried, items)
	}
}
