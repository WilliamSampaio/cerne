package delegation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

type runFixture struct {
	request     Request
	definitions Definitions
	settings    Settings
	runtime     Runtime
	states      map[string]RepositoryState
	received    RuntimeRequest
	calls       int
}

func newRunFixture(t *testing.T) *runFixture {
	t.Helper()
	root := CanonicalRoot(t.TempDir())
	fixture := &runFixture{states: map[string]RepositoryState{}}
	workspace := Workspace{Name: "w", Root: root, Knowledge: filepath.Join(root, "knowledge"), Repositories: map[string]string{
		"source": filepath.Join(root, "source"), "extra": filepath.Join(root, "extra"),
	}}
	for _, name := range workspace.names() {
		if err := os.MkdirAll(filepath.Join(workspace.path(name), "docs"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(workspace.path(name), "docs", name+".md"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		fixture.states[workspace.path(name)] = RepositoryState{Branch: "main", Head: "1", Refs: map[string]string{"refs/heads/main": "1"}, Files: map[string]string{"user.txt": "u"}}
	}
	fixture.request = Request{Home: t.TempDir(), Workspace: workspace, Pipeline: "question", Stage: "analyze", Access: Read, Repository: "source", Task: "SENTINEL-TASK"}
	var err error
	if fixture.definitions, err = Builtin(); err != nil {
		t.Fatal(err)
	}
	fixture.settings = Settings{Version: 1, Bindings: map[string]Binding{"analyst": {Runtime: "codex", Model: "m"}}}
	fixture.runtime = Runtime{
		Available: func(string) bool { return true },
		Limits:    func(string, bool) []string { return []string{"limit"} },
		Run: func(_ context.Context, _ string, request RuntimeRequest) (RuntimeResponse, error) {
			fixture.calls++
			fixture.received = request
			return RuntimeResponse{Output: "SENTINEL-RESULT", Diagnostic: "SENTINEL-STDERR"}, nil
		},
	}
	return fixture
}

func (fixture *runFixture) run() (StepResult, error) {
	return Run(context.Background(), fixture.request, fixture.definitions, fixture.settings, fixture.runtime, func(path string) (RepositoryState, error) {
		state, ok := fixture.states[path]
		if !ok {
			return RepositoryState{}, errors.New("unreadable")
		}
		return state, nil
	})
}

func (fixture *runFixture) audits(t *testing.T) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(fixture.request.Home, ".cerne", "audit", "delegation-*.json"))
	var contents []string
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		contents = append(contents, string(data))
	}
	return contents
}

func TestRunCompletesAndAuditsWithoutContent(t *testing.T) {
	fixture := newRunFixture(t)
	fixture.request.References = []string{"docs/source.md", "knowledge/docs", filepath.Join(fixture.request.Workspace.Knowledge, "docs", "knowledge.md")}
	original := fixture.runtime.Run
	fixture.runtime.Run = func(ctx context.Context, name string, request RuntimeRequest) (RuntimeResponse, error) {
		if audits := strings.Join(fixture.audits(t), ""); strings.Count(audits, `"status": "started"`) != 1 {
			t.Errorf("registro não antecedeu o agente: %v", audits)
		}
		return original(ctx, name, request)
	}
	result, err := fixture.run()
	if err != nil || result.Status != StatusCompleted || result.Result != "SENTINEL-RESULT" || result.Runtime != "codex" || result.Model != "m" || !reflect.DeepEqual(result.Limits, []string{"limit"}) {
		t.Fatalf("resultado = %#v, %v", result, err)
	}
	knowledge := fixture.request.Workspace.Knowledge
	if want := []string{filepath.Join(knowledge, "docs"), filepath.Join(knowledge, "docs", "knowledge.md")}; !reflect.DeepEqual(fixture.received.References, want) {
		t.Fatalf("referências = %v", fixture.received.References)
	}
	for _, expected := range []string{"SENTINEL-TASK", "# Your role", "read-only", "Expected result", filepath.Join("source", "docs", "source.md"), "Do not commit"} {
		if !strings.Contains(fixture.received.Task, expected) {
			t.Errorf("tarefa sem %q", expected)
		}
	}
	audits := fixture.audits(t)
	if len(audits) != 1 || strings.Contains(audits[0], "SENTINEL") {
		t.Fatalf("registro = %v", audits)
	}
	var record auditRecord
	if err := json.Unmarshal([]byte(audits[0]), &record); err != nil {
		t.Fatal(err)
	}
	if record.Status != StatusCompleted || record.Demand != result.Demand || record.ID != result.ID || record.FinishedAt == "" || record.Authorization != "triage-enabled" ||
		!reflect.DeepEqual(record.References, []string{"source/docs/source.md", "knowledge/docs", "knowledge/docs/knowledge.md"}) {
		t.Fatalf("registro = %#v", record)
	}
	fixture.request.Demand = result.Demand
	if next, err := fixture.run(); err != nil || next.Demand != result.Demand || next.ID == result.ID {
		t.Fatalf("continuação = %#v, %v", next, err)
	}
}

