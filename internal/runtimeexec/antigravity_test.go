package runtimeexec

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestAntigravityArguments(t *testing.T) {
	reference := filepath.Join(t.TempDir(), "a,b.md")
	for _, test := range []struct {
		name        string
		request     Request
		allow, deny []string
	}{
		{"read", Request{}, []string{}, []string{"mcp(*)", "unsandboxed(*)", "write_file(*)", "command(*)"}},
		{"read references", Request{References: []string{reference, "/bad(path", "/bad\npath", "relative"}}, []string{"read_file(" + reference + ")"}, []string{"mcp(*)", "unsandboxed(*)", "write_file(*)", "command(*)"}},
		{"read options", Request{Model: "m", Effort: "max", References: []string{reference}}, []string{"read_file(" + reference + ")"}, []string{"mcp(*)", "unsandboxed(*)", "write_file(*)", "command(*)"}},
		{"write defaults", Request{Write: true}, []string{}, nil},
		{"write", Request{Write: true, Model: "m", Effort: "high", References: []string{reference}}, []string{"read_file(" + reference + ")"}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := antigravity.arguments(test.request)
			if len(args) < 6 || !slices.Equal(args[:5], []string{"--input-format", "stream-json", "--output-format", "stream-json", "--disable-slash-commands"}) || args[5] != "--settings" {
				t.Fatalf("arguments = %v", args)
			}
			wantTail := []string{}
			if test.request.Model != "" {
				wantTail = append(wantTail, "--model", test.request.Model)
			}
			if test.request.Effort != "" {
				wantTail = append(wantTail, "--effort", test.request.Effort)
			}
			if !slices.Equal(args[7:], wantTail) {
				t.Errorf("tail = %v", args[7:])
			}
			var settings struct {
				AgentMode             string `json:"agentMode"`
				ToolPermission        string `json:"toolPermission"`
				EnableTerminalSandbox bool   `json:"enableTerminalSandbox"`
				Permissions           struct {
					Allow []string `json:"allow"`
					Deny  []string `json:"deny"`
				} `json:"permissions"`
			}
			if err := json.Unmarshal([]byte(args[6]), &settings); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(settings.Permissions.Allow, test.allow) {
				t.Errorf("allow = %v", settings.Permissions.Allow)
			}
			if test.request.Write {
				want := []string{"mcp(*)", "unsandboxed(*)"}
				for _, verb := range claudeDeniedGit {
					if verb != "-*" {
						want = append(want, "command(git "+verb+")")
					}
				}
				if settings.AgentMode != "accept-edits" || settings.ToolPermission != "proceed-in-sandbox" || !settings.EnableTerminalSandbox || !reflect.DeepEqual(settings.Permissions.Deny, want) {
					t.Errorf("settings = %+v", settings)
				}
			} else if settings.AgentMode != "" || settings.ToolPermission != "request-review" || settings.EnableTerminalSandbox || !reflect.DeepEqual(settings.Permissions.Deny, test.deny) {
				t.Errorf("settings = %+v", settings)
			}
			for _, flag := range []string{"--dangerously-skip-permissions", "--add-dir", "--mode", "auto", "plan"} {
				if slices.Contains(args, flag) {
					t.Errorf("forbidden %s", flag)
				}
			}
		})
	}
}

func TestAntigravityTaskAndAvailability(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if Available("antigravity", nil) || Available("gemini", nil) {
		t.Fatal("unexpected available runtime")
	}
	installFake(t, "antigravity", "echo")
	if !Available("antigravity", nil) || Available("gemini", nil) {
		t.Fatal("agy lookup")
	}
	task := "aspas \"x\"\nacentos: ação"
	got := runEcho(t, "antigravity", nil, Request{Repository: t.TempDir(), Task: task})
	var event struct {
		Event   string `json:"event"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if !strings.HasSuffix(got.Task, "\n") || json.Unmarshal([]byte(got.Task), &event) != nil || event.Event != "user" || event.Message.Content != task {
		t.Fatalf("stdin = %q", got.Task)
	}
}

func TestAntigravityResults(t *testing.T) {
	for _, status := range []string{"ERROR", "CANCELED", "INTERRUPTED", "INVALID", "WAITING", "RUNNING"} {
		output, err := antigravity.parse([]byte(`{"event":"result","result":{"status":"` + status + `","error":"bad"}}`))
		if output != "bad" || err == nil || !strings.Contains(err.Error(), status) || !strings.Contains(err.Error(), "bad") {
			t.Errorf("%s: %q, %v", status, output, err)
		}
	}
	for _, input := range []string{"", "not json"} {
		if _, err := antigravity.parse([]byte(input)); !errors.Is(err, ErrNoResult) {
			t.Errorf("%q: %v", input, err)
		}
	}
	if output, err := antigravity.parse([]byte(`{"event":"result","result":{"status":"SUCCESS","response":"ok"}}`)); err != nil || output != "ok" {
		t.Errorf("%q, %v", output, err)
	}
	if output, err := antigravity.parse([]byte(`{"event":"result","result":{"status":"SUCCESS","response":"","denied_actions":[{"action":"read_file","display_name":"ReadFile"},{"action":"read_file"},{"action":"command"}]}}`)); output != "" || err == nil || err.Error() != "antigravity: action denied: read_file, command" {
		t.Errorf("denied actions: %q, %v", output, err)
	}
	if output, err := antigravity.parse([]byte(`{"event":"result","result":{"status":"SUCCESS","response":"ok","denied_actions":[{"action":"read_file"}]}}`)); output != "ok" || err != nil {
		t.Errorf("completed with denied action: %q, %v", output, err)
	}
	if output, err := antigravity.parse([]byte(`{"event":"result","result":{"status":"SUCCESS","error":"bad"}}`)); output != "bad" || err == nil {
		t.Errorf("%q, %v", output, err)
	}
	long := strings.Repeat("é", 4000)
	if _, err := antigravity.parse([]byte(`{"event":"result","result":{"status":"ERROR","error":"` + long + `"}}`)); err == nil || len([]rune(err.Error())) > maxDiagnostic {
		t.Errorf("diagnostic = %v", err)
	}
}

func TestAntigravityLateAndLastResult(t *testing.T) {
	var buffer resultLineBuffer
	buffer.Write([]byte("not json\n"))
	buffer.Write([]byte(`{"event":"step_update","data":"` + strings.Repeat("x", maxOutput) + `"}` + "\n"))
	buffer.Write([]byte(`{"event":"result","result":{"status":"SUCCESS","response":"first"}}` + "\n"))
	buffer.Write([]byte(`{"event":"result","result":{"status":"SUCCESS","response":"last"}}`))
	buffer.finish()
	if output, err := antigravity.parse(buffer.data); err != nil || output != "last" {
		t.Errorf("%q, %v", output, err)
	}
	var missing resultLineBuffer
	missing.Write([]byte("bad\n{\"event\":\"result\""))
	missing.finish()
	if _, err := antigravity.parse(missing.data); !errors.Is(err, ErrNoResult) {
		t.Errorf("missing: %v", err)
	}
}

func TestAntigravityRunUsesLateResult(t *testing.T) {
	installFake(t, "antigravity", "antigravity-large")
	result, err := Run(context.Background(), "antigravity", nil, Request{Repository: t.TempDir(), Task: "x"})
	if err != nil || result.Output != "late" {
		t.Fatalf("result = %+v, %v", result, err)
	}
}
