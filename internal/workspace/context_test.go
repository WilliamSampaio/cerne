package workspace

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestContextOptionalDefinitionDirectories(t *testing.T) {
	for _, names := range [][]string{nil, {"agents"}, {"pipelines"}, {"agents", "pipelines"}} {
		root := newContextWorkspace(t, "example", "../source", "")
		knowledge := filepath.Join(root, "knowledge")
		for _, name := range names {
			if err := os.Mkdir(filepath.Join(knowledge, name), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		assertOptionalDefinitionDirectories(t, Context(root, contextResolver), knowledge, names...)
	}

	for _, name := range []string{"agents", "pipelines"} {
		t.Run(name+" as file", func(t *testing.T) {
			root := newContextWorkspace(t, "example", "../source", "")
			knowledge := filepath.Join(root, "knowledge")
			if err := os.WriteFile(filepath.Join(knowledge, name), []byte("content"), 0o644); err != nil {
				t.Fatal(err)
			}
			assertOptionalDefinitionDirectories(t, Context(root, contextResolver), knowledge)
		})
		t.Run(name+" as symlink", func(t *testing.T) {
			root := newContextWorkspace(t, "example", "../source", "")
			knowledge := filepath.Join(root, "knowledge")
			if err := os.Symlink(filepath.Join(knowledge, "product"), filepath.Join(knowledge, name)); err != nil {
				t.Skipf("symlink unavailable: %v", err)
			}
			assertOptionalDefinitionDirectories(t, Context(root, contextResolver), knowledge)
		})
	}
}

func assertOptionalDefinitionDirectories(t *testing.T, report ContextReport, knowledge string, names ...string) {
	t.Helper()
	if report.Status != Healthy || report.SchemaVersion != 1 || len(report.Problems) != 0 {
		t.Fatalf("report = %#v", report)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Knowledge map[string]any `json:"knowledge"`
	}
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ name, key, path string }{
		{"agents", "agents_path", report.Knowledge.AgentsPath},
		{"pipelines", "pipelines_path", report.Knowledge.PipelinesPath},
	} {
		want := ""
		for _, name := range names {
			if name == entry.name {
				want = canonical(filepath.Join(knowledge, name))
			}
		}
		if entry.path != want {
			t.Errorf("%s = %q, want %q", entry.key, entry.path, want)
		}
		value, present := payload.Knowledge[entry.key]
		if present != (want != "") || present && value != want {
			t.Errorf("JSON %s = %v, present=%v, want %q", entry.key, value, present, want)
		}
	}
}

func TestContextHealthyFromDescendantAndExternalSource(t *testing.T) {
	root := newContextWorkspace(t, "example", "../source", "")
	descendant := filepath.Join(root, "knowledge", "product")
	report := Context(descendant, contextResolver)
	if report.Status != Healthy || report.SchemaVersion != 1 || len(report.Problems) != 0 {
		t.Fatalf("report = %#v", report)
	}
	if report.Workspace == nil || report.Workspace.Name != "example" || report.Workspace.Root != root {
		t.Fatalf("workspace = %#v", report.Workspace)
	}
	if report.Source == nil || !report.Source.InsideWorkspace || report.Source.Path != filepath.Join(root, "source") {
		t.Fatalf("source = %#v", report.Source)
	}
	if len(report.Repositories) != 1 || report.Repositories[0].Name != "source" || report.Repositories[0].Path != report.Source.Path {
		t.Fatalf("repositories = %#v", report.Repositories)
	}
	if report.Workflow == nil || report.Workflow.State != ContextWorkflowNotDeclared {
		t.Fatalf("workflow = %#v", report.Workflow)
	}

	external := filepath.Join(t.TempDir(), "external")
	if err := os.Mkdir(external, 0o755); err != nil {
		t.Fatal(err)
	}
	external = canonical(external)
	writeContextManifest(t, root, "example", external, "")
	report = Context(root, contextResolver)
	if report.Source == nil || report.Source.InsideWorkspace || report.Source.Path != external {
		t.Fatalf("external source = %#v", report.Source)
	}
	outside := Context(external, contextResolver)
	if outside.Status != Invalid || !hasContextProblem(outside, "workspace-not-found", "workspace") {
		t.Fatalf("outside = %#v", outside)
	}
}

func TestContextWorkflowStatesAndCanonicalSpecs(t *testing.T) {
	root := newContextWorkspace(t, "example", "../source", "speckit")
	pending := Context(root, contextResolver)
	if pending.Status != Warnings || pending.Workflow.State != ContextWorkflowPending || !hasContextProblem(pending, "workflow-pending", "workflow") {
		t.Fatalf("pending = %#v", pending)
	}
	if err := os.MkdirAll(filepath.Join(root, "knowledge", ".specify"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "knowledge", ".specify", "init-options.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "knowledge", "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	ready := Context(root, contextResolver)
	if ready.Status != Healthy || ready.Workflow.State != ContextWorkflowReady || ready.Knowledge.SpecsPath != filepath.Join(root, "knowledge", "specs") {
		t.Fatalf("ready = %#v", ready)
	}
}

func TestContextPartialProblemsAreStableAndDoNotReadAgentFiles(t *testing.T) {
	root := newContextWorkspace(t, "example", "../source", "unknown")
	if err := os.RemoveAll(filepath.Join(root, "knowledge", "product")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("SECRET SENTINEL"), 0); err != nil {
			t.Fatal(err)
		}
	}
	first := Context(root, contextResolver)
	second := Context(root, contextResolver)
	if !reflect.DeepEqual(first, second) || first.Status != Invalid {
		t.Fatalf("reports differ: %#v %#v", first, second)
	}
	if !hasContextProblem(first, "required-directory-invalid", "knowledge.product") || !hasContextProblem(first, "workflow-unknown-provider", "workflow") {
		t.Fatalf("problems = %#v", first.Problems)
	}
}

func TestContextRejectsPartialManifestSourceAndWorkflow(t *testing.T) {
	t.Run("nearest partial", func(t *testing.T) {
		outer := newContextWorkspace(t, "outer", "../source", "")
		inner := filepath.Join(outer, "source", "inner")
		if err := os.MkdirAll(filepath.Join(inner, "knowledge"), 0o755); err != nil {
			t.Fatal(err)
		}
		report := Context(inner, contextResolver)
		if report.Workspace == nil || report.Workspace.Root != inner || !hasContextProblem(report, "manifest-invalid", "manifest") {
			t.Fatalf("report = %#v", report)
		}
	})

	t.Run("future manifest", func(t *testing.T) {
		root := newContextWorkspace(t, "example", "../source", "")
		if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"), []byte(`{"name":"other","repositories":[{"name":"source"}],"version":4,"workflow":{}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		report := Context(root, contextResolver)
		if report.Workspace.Name != "" || report.Source != nil || report.Workflow != nil || !hasContextProblem(report, "manifest-version-unsupported", "manifest") {
			t.Fatalf("report = %#v", report)
		}
	})

	t.Run("repository containing the workspace", func(t *testing.T) {
		root := newContextWorkspace(t, "example", "../source", "")
		writeContextManifest(t, root, "example", "..", "")
		report := Context(root, contextResolver)
		if report.Source != nil || len(report.Repositories) != 0 || !hasContextProblem(report, "repository-invalid", "repository") {
			t.Fatalf("report = %#v", report)
		}
	})

	t.Run("materialized workflow without specs", func(t *testing.T) {
		root := newContextWorkspace(t, "example", "../source", "speckit")
		providerRoot := filepath.Join(root, "knowledge", ".specify")
		if err := os.Mkdir(providerRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(providerRoot, "init-options.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		report := Context(root, contextResolver)
		if report.Workflow.State != ContextWorkflowInvalid || len(report.Problems) < 2 || report.Problems[len(report.Problems)-2].Code != "required-directory-invalid" || report.Problems[len(report.Problems)-1].Code != "workflow-invalid" {
			t.Fatalf("report = %#v", report)
		}
	})
}

func TestContextInvalidDirectoryAndWorkflowMatrix(t *testing.T) {
	for _, name := range []string{"product", "specs", "decisions", "policies", "runs"} {
		t.Run("missing "+name, func(t *testing.T) {
			root := newContextWorkspace(t, "example", "../source", "")
			if err := os.RemoveAll(filepath.Join(root, "knowledge", name)); err != nil {
				t.Fatal(err)
			}
			report := Context(root, contextResolver)
			if !hasContextProblem(report, "required-directory-invalid", "knowledge."+name) {
				t.Fatalf("problems = %#v", report.Problems)
			}
		})
	}

	for _, manifest := range []string{
		`{"name":`,
		`{"name":"other","repositories":[{"name":"source"}],"version":3}`,
	} {
		t.Run("invalid manifest", func(t *testing.T) {
			root := newContextWorkspace(t, "example", "../source", "")
			if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"), []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			if report := Context(root, contextResolver); !hasContextProblem(report, "manifest-invalid", "manifest") || report.Source != nil {
				t.Fatalf("report = %#v", report)
			}
		})
	}

	t.Run("openspec ready", func(t *testing.T) {
		root := newContextWorkspace(t, "example", "../source", "openspec")
		if err := os.MkdirAll(filepath.Join(root, "knowledge", "openspec", "specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "knowledge", "openspec", "config.yaml"), []byte("schema: spec-driven\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		report := Context(root, contextResolver)
		if report.Status != Healthy || report.Workflow.State != ContextWorkflowReady || report.Knowledge.SpecsPath != filepath.Join(root, "knowledge", "openspec", "specs") {
			t.Fatalf("report = %#v", report)
		}
	})

	t.Run("nested git", func(t *testing.T) {
		root := newContextWorkspace(t, "example", "../source", "speckit")
		if err := os.MkdirAll(filepath.Join(root, "knowledge", ".specify", ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "knowledge", ".specify", "init-options.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(root, "knowledge", "specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if report := Context(root, contextResolver); report.Workflow.State != ContextWorkflowInvalid || !hasContextProblem(report, "workflow-invalid", "workflow") {
			t.Fatalf("report = %#v", report)
		}
	})

	if runtime.GOOS != "windows" {
		t.Run("workflow symlink", func(t *testing.T) {
			root := newContextWorkspace(t, "example", "../source", "speckit")
			providerRoot := filepath.Join(root, "knowledge", ".specify")
			if err := os.Mkdir(providerRoot, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(providerRoot, "init-options.json"), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(root, "source"), filepath.Join(providerRoot, "linked")); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(root, "knowledge", "specs"), 0o755); err != nil {
				t.Fatal(err)
			}
			if report := Context(root, contextResolver); report.Workflow.State != ContextWorkflowInvalid {
				t.Fatalf("report = %#v", report)
			}
		})
	}
}

func TestContextListsEveryRepositoryAndFillsSourceOnlyForOne(t *testing.T) {
	root := newContextWorkspace(t, "example", "", "")
	report := Context(root, contextResolver)
	if report.Status != Healthy || report.Source != nil || len(report.Repositories) != 0 {
		t.Fatalf("sem repositórios = %#v", report)
	}
	external := canonical(filepath.Join(filepath.Dir(root), "api"))
	for _, path := range []string{filepath.Join(root, "app"), external} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"name":"example","version":3,"repositories":[{"name":"app"},{"name":"api","path":"../api"}]}`
	if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	report = Context(root, contextResolver)
	if report.Status != Healthy || report.Source != nil || len(report.Repositories) != 2 {
		t.Fatalf("dois repositórios = %#v", report)
	}
	if app, api := report.Repositories[0], report.Repositories[1]; app.Name != "app" || !app.InsideWorkspace || api.Name != "api" || api.InsideWorkspace || api.Path != external {
		t.Fatalf("repositories = %#v", report.Repositories)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &payload); err != nil || string(payload["source"]) != "null" {
		t.Fatalf("source no JSON = %s, %v", payload["source"], err)
	}
}

func contextResolver(provider string) (WorkflowDefinition, error) {
	switch provider {
	case "speckit":
		return WorkflowDefinition{Provider: provider, Executor: "specify", CanonicalSpecs: "specs", OwnedRoot: ".specify", Marker: ".specify/init-options.json"}, nil
	case "openspec":
		return WorkflowDefinition{Provider: provider, Executor: "openspec", CanonicalSpecs: "openspec/specs", OwnedRoot: "openspec", Marker: "openspec/config.yaml"}, nil
	default:
		return WorkflowDefinition{}, errors.New("unknown")
	}
}

func newContextWorkspace(t *testing.T, name, source, provider string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	for _, path := range []string{"knowledge/product", "knowledge/decisions", "knowledge/policies", "knowledge/runs", "source"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(path)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if provider == "" {
		if err := os.Mkdir(filepath.Join(root, "knowledge", "specs"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeContextManifest(t, root, name, source, provider)
	return canonical(root)
}

func writeContextManifest(t *testing.T, root, name, source, provider string) {
	t.Helper()
	workflow := ""
	if provider != "" {
		workflow = `,"workflow":{"provider":"` + provider + `"}`
	}
	// "../source" é a pasta <raiz>/source, registrada sem path; outro valor vira o path da entrada.
	repositories := `[]`
	switch source {
	case "":
	case "../source":
		repositories = `[{"name":"source"}]`
	default:
		repositories = `[{"name":"source","path":"` + filepath.ToSlash(source) + `"}]`
	}
	content := `{"name":"` + name + `","repositories":` + repositories + `,"version":3` + workflow + `}`
	if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hasContextProblem(report ContextReport, code, component string) bool {
	for _, problem := range report.Problems {
		if problem.Code == code && problem.Component == component {
			return true
		}
	}
	return false
}

func TestContextRepositoriesAvailableAndSelected(t *testing.T) {
	root := newDoctorWorkspace(t, "example")
	parent := filepath.Dir(root)
	for _, name := range []string{"frontend", "infra"} {
		if err := os.Mkdir(filepath.Join(parent, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("omitido sem registros", func(t *testing.T) {
		if got := Context(root, nil); got.Repositories != nil {
			t.Fatalf("repositories = %#v", got.Repositories)
		}
	})

	registerRepos(t, root,
		RepositoryEntry{Name: "frontend", Path: "../frontend"},
		RepositoryEntry{Name: "infra", Path: "../infra"},
	)

	t.Run("listados como disponiveis sem selecao", func(t *testing.T) {
		got := Context(root, nil)
		if len(got.Repositories) != 2 {
			t.Fatalf("repositories = %#v", got.Repositories)
		}
		for _, repository := range got.Repositories {
			if repository.Selected {
				t.Fatalf("selecionado sem pedido explícito: %#v", repository)
			}
		}
	})

	t.Run("selecao nominal", func(t *testing.T) {
		got := ContextWithRepositories(root, []string{"frontend"}, nil)
		if len(got.Repositories) != 2 || !got.Repositories[0].Selected || got.Repositories[1].Selected {
			t.Fatalf("seleção = %#v", got.Repositories)
		}
	})

	t.Run("nome desconhecido nao produz relatorio parcial", func(t *testing.T) {
		got := ContextWithRepositories(root, []string{"fantasma"}, nil)
		if got.Repositories != nil || got.Status != Invalid {
			t.Fatalf("relatório parcial: %#v", got)
		}
		if got.Problems[0].Code != "repository-unknown" {
			t.Fatalf("problemas = %#v", got.Problems)
		}
	})

	t.Run("entrada quebrada nao interrompe as demais", func(t *testing.T) {
		registerRepos(t, root,
			RepositoryEntry{Name: "frontend", Path: "../frontend"},
			RepositoryEntry{Name: "sumido", Path: "../nao-existe"},
		)
		got := Context(root, nil)
		if len(got.Repositories) != 1 || got.Repositories[0].Name != "frontend" {
			t.Fatalf("repositories = %#v", got.Repositories)
		}
		if got.Problems[0].Code != "repository-invalid" || got.Status != Invalid {
			t.Fatalf("problemas = %#v status = %s", got.Problems, got.Status)
		}
	})
}

func TestFindRootRequiresManifest(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "source", "knowledge", "deep")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ok := FindRoot(nested); ok {
		t.Fatal("knowledge sem manifesto foi aceito")
	}
	if err := os.Mkdir(filepath.Join(root, "knowledge"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, start := range []string{root, nested, filepath.Join(root, "knowledge")} {
		if got, ok := FindRoot(start); !ok || got != canonical(root) {
			t.Errorf("FindRoot(%s) = %s, %v", start, got, ok)
		}
	}
}
