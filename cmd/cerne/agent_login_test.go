package main

import (
	"bytes"
	"context"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/localization"
	"strings"
	"testing"
)

func TestAgentLoginShowsAccountWithoutTokens(t *testing.T) {
	oldLogin, oldTerminal := agentLogin, setupInputIsTerminal
	defer func() { agentLogin = oldLogin; setupInputIsTerminal = oldTerminal }()
	setupInputIsTerminal = func() bool { return true }
	agentLogin = func(context.Context, string, func(string) error) (openai.Credential, error) {
		return openai.Credential{Email: "user@example.com", AccessToken: "secret-access", RefreshToken: "secret-refresh"}, nil
	}
	var stdout, stderr bytes.Buffer
	status := runAgent([]string{"login"}, &stdout, &stderr, localizer{language: localization.English}, t.TempDir())
	if status != 0 || !strings.Contains(stdout.String(), "user@example.com") || strings.Contains(stdout.String(), "secret") || strings.Contains(stderr.String(), "secret") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestAgentLoginWithoutTerminalIsUsageError(t *testing.T) {
	oldTerminal := setupInputIsTerminal
	defer func() { setupInputIsTerminal = oldTerminal }()
	setupInputIsTerminal = func() bool { return false }
	if status := runAgent([]string{"login"}, &bytes.Buffer{}, &bytes.Buffer{}, localizer{language: localization.English}, t.TempDir()); status != 2 {
		t.Fatal(status)
	}
}
