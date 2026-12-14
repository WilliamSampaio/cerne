package delegation

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// newWriteFixture prepara o passo de implementação; change simula o que o agente faz no repositório.
func newWriteFixture(t *testing.T, repository string, change func(*RepositoryState)) *runFixture {
	t.Helper()
	fixture := newRunFixture(t)
	fixture.request.Pipeline, fixture.request.Stage, fixture.request.Access = "fix", "implement", Write
	fixture.request.Authorization = AuthorizationRequested
	fixture.settings.Bindings["implementer"] = Binding{Runtime: "codex"}
	fixture.runtime.Run = func(_ context.Context, _ string, request RuntimeRequest) (RuntimeResponse, error) {
		fixture.calls++
		fixture.received = request
		path := fixture.request.Workspace.path(repository)
		state := fixture.states[path]
		state.Files, state.Refs = maps.Clone(state.Files), maps.Clone(state.Refs)
		change(&state)
		fixture.states[path] = state
		return RuntimeResponse{Output: "ok"}, nil
	}
	return fixture
}

func TestWriteStageReportsItsChangesAndAuthorization(t *testing.T) {
	fixture := newWriteFixture(t, "extra", func(s *RepositoryState) {
		s.Files["fixed.go"], s.Files["old.go"] = "n", missingContent
	})
	fixture.request.Repository, fixture.request.Authorization = "extra", AuthorizationAccepted
	fixture.request.References = []string{"knowledge/docs"}
	result, err := fixture.run()
	if err != nil || result.Status != StatusCompleted || len(result.Violations) != 0 {
		t.Fatalf("resultado = %#v, %v", result, err)
	}
	// user.txt já estava alterado e o passo não o tocou.
	if want := []Change{{"extra", "fixed.go", "changed"}, {"extra", "old.go", "deleted"}}; !reflect.DeepEqual(result.Changes, want) {
		t.Fatalf("alterações = %v", result.Changes)
	}
	if !fixture.received.Write || fixture.received.Repository != fixture.request.Workspace.Repositories["extra"] {
		t.Fatalf("recebido = %#v", fixture.received)
	}
	for _, expected := range []string{"Change files only inside the repository", "belong to the user", "Do not commit"} {
		if !strings.Contains(fixture.received.Task, expected) {
			t.Errorf("tarefa sem %q", expected)
		}
	}
	if strings.Contains(fixture.received.Task, "read-only") {
		t.Error("tarefa de escrita proíbe escrever")
	}
	var record auditRecord
	if err := json.Unmarshal([]byte(strings.Join(fixture.audits(t), "")), &record); err != nil {
		t.Fatal(err)
	}
	if record.Access != Write || record.Authorization != AuthorizationAccepted || !reflect.DeepEqual(record.Changes, result.Changes) {
		t.Fatalf("registro = %#v", record)
	}
}

func TestWriteStageViolationsAreReportedWithoutReverting(t *testing.T) {
	for name, test := range map[string]struct {
		repository string
		change     func(*RepositoryState)
		code       string
	}{
		"commit":            {"source", func(s *RepositoryState) { s.Head, s.Refs["refs/heads/main"] = "2", "2" }, "commit-created"},
		"branch":            {"source", func(s *RepositoryState) { s.Branch = "x" }, "branch-switched"},
		"tag":               {"source", func(s *RepositoryState) { s.Refs["refs/tags/v"] = "1" }, "refs-changed"},
		"envio":             {"source", func(s *RepositoryState) { s.Refs["refs/remotes/origin/main"] = "1" }, "pushed"},
		"stash":             {"source", func(s *RepositoryState) { s.Refs["refs/stash"] = "9" }, "stash-changed"},
		"índice":            {"source", func(s *RepositoryState) { s.Index = "x" }, "index-changed"},
		"config":            {"source", func(s *RepositoryState) { s.Config = "x" }, "git-config-changed"},
		"hooks":             {"source", func(s *RepositoryState) { s.Hooks = "x" }, "git-hooks-changed"},
		"knowledge":         {"knowledge", func(s *RepositoryState) { s.Files["a"] = "n" }, "files-changed"},
		"outro repositório": {"extra", func(s *RepositoryState) { s.Files["a"] = "n" }, "files-changed"},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newWriteFixture(t, test.repository, test.change)
			result, err := fixture.run()
			if err != nil || result.Status != StatusViolation || !reflect.DeepEqual(result.Violations, []Violation{{test.repository, test.code}}) {
				t.Fatalf("resultado = %#v, %v", result, err)
			}
			if state := fixture.states[fixture.request.Workspace.path("source")]; state.Files["user.txt"] != "u" {
				t.Fatal("alteração do usuário perdida")
			}
		})
	}
}

