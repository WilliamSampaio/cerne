package main

import (
	"io"
	"os"
	"testing"
	"time"
)

// TestUseScreen follows the table of contracts/cli.md (spec 043).
func TestUseScreen(t *testing.T) {
	for _, c := range []struct {
		name    string
		args    []string
		in, out bool
		term    string
		want    bool
	}{
		{"terminal", nil, true, true, "xterm-256color", true},
		{"input not a terminal", nil, false, true, "xterm", false},
		{"output not a terminal", nil, true, false, "xterm", false},
		{"json", []string{"--json"}, true, true, "xterm", false},
		{"prompt", []string{"--prompt", "hi"}, true, true, "xterm", false},
		{"plain", []string{"--plain"}, true, true, "xterm", false},
		{"dumb", nil, true, true, "dumb", false},
		{"role", []string{"--role", "assistant"}, true, true, "", true},
	} {
		options, code := parseAgentOptions(c.args, io.Discard)
		if code != 0 {
			t.Fatalf("%s: parse %d", c.name, code)
		}
		if got := useScreen(options, c.in, c.out, c.term); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// TestInterruptActsAsCtrlC: the first cancels the operation, the second ends the command with 130.
func TestInterruptActsAsCtrlC(t *testing.T) {
	c := newSignalController(make(chan os.Signal, 2))
	defer c.Close()
	ctx := c.Operation()
	c.Interrupt(true)
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("the operation was not cancelled")
	}
	c.Interrupt(true)
	select {
	case <-c.Done():
	case <-time.After(time.Second):
		t.Fatal("the second interrupt did not end the command")
	}
	if c.ExitCode() != 130 {
		t.Fatal(c.ExitCode())
	}
}

// TestInterruptingTwoTurnsKeepsTheConversation: Esc never ends the command, and each work counts its own Ctrl-C.
func TestInterruptingTwoTurnsKeepsTheConversation(t *testing.T) {
	c := newSignalController(make(chan os.Signal, 2))
	defer c.Close()
	for _, exit := range []bool{false, false, true, true} {
		ctx := c.Operation()
		c.Interrupt(exit)
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
			t.Fatal("the operation was not cancelled")
		}
		if !exit {
			c.Interrupt(false) // an impatient second Esc
		}
	}
	if code := c.ExitCode(); code != 0 {
		t.Fatalf("the conversation closed: %d", code)
	}
}
