package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestAgentInteractiveExitAndEOF(t *testing.T) {
	oldInput, oldTerminal := setupInput, setupInputIsTerminal
	defer func() { setupInput, setupInputIsTerminal = oldInput, oldTerminal }()
	setupInputIsTerminal = func() bool { return true }
	setupInput = func() io.Reader { return strings.NewReader("/exit\n") }
	if status := runAgent(nil, &bytes.Buffer{}, &bytes.Buffer{}, localizer{}, t.TempDir()); status != 0 {
		t.Fatal(status)
	}
}