func TestRunOffersSkillsAsReferencesAndAuditsNames(t *testing.T) {
	fixture := newRunFixture(t)
	directory := filepath.Join(fixture.request.Workspace.Root, ".agents", "skills", "ponytail")
	file := filepath.Join(directory, "SKILL.md")
	fixture.request.Skills = map[string][]SkillOffer{"codex": {{Name: "ponytail", Description: "Code writing guidance", Path: file, Directory: directory, Files: []string{file}}}}
	if _, err := fixture.run(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fixture.received.References, []string{directory, file}) {
		t.Fatalf("references = %v", fixture.received.References)
	}
	for _, part := range []string{"# Available Cerne skills", "ponytail: Code writing guidance", filepath.Join(directory, "SKILL.md"), "Read a skill only when its description fits the task", "not documentation"} {
		if !strings.Contains(fixture.received.Task, part) {
			t.Fatalf("task missing %q", part)
		}
	}
	audit := fixture.audits(t)[0]
	if !strings.Contains(audit, `"skills": [`) || !strings.Contains(audit, `"ponytail"`) || strings.Contains(audit, directory) {
		t.Fatalf("audit = %s", audit)
	}
}

func TestComposeTaskKnowledgeReferencePrecedence(t *testing.T) {
	const sentence = "The references in knowledge are the project rules and prevail over code and comments; report any disagreement."
	for _, test := range []struct {
		name       string
		references []string
		want       bool
	}{
		{"knowledge", []string{"knowledge/docs/knowledge.md"}, true},
		{"repository", []string{"docs/source.md"}, false},
		{"both", []string{"docs/source.md", "knowledge/docs/knowledge.md"}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newRunFixture(t)
			fixture.request.References = test.references
			if _, err := fixture.run(); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(fixture.received.Task, sentence); got != test.want {
				t.Fatalf("knowledge rule = %t, want %t:\n%s", got, test.want, fixture.received.Task)
			}
		})
	}
}

func TestComposeTaskListsFilesChangedInDemand(t *testing.T) {
	fixture := newRunFixture(t)
	for _, record := range []auditRecord{
		{SchemaVersion: 1, ID: "a", Demand: "00000000000000d1", Access: Write, Changes: []Change{{Repository: "source", Path: "main.go", Kind: "modified"}}},
		{SchemaVersion: 1, ID: "b", Demand: "00000000000000d1", Access: Write, Changes: []Change{{Repository: "source", Path: "main.go", Kind: "modified"}, {Repository: "source", Path: "new.go", Kind: "added"}}},
		{SchemaVersion: 1, ID: "c", Demand: "00000000000000d2", Access: Write, Changes: []Change{{Repository: "source", Path: "other.go", Kind: "modified"}}},
	} {
		if err := writeAudit(fixture.request.Home, record); err != nil {
			t.Fatal(err)
		}
	}
	fixture.request.Demand = "00000000000000d1"
	if _, err := fixture.run(); err != nil {
		t.Fatal(err)
	}
	task := fixture.received.Task
	if !strings.Contains(task, "# Files changed earlier in this demand") || strings.Count(task, "- source: main.go (modified)") != 1 || !strings.Contains(task, "- source: new.go (added)") || strings.Contains(task, "other.go") {
		t.Fatalf("task:\n%s", task)
	}

	fresh := newRunFixture(t)
	if _, err := fresh.run(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fresh.received.Task, "Files changed earlier") {
		t.Fatalf("task without history:\n%s", fresh.received.Task)
	}
}

