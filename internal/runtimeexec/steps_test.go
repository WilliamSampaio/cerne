package runtimeexec

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestClaudeEventReaderKeepsStepsWithoutContent(t *testing.T) {
	repository := t.TempDir()
	file, _ := json.Marshal(filepath.Join(repository, "pkg", "x.go"))
	reader := &claudeEventReader{repository: repository}
	for _, line := range []string{
		`{"type":"system"}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"a","name":"Read","input":{"file_path":` + string(file) + `}},{"type":"tool_use","id":"b","name":"Bash","input":{"command":"echo TOKEN=secret"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","content":"abcd"},{"type":"tool_result","tool_use_id":"b","content":"TOKEN=secret"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"c","name":"Grep","input":{"pattern":"func\nX","path":"/elsewhere"}}]}}`,
		`{"type":"result","is_error":false,"result":"first","usage":{"input_tokens":1,"cache_creation_input_tokens":2,"cache_read_input_tokens":10,"output_tokens":3}}`,
		`{"type":"result","is_error":false,"result":"done","usage":{"input_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":5,"output_tokens":1}}`,
	} {
		reader.accept([]byte(line))
	}
	// A busca guarda a pasta, não o padrão; o tamanho é o do texto, sem aspas.
	want := []Step{{Tool: "Read", Target: "pkg/x.go", ResultBytes: 4}, {Tool: "Bash", ResultBytes: 12}, {Tool: "Grep", Target: "/elsewhere"}}
	if !reflect.DeepEqual(reader.steps, want) {
		t.Fatalf("steps = %+v, want %+v", reader.steps, want)
	}
	if !strings.Contains(string(reader.final()), `"done"`) {
		t.Fatalf("final = %s", reader.final())
	}
	if got := reader.usage(); got == nil || *got != (Usage{InputTokens: 19, CachedInputTokens: 15, OutputTokens: 4}) {
		t.Fatalf("usage = %+v", got)
	}
}

func TestClaudeEventReaderLimitsSteps(t *testing.T) {
	reader := &claudeEventReader{}
	for range maxSteps + 5 {
		reader.accept([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"x","name":"Glob","input":{"pattern":"*"}}]}}`))
	}
	if len(reader.steps) != maxSteps {
		t.Fatalf("steps = %d", len(reader.steps))
	}
}

func TestClaudeEventReaderUsesTheCumulativeModelUsage(t *testing.T) {
	reader := &claudeEventReader{}
	// Saída real do Claude Code com uma tarefa em segundo plano: modelUsage acumula a sessão, usage
	// cobre só o turno.
	reader.accept([]byte(`{"type":"result","result":"waiting","usage":{"input_tokens":4,"cache_creation_input_tokens":3966,"cache_read_input_tokens":8469,"output_tokens":125},"modelUsage":{"m":{"inputTokens":1267,"outputTokens":140,"cacheReadInputTokens":8469,"cacheCreationInputTokens":3966}}}`))
	reader.accept([]byte(`{"type":"result","result":"finished","usage":{"input_tokens":4,"cache_creation_input_tokens":396,"cache_read_input_tokens":6359,"output_tokens":4},"modelUsage":{"m":{"inputTokens":1271,"outputTokens":144,"cacheReadInputTokens":14828,"cacheCreationInputTokens":4362}}}`))
	if got := reader.usage(); got == nil || *got != (Usage{InputTokens: 1271 + 4362 + 14828, CachedInputTokens: 14828, OutputTokens: 144}) {
		t.Fatalf("usage = %+v", got)
	}
}

func TestClaudeEventReaderAcceptsTheOldJSONResult(t *testing.T) {
	reader := &claudeEventReader{}
	reader.accept([]byte(`{"is_error":false,"result":"old","usage":{"input_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":2,"output_tokens":3}}`))
	if !strings.Contains(string(reader.final()), `"old"`) {
		t.Fatalf("final = %s", reader.final())
	}
	if got := reader.usage(); got == nil || *got != (Usage{InputTokens: 3, CachedInputTokens: 2, OutputTokens: 3}) {
		t.Fatalf("usage = %+v", got)
	}
}

func TestStepTargetKeepsPathsInsideTheRepositoryRelative(t *testing.T) {
	root := t.TempDir()
	repository, other := filepath.Join(root, "repo"), filepath.Join(root, "other", "x")
	path := func(value string) string { data, _ := json.Marshal(value); return string(data) }
	for _, test := range []struct{ tool, input, want string }{
		{"Read", `{"file_path":` + path(filepath.Join(repository, "..foo")) + `}`, "..foo"},
		{"Read", `{"file_path":` + path(other) + `}`, other},
		{"Glob", `{"pattern":"**/*.go"}`, "**/*.go"},
		{"Grep", `{"pattern":"TOKEN"}`, ""},
		{"Bash", `{"command":"cat .env"}`, ""},
	} {
		if got := stepTarget(test.tool, []byte(test.input), repository); got != test.want {
			t.Errorf("%s %s = %q, want %q", test.tool, test.input, got, test.want)
		}
	}
}
