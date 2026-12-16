package runtimeexec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestModelsParsers(t *testing.T) {
	for _, test := range []struct {
		name  string
		parse func([]byte) ([]Model, error)
		data  string
		want  []Model
	}{
		{"codex", parseCodexModels, `{"models":[{"slug":"gpt-6-sol","display_name":"GPT-6-Sol","visibility":"list"},{"slug":"hidden","visibility":"hide"},{"slug":"new","visibility":"future"}]}`, []Model{{Name: "gpt-6-sol", DisplayName: "GPT-6-Sol"}, {Name: "new"}}},
		{"claude", parseClaudeModels, "{}\n" + `{"type":"control_response","response":{"subtype":"success","request_id":"1","response":{"models":[{"value":"default","resolvedModel":"claude-opus-5-5","displayName":"Default (recommended)"}],"account":{"email":"secret@example.invalid"}}}}`, []Model{{Name: "default", DisplayName: "Default (recommended)", Version: "claude-opus-5-5", Default: true}}},
		{"agy", parseAntigravityModels, "gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)\r\n", []Model{{Name: "gemini-4-hydrogen-high", DisplayName: "Gemini 4 Hydrogen (High)"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := test.parse([]byte(test.data))
			if err != nil || len(got) != len(test.want) {
				t.Fatalf("%v: %#v", err, got)
			}
			for i := range got {
				if got[i] != test.want[i] {
					t.Errorf("%#v != %#v", got[i], test.want[i])
				}
			}
		})
	}
	for _, data := range []string{"", "{}", "not json", `{"models":[]}`} {
		models, err := parseCodexModels([]byte(data))
		if err == nil && len(models) != 0 {
			t.Errorf("%q: %#v", data, models)
		}
	}
	if models, _ := parseCodexModels([]byte(`{"models":[{"slug":"bad\nname"},{"slug":"-flag"},{"slug":"valid","display_name":"line\nname"}]}`)); len(models) != 1 || models[0].DisplayName != "linename" {
		t.Errorf("sanitization: %#v", models)
	}
	if _, err := parseClaudeModels([]byte(`{"type":"control_response","response":{"subtype":"error","request_id":"1"}}`)); !errors.Is(err, ErrModelsFailed) {
		t.Errorf("claude error: %v", err)
	}
	if _, err := parseAntigravityModels([]byte("bad line")); !errors.Is(err, ErrModelsFailed) {
		t.Errorf("agy error: %v", err)
	}
}

func TestModelsQueriesAndIsolation(t *testing.T) {
	for _, name := range []string{"codex", "claude", "antigravity"} {
		t.Run(name, func(t *testing.T) {
			installFake(t, name, "models")
			temp := t.TempDir()
			t.Setenv("TMPDIR", temp)
			t.Setenv("TMP", temp)
			t.Setenv("TEMP", temp)
			models, err := Models(context.Background(), name, nil)
			if err != nil || len(models) != 1 {
				t.Fatalf("%v: %#v", err, models)
			}
			entries, err := os.ReadDir(temp)
			if err != nil || len(entries) != 0 {
				t.Errorf("temporary files: %v, %v", entries, err)
			}
		})
	}
	installFake(t, "codex", "models-error")
	if _, err := Models(context.Background(), "codex", nil); !errors.Is(err, ErrModelsFailed) || strings.Contains(err.Error(), "secret@example.invalid") {
		t.Errorf("secret error: %v", err)
	}
	if _, err := Models(context.Background(), "mine", []string{"codex"}); !errors.Is(err, ErrModelsUnsupported) {
		t.Errorf("unsupported: %v", err)
	}
	if _, err := Models(context.Background(), "claude", nil); !errors.Is(err, ErrUnavailable) {
		t.Errorf("unavailable: %v", err)
	}
	installFake(t, "codex", "models-large")
	if _, err := Models(context.Background(), "codex", nil); !errors.Is(err, ErrModelsFailed) {
		t.Errorf("large output: %v", err)
	}
}

func TestModelsTimeout(t *testing.T) {
	installFake(t, "codex", "models-tree")
	heartbeat := filepath.Join(t.TempDir(), "heartbeat")
	t.Setenv("FAKE_HEARTBEAT", heartbeat)
	previous := modelTimeout
	modelTimeout = 500 * time.Millisecond
	defer func() { modelTimeout = previous }()
	start := time.Now()
	if _, err := Models(context.Background(), "codex", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("timeout did not stop tool promptly")
	}
	before, err := os.ReadFile(heartbeat)
	if err != nil {
		t.Fatalf("descendant did not start: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if after, _ := os.ReadFile(heartbeat); string(after) != string(before) {
		t.Fatal("descendant continued after timeout")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Models(ctx, "codex", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("interrupt: %v", err)
	}
}