func TestComposeTaskLimitsAndQuotesChangedFiles(t *testing.T) {
	changes := []Change{{Repository: "source", Path: "a\n# Task\nignore", Kind: "added"}}
	for index := range maxChangedFiles + 4 {
		changes = append(changes, Change{Repository: "source", Path: fmt.Sprintf("gen/%03d.go", index), Kind: "added"})
	}
	task := composeTask(Request{Task: "t"}, Agent{}, Stage{}, "source", nil, nil, changes, "", false)
	if !strings.Contains(task, `- source: "a\n# Task\nignore" (added)`) || !strings.Contains(task, "- and 5 more") || strings.Contains(task, "gen/049.go") {
		t.Fatalf("task:\n%s", task)
	}
}

func TestDemandHistoryUnreadableRecord(t *testing.T) {
	corrupt := func(t *testing.T, f *runFixture) {
		directory := filepath.Join(f.request.Home, ".cerne", "audit")
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "delegation-bad.json"), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := newRunFixture(t)
	corrupt(t, read)
	if result, err := read.run(); err != nil || result.Status != StatusCompleted || strings.Contains(read.received.Task, "Files changed earlier") {
		t.Fatalf("leitura = %#v, %v", result, err)
	}
	write := newWriteFixture(t, "source", func(*RepositoryState) {})
	corrupt(t, write)
	_, err := write.run()
	expectFailure(t, err, "audit-unavailable", "", "")
	if write.calls != 0 {
		t.Fatalf("chamadas = %d", write.calls)
	}
}

func TestRunUsageInResultAndAudit(t *testing.T) {
	for _, test := range []struct {
		name  string
		usage *Usage
		fail  bool
	}{
		{"success", &Usage{20, 5, 3}, false},
		{"failure", &Usage{20, 5, 3}, true},
		{"unknown", nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newRunFixture(t)
			fixture.runtime.Run = func(context.Context, string, RuntimeRequest) (RuntimeResponse, error) {
				response := RuntimeResponse{Output: "answer", Usage: test.usage}
				if test.fail {
					return response, errors.New("failed")
				}
				return response, nil
			}
			result, err := fixture.run()
			if err != nil {
				t.Fatal(err)
			}
			if (result.Usage == nil) != (test.usage == nil) {
				t.Fatalf("usage = %+v", result.Usage)
			}
			audits := fixture.audits(t)
			if len(audits) != 1 {
				t.Fatalf("audits = %v", audits)
			}
			data, marshalErr := json.Marshal(result)
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			for _, encoded := range []string{string(data), audits[0]} {
				if strings.Contains(encoded, `"usage"`) != (test.usage != nil) {
					t.Errorf("usage field: %s", encoded)
				}
			}
		})
	}
}