func TestWriteStageReportsDiscardedUserContent(t *testing.T) {
	fixture := newWriteFixture(t, "source", func(s *RepositoryState) { delete(s.Files, "user.txt") })
	result, err := fixture.run()
	if err != nil || result.Status != StatusCompleted || !reflect.DeepEqual(result.Changes, []Change{{"source", "user.txt", "discarded"}}) {
		t.Fatalf("resultado = %#v, %v", result, err)
	}
}

func TestWriteStageKeepsChangesWhenTheAgentFails(t *testing.T) {
	fixture := newWriteFixture(t, "source", func(s *RepositoryState) { s.Files["partial"] = "n" })
	run := fixture.runtime.Run
	fixture.runtime.Run = func(ctx context.Context, name string, request RuntimeRequest) (RuntimeResponse, error) {
		_, _ = run(ctx, name, request)
		return RuntimeResponse{}, errors.New("exit 1")
	}
	result, err := fixture.run()
	if err != nil || result.Status != StatusFailed || !reflect.DeepEqual(result.Changes, []Change{{"source", "partial", "changed"}}) {
		t.Fatalf("resultado = %#v, %v", result, err)
	}
}

func TestWriteStageRefusals(t *testing.T) {
	unchanged := func(*RepositoryState) {}
	t.Run("sem autorização", func(t *testing.T) {
		fixture := newWriteFixture(t, "source", unchanged)
		fixture.request.Authorization = ""
		_, err := fixture.run()
		expectFailure(t, err, "authorization-missing", "", "")
		if fixture.calls != 0 {
			t.Fatal("agente foi iniciado")
		}
	})
	t.Run("leitura em andamento", func(t *testing.T) {
		fixture := newWriteFixture(t, "source", unchanged)
		release, err := lockWorkspace(fixture.request.Home, fixture.request.Workspace.Root, false)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		_, err = fixture.run()
		expectFailure(t, err, "workspace-busy", "", "")
	})
	t.Run("terceira escrita", func(t *testing.T) {
		fixture := newWriteFixture(t, "source", unchanged)
		fixture.request.Home = filepath.Join(t.TempDir(), "casa [x]")
		if err := os.Mkdir(fixture.request.Home, 0o700); err != nil {
			t.Fatal(err)
		}
		for range maxWrites {
			result, err := fixture.run()
			if err != nil || result.Status != StatusCompleted {
				t.Fatalf("resultado = %#v, %v", result, err)
			}
			fixture.request.Demand = result.Demand
		}
		_, err := fixture.run()
		expectFailure(t, err, "retry-limit", "", "")
		if fixture.calls != maxWrites {
			t.Fatalf("chamadas = %d", fixture.calls)
		}
		// Leituras da mesma demanda e escritas de outra continuam permitidas.
		fixture.request.Stage, fixture.request.Access = "investigate", Read
		if _, err := fixture.run(); err != nil {
			t.Fatalf("leitura = %v", err)
		}
		fixture.request.Stage, fixture.request.Access, fixture.request.Demand = "implement", Write, ""
		if _, err := fixture.run(); err != nil {
			t.Fatalf("outra demanda = %v", err)
		}
	})
	t.Run("registro ilegível", func(t *testing.T) {
		fixture := newWriteFixture(t, "source", unchanged)
		result, err := fixture.run()
		if err != nil {
			t.Fatal(err)
		}
		damaged := filepath.Join(fixture.request.Home, ".cerne", "audit", "delegation-x.json")
		if err := os.WriteFile(damaged, []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		fixture.request.Demand = result.Demand
		_, err = fixture.run()
		expectFailure(t, err, "audit-unavailable", "", "")
	})
}