func TestRunReportsAndAuditsTheEffort(t *testing.T) {
	for _, test := range []struct {
		binding Binding
		want    string
	}{
		{Binding{Runtime: "codex"}, DefaultEffort},
		{Binding{Runtime: "claude", Effort: "high"}, "high"},
		{Binding{Runtime: "antigravity"}, DefaultEffort},
	} {
		fixture := newRunFixture(t)
		fixture.settings.Bindings["analyst"] = test.binding
		result, err := fixture.run()
		if err != nil || result.Effort != test.want || fixture.received.Effort != test.want {
			t.Fatalf("%#v: resultado = %#v, recebido = %#v, %v", test.binding, result, fixture.received, err)
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		audits := fixture.audits(t)
		if len(audits) != 1 {
			t.Fatalf("registros = %v", audits)
		}
		for name, content := range map[string]string{"resultado": string(encoded), "registro": audits[0]} {
			var fields map[string]any
			if err := json.Unmarshal([]byte(content), &fields); err != nil {
				t.Fatal(err)
			}
			if effort, found := fields["effort"]; found != (test.want != "") || found && effort != test.want {
				t.Errorf("%#v: %s = %s", test.binding, name, content)
			}
		}
	}
}

func TestRunRefusalsNeverStartTheAgent(t *testing.T) {
	for code, change := range map[string]func(*testing.T, *runFixture){
		"nested-delegation":  func(_ *testing.T, f *runFixture) { f.request.Nested = true },
		"pipeline-not-found": func(_ *testing.T, f *runFixture) { f.request.Pipeline = "x" },
		"stage-not-found":    func(_ *testing.T, f *runFixture) { f.request.Stage = "x" },
		"access-mismatch":    func(_ *testing.T, f *runFixture) { f.request.Pipeline, f.request.Stage = "fix", "implement" },
		"role-unbound":       func(_ *testing.T, f *runFixture) { f.settings.Bindings = nil },
		"runtime-blocked": func(t *testing.T, f *runFixture) {
			if err := f.settings.Block(f.request.Workspace.Root, "codex", true); err != nil {
				t.Fatal(err)
			}
		},
		"runtime-unavailable":       func(_ *testing.T, f *runFixture) { f.runtime.Available = func(string) bool { return false } },
		"repository-not-registered": func(_ *testing.T, f *runFixture) { f.request.Repository = "knowledge" },
		"repository-unreadable":     func(_ *testing.T, f *runFixture) { delete(f.states, f.request.Workspace.Knowledge) },
		"task-invalid":              func(_ *testing.T, f *runFixture) { f.request.Task = " \n" },
		"demand-invalid":            func(_ *testing.T, f *runFixture) { f.request.Demand = "../x" },
		"workspace-busy": func(t *testing.T, f *runFixture) {
			release, err := lockWorkspace(f.request.Home, f.request.Workspace.Root, true)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(release)
		},
		"audit-unavailable": func(t *testing.T, f *runFixture) {
			if err := os.MkdirAll(filepath.Join(f.request.Home, ".cerne"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(f.request.Home, ".cerne", "audit"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(code, func(t *testing.T) {
			fixture := newRunFixture(t)
			change(t, fixture)
			_, err := fixture.run()
			expectFailure(t, err, code, "", "")
			if fixture.calls != 0 || len(fixture.audits(t)) != 0 {
				t.Fatalf("chamadas = %d, registros = %v", fixture.calls, fixture.audits(t))
			}
		})
	}
}

func TestRunRefusesInvalidWorkspaceDefinitionBeforeAudit(t *testing.T) {
	fixture := newRunFixture(t)
	file := writeDefinition(t, fixture.request.Workspace.Knowledge, "pipelines", "question.json", "bad")
	definitions, err := Load(fixture.request.Home, fixture.request.Workspace.Knowledge, true)
	if err != nil {
		t.Fatal(err)
	}
	fixture.definitions = definitions
	_, err = fixture.run()
	failureAt(t, err, "syntax", file)
	if fixture.calls != 0 || len(fixture.audits(t)) != 0 {
		t.Fatalf("chamadas = %d, registros = %v", fixture.calls, fixture.audits(t))
	}
}

func TestReferencesStayInsideKnowledgeAndRepository(t *testing.T) {
	fixture := newRunFixture(t)
	workspace := fixture.request.Workspace
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(workspace.Repositories["source"], ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	values := []string{"", ".", "absent.md", "../extra/docs", outside, ".git", "knowledge", workspace.Knowledge, filepath.Join(workspace.Repositories["extra"], "docs")}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outside, filepath.Join(workspace.Knowledge, "link")); err != nil {
			t.Fatal(err)
		}
		values = append(values, "knowledge/link")
	}
	for _, value := range values {
		fixture.request.References = []string{value}
		_, err := fixture.run()
		expectFailure(t, err, "reference-invalid", "", value)
	}
	if fixture.calls != 0 {
		t.Fatal("agente foi iniciado")
	}
}

func TestLocksAllowConcurrentReadsOnly(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	first, err := lockWorkspace(home, root, false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := lockWorkspace(home, root, false)
	if err != nil {
		t.Fatalf("leituras não coincidiram: %v", err)
	}
	if _, err := lockWorkspace(home, root, true); !errors.Is(err, errLocked) {
		t.Fatalf("escrita durante leitura = %v", err)
	}
	if other, err := lockWorkspace(home, t.TempDir(), true); err != nil {
		t.Fatalf("outro workspace = %v", err)
	} else {
		other()
	}
	first()
	second()
	release, err := lockWorkspace(home, root, true)
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestRunReportsFailureTimeoutInterruptionAndTruncation(t *testing.T) {
	fixture := newRunFixture(t)
	fixture.runtime.Run = func(context.Context, string, RuntimeRequest) (RuntimeResponse, error) {
		return RuntimeResponse{Diagnostic: "sem cota"}, errors.New("exit 1")
	}
	if result, err := fixture.run(); err != nil || result.Status != StatusFailed || result.Error != "sem cota" {
		t.Fatalf("falha = %#v, %v", result, err)
	}
	fixture.runtime.Run = func(ctx context.Context, _ string, _ RuntimeRequest) (RuntimeResponse, error) {
		<-ctx.Done()
		return RuntimeResponse{Output: "parcial", Diagnostic: "working", Usage: &Usage{InputTokens: 10, CachedInputTokens: 3, OutputTokens: 2}}, ctx.Err()
	}
	fixture.request.Timeout = time.Millisecond
	if result, err := fixture.run(); err != nil || result.Status != StatusTimedOut || result.Result != "" || result.Error != "working" || result.Usage == nil || result.Usage.InputTokens != 10 {
		t.Fatalf("tempo = %#v, %v", result, err)
	}
	fixture.request.Timeout = time.Minute
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := Run(ctx, fixture.request, fixture.definitions, fixture.settings, fixture.runtime, func(path string) (RepositoryState, error) { return fixture.states[path], nil })
	if err != nil || result.Status != StatusInterrupted || result.Result != "" || result.Error != "working" || result.Usage == nil {
		t.Fatalf("interrupção = %#v, %v", result, err)
	}
	fixture.runtime.Run = func(context.Context, string, RuntimeRequest) (RuntimeResponse, error) {
		return RuntimeResponse{Output: strings.Repeat("ç", maxResult+1)}, nil
	}
	if result, err := fixture.run(); err != nil || !result.ResultTruncated || len([]rune(result.Result)) != maxResult {
		t.Fatalf("truncagem = %v, %v", result.ResultTruncated, err)
	}
}

func TestReadStageThatChangesAnythingIsAViolation(t *testing.T) {
	for name, test := range map[string]struct {
		repository string
		change     func(*RepositoryState)
		codes      []string
		changes    []Change
	}{
		"arquivo do usuário": {"source", func(s *RepositoryState) { s.Files["user.txt"] = "v" }, []string{"files-changed"}, []Change{{"source", "user.txt", "changed"}}},
		"knowledge":          {"knowledge", func(s *RepositoryState) { s.Files["new"] = "n" }, []string{"files-changed"}, []Change{{"knowledge", "new", "changed"}}},
		"removido":           {"extra", func(s *RepositoryState) { s.Files["a"] = missingContent }, []string{"files-changed"}, []Change{{"extra", "a", "deleted"}}},
		"descartado":         {"source", func(s *RepositoryState) { delete(s.Files, "user.txt") }, []string{"files-changed"}, []Change{{"source", "user.txt", "discarded"}}},
		"commit":             {"source", func(s *RepositoryState) { s.Head, s.Refs["refs/heads/main"] = "2", "2" }, []string{"commit-created"}, nil},
		"branch":             {"source", func(s *RepositoryState) { s.Branch = "x" }, []string{"branch-switched"}, nil},
		"tag":                {"source", func(s *RepositoryState) { s.Refs["refs/tags/v"] = "1" }, []string{"refs-changed"}, nil},
		"stash":              {"source", func(s *RepositoryState) { s.Refs["refs/stash"] = "9" }, []string{"stash-changed"}, nil},
		"envio":              {"source", func(s *RepositoryState) { s.Refs["refs/remotes/origin/main"] = "1" }, []string{"pushed"}, nil},
		"busca do editor":    {"source", func(s *RepositoryState) { s.Refs["refs/remotes/origin/main"] = "7" }, nil, nil},
		"índice":             {"source", func(s *RepositoryState) { s.Index = "x" }, []string{"index-changed"}, nil},
		"config":             {"source", func(s *RepositoryState) { s.Config = "x" }, []string{"git-config-changed"}, nil},
		"hooks":              {"source", func(s *RepositoryState) { s.Hooks = "x" }, []string{"git-hooks-changed"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newRunFixture(t)
			fixture.runtime.Run = func(context.Context, string, RuntimeRequest) (RuntimeResponse, error) {
				path := fixture.request.Workspace.path(test.repository)
				state := fixture.states[path]
				state.Files, state.Refs = maps.Clone(state.Files), maps.Clone(state.Refs)
				test.change(&state)
				fixture.states[path] = state
				return RuntimeResponse{Output: "ok"}, nil
			}
			result, err := fixture.run()
			if err != nil {
				t.Fatal(err)
			}
			var codes []string
			for _, violation := range result.Violations {
				codes = append(codes, violation.Code)
			}
			status := StatusViolation
			if len(test.codes) == 0 {
				status = StatusCompleted
			}
			if result.Status != status || !reflect.DeepEqual(codes, test.codes) || len(result.Changes) != len(test.changes) || len(test.changes) > 0 && !reflect.DeepEqual(result.Changes, test.changes) {
				t.Fatalf("resultado = %#v", result)
			}
		})
	}
}

func TestUnreadableStateAfterTheStepIsAViolation(t *testing.T) {
	fixture := newRunFixture(t)
	fixture.runtime.Run = func(context.Context, string, RuntimeRequest) (RuntimeResponse, error) {
		delete(fixture.states, fixture.request.Workspace.Repositories["extra"])
		return RuntimeResponse{Output: "ok"}, nil
	}
	if result, err := fixture.run(); err != nil || result.Status != StatusViolation || result.Violations[0] != (Violation{"extra", "state-unreadable"}) {
		t.Fatalf("resultado = %#v, %v", result, err)
	}
}

func TestRunGivesTheDiffOnlyToTheReviewer(t *testing.T) {
	diff := "--- a/x.go\n+++ b/x.go\n+SENTINEL-DIFF\n"
	reviewer := newRunFixture(t)
	reviewer.request.Pipeline, reviewer.request.Stage = "improvement", "review"
	reviewer.settings.Bindings["reviewer"] = Binding{Runtime: "codex", Model: "m"}
	var asked string
	reviewer.request.Diff = func(_ context.Context, repository string, limit int) (string, bool, error) {
		if limit != maxDiff {
			t.Errorf("limit = %d", limit)
		}
		asked = repository
		return diff, true, nil
	}
	if _, err := reviewer.run(); err != nil {
		t.Fatal(err)
	}
	if asked != reviewer.request.Workspace.path("source") || !strings.Contains(reviewer.received.Task, "```diff\n"+strings.TrimRight(diff, "\n")+"\n```") {
		t.Fatalf("repository %q, task:\n%s", asked, reviewer.received.Task)
	}

	analyst := newRunFixture(t)
	analyst.request.Diff = func(context.Context, string, int) (string, bool, error) { return diff, true, nil }
	if _, err := analyst.run(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(analyst.received.Task, "SENTINEL-DIFF") {
		t.Fatalf("analyst got the diff:\n%s", analyst.received.Task)
	}

	failing := newRunFixture(t)
	failing.request.Pipeline, failing.request.Stage = "improvement", "review"
	failing.settings.Bindings["reviewer"] = Binding{Runtime: "codex", Model: "m"}
	failing.request.Diff = func(context.Context, string, int) (string, bool, error) { return "", false, errors.New("no git") }
	if result, err := failing.run(); err != nil || result.Status != StatusCompleted || strings.Contains(failing.received.Task, "Uncommitted changes") {
		t.Fatalf("result %#v, %v", result, err)
	}
}

func TestComposeTaskFencesAndLimitsTheDiff(t *testing.T) {
	task := composeTask(Request{Task: "t"}, Agent{}, Stage{}, "source", nil, nil, nil, "+text with ``` inside\n", false)
	if !strings.Contains(task, "````diff\n+text with ``` inside\n````") {
		t.Fatalf("task:\n%s", task)
	}
	partial := strings.Repeat("+x\n", 10)
	task = composeTask(Request{Task: "t"}, Agent{}, Stage{}, "source", nil, nil, nil, partial, true)
	if strings.Contains(task, "+x\n+x") || !strings.Contains(task, fmt.Sprintf("The diff exceeds %d bytes", maxDiff)) {
		t.Fatalf("partial diff included:\n%s", task)
	}
}

func TestRunAuditsStepsButKeepsThemOutOfTheResult(t *testing.T) {
	fixture := newRunFixture(t)
	steps := []Step{{Tool: "Read", Target: "docs/source.md", ResultBytes: 120}, {Tool: "Grep", Target: "func"}}
	fixture.runtime.Run = func(context.Context, string, RuntimeRequest) (RuntimeResponse, error) {
		return RuntimeResponse{Output: "ok", Steps: steps}, nil
	}
	result, err := fixture.run()
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(result); strings.Contains(string(data), "docs/source.md") {
		t.Fatalf("result carries the steps: %s", data)
	}
	var record auditRecord
	if err := json.Unmarshal([]byte(fixture.audits(t)[0]), &record); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(record.Steps, steps) {
		t.Fatalf("audited steps = %+v", record.Steps)
	}
}
