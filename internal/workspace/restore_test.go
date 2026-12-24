package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	apiOrigin = "https://example.com/org/api.git"
	webOrigin = "https://example.com/org/web.git"
)

type restoreFixture struct {
	parent, home string
	knowledge    string
	cloned       []string
	plan         *RestorePlan
	failOn       string
	answer       bool
}

func newRestoreFixture(t *testing.T, repositories string) *restoreFixture {
	t.Helper()
	return &restoreFixture{parent: t.TempDir(), home: t.TempDir(), answer: true, knowledge: restoreRepository(t, "knowledge", map[string]string{
		"cerne.json":       `{"name":"example","version":3,"repositories":[` + repositories + `]}`,
		"product/.gitkeep": "", "specs/.gitkeep": "", "decisions/.gitkeep": "",
		"policies/.gitkeep": "", "runs/.gitkeep": "",
	})}
}

func (fixture *restoreFixture) declared(preauthorized bool) *DeclaredOrigins {
	return &DeclaredOrigins{
		Preauthorized: preauthorized,
		Validate: func(origin string) error {
			if strings.HasPrefix(origin, "https://example.com/") {
				return nil
			}
			return errors.New("reprovada")
		},
		Authorize: func(plan RestorePlan) bool {
			fixture.plan = &plan
			return fixture.answer
		},
	}
}

func (fixture *restoreFixture) restore(preauthorized bool) (RestoreResult, error) {
	request := RestoreRequest{KnowledgeOrigin: fixture.knowledge, Declared: fixture.declared(preauthorized)}
	return Restore(fixture.parent, fixture.home, request, restoreInspector, func(origin, destination string) error {
		if origin == fixture.knowledge {
			return copyRestoreTree(origin, destination)
		}
		fixture.cloned = append(fixture.cloned, origin)
		if origin == fixture.failOn {
			return errors.New("SECRET " + origin)
		}
		return os.MkdirAll(filepath.Join(destination, ".git"), 0o755)
	}, nil)
}

func (fixture *restoreFixture) audit(t *testing.T) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(fixture.home, ".cerne", "audit"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("audit = %v, %v", entries, err)
	}
	data := readFileForWorkspaceTest(t, filepath.Join(fixture.home, ".cerne", "audit", entries[0].Name()))
	if containsAny(data, "example.com", "SECRET", fixture.knowledge) {
		t.Fatalf("audit expôs origem: %s", data)
	}
	return data
}

func (fixture *restoreFixture) assertReverted(t *testing.T, err error, code, repository string) {
	t.Helper()
	var failure RestoreFailure
	if !errors.As(err, &failure) || failure.Code != code || failure.Repository != repository || failure.Correction == "" {
		t.Fatalf("falha = %#v, esperado %s/%s", err, code, repository)
	}
	if strings.Contains(err.Error(), "example.com") {
		t.Fatalf("falha expôs origem: %v", err)
	}
	entries, readErr := os.ReadDir(fixture.parent)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("artefatos restantes: %v, %v", entries, readErr)
	}
	if audit := fixture.audit(t); !strings.Contains(audit, `"status": "failed"`) {
		t.Fatalf("audit = %s", audit)
	}
}

func entryJSON(name, path, origin string) string {
	entry := `{"name":"` + name + `"`
	if path != "" {
		entry += `,"path":"` + path + `"`
	}
	if origin != "" {
		entry += `,"origin":"` + origin + `"`
	}
	return entry + "}"
}

func TestRestoreClonesRepositoriesWithOriginAndNoPath(t *testing.T) {
	fixture := newRestoreFixture(t, strings.Join([]string{
		entryJSON("api", "", apiOrigin),
		entryJSON("web", "", webOrigin),
		entryJSON("infra", "", ""),
		entryJSON("tools", "../tools", webOrigin),
	}, ","))
	result, err := fixture.restore(false)
	if err != nil {
		t.Fatal(err)
	}
	want := &RestorePlan{WorkspaceName: "example", Clones: []PlannedClone{
		{Name: "api", Origin: apiOrigin, Destination: "api"}, {Name: "web", Origin: webOrigin, Destination: "web"},
	}}
	if !reflect.DeepEqual(fixture.plan, want) || !reflect.DeepEqual(fixture.cloned, []string{apiOrigin, webOrigin}) {
		t.Fatalf("plano = %#v, clones = %v", fixture.plan, fixture.cloned)
	}
	root := filepath.Join(fixture.parent, "example")
	if len(result.Repositories) != 2 || !samePath(result.Repositories[0].Path, filepath.Join(root, "api")) || !samePath(result.Repositories[1].Path, filepath.Join(root, "web")) {
		t.Fatalf("repositórios = %#v", result.Repositories)
	}
	if len(result.Missing) != 2 || result.Missing[0].Name != "infra" || result.Missing[1].Name != "tools" {
		t.Fatalf("faltando = %#v", result.Missing)
	}
	if pathExists(filepath.Join(root, "source")) {
		t.Fatal("restore criou a pasta source")
	}
	audit := fixture.audit(t)
	for _, required := range []string{`"interactive-confirmation"`, `"name": "web"`, `"status": "succeeded"`} {
		if !strings.Contains(audit, required) {
			t.Fatalf("audit sem %s: %s", required, audit)
		}
	}
}

func TestRestoreWithoutClonesDoesNotAsk(t *testing.T) {
	fixture := newRestoreFixture(t, entryJSON("infra", "", ""))
	result, err := fixture.restore(false)
	if err != nil || fixture.plan != nil || len(fixture.cloned) != 0 || len(result.Missing) != 1 {
		t.Fatalf("%#v, %#v, %v", result, fixture.plan, err)
	}
}

func TestRestorePreauthorizedAudit(t *testing.T) {
	fixture := newRestoreFixture(t, entryJSON("api", "", apiOrigin))
	if _, err := fixture.restore(true); err != nil {
		t.Fatal(err)
	}
	if audit := fixture.audit(t); !strings.Contains(audit, `"restore --use-declared-origins"`) {
		t.Fatalf("audit = %s", audit)
	}
}

func TestRestoreRefusesBeforeCloningCode(t *testing.T) {
	for name, test := range map[string]struct{ repositories, code, repository string }{
		"origem com credencial": {entryJSON("api", "", "https://u:p@example.org/x"), "declared-origin-invalid", "api"},
		"origem ext":            {entryJSON("api", "", apiOrigin) + "," + entryJSON("web", "", "ext::sh -c x"), "declared-origin-invalid", "web"},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newRestoreFixture(t, test.repositories)
			_, err := fixture.restore(true)
			fixture.assertReverted(t, err, test.code, test.repository)
			if fixture.plan != nil || len(fixture.cloned) != 0 {
				t.Fatalf("plano %#v ou clones %v antes da recusa", fixture.plan, fixture.cloned)
			}
		})
	}
}

func TestRestoreDeclineAndFailureRollBack(t *testing.T) {
	repositories := entryJSON("api", "", apiOrigin) + "," + entryJSON("web", "", webOrigin)
	t.Run("recusa", func(t *testing.T) {
		fixture := newRestoreFixture(t, repositories)
		fixture.answer = false
		_, err := fixture.restore(false)
		fixture.assertReverted(t, err, "restore-declined", "")
		if len(fixture.cloned) != 0 || !strings.Contains(fixture.audit(t), `"declined"`) {
			t.Fatalf("clones = %v, audit = %s", fixture.cloned, fixture.audit(t))
		}
	})
	t.Run("falha no segundo clone", func(t *testing.T) {
		fixture := newRestoreFixture(t, repositories)
		fixture.failOn = webOrigin
		_, err := fixture.restore(true)
		fixture.assertReverted(t, err, "repository-clone-failed", "web")
		if len(fixture.cloned) != 2 || !strings.Contains(fixture.audit(t), `"failure": "clone-failed"`) {
			t.Fatalf("clones = %v, audit = %s", fixture.cloned, fixture.audit(t))
		}
	})
	t.Run("staging substituído é preservado", func(t *testing.T) {
		fixture := newRestoreFixture(t, repositories)
		request := RestoreRequest{KnowledgeOrigin: fixture.knowledge, Declared: &DeclaredOrigins{
			Validate: func(string) error { return nil },
			Authorize: func(RestorePlan) bool {
				matches, _ := filepath.Glob(filepath.Join(fixture.parent, ".cerne-restore-*"))
				if len(matches) != 1 {
					t.Fatalf("staging = %v", matches)
				}
				if err := os.Rename(matches[0], filepath.Join(fixture.parent, "movido")); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(matches[0], 0o700); err != nil {
					t.Fatal(err)
				}
				return false
			},
		}}
		_, err := Restore(fixture.parent, fixture.home, request, restoreInspector, copyRestoreTree, nil)
		var failure RestoreFailure
		if !errors.As(err, &failure) || failure.Code != "cleanup-failed" {
			t.Fatalf("falha = %#v", err)
		}
		if matches, _ := filepath.Glob(filepath.Join(fixture.parent, ".cerne-restore-*")); len(matches) != 1 {
			t.Fatal("objeto concorrente removido")
		}
	})
}

func TestRestoreRefusesOutdatedKnowledge(t *testing.T) {
	for _, content := range []string{`{"name":"example","source":"../source"}`, `{"name":"example","version":2,"repositories":[]}`} {
		fixture := newRestoreFixture(t, "")
		if err := os.WriteFile(filepath.Join(fixture.knowledge, "cerne.json"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := fixture.restore(true)
		fixture.assertReverted(t, err, "manifest-outdated", "")
		if len(fixture.cloned) != 0 {
			t.Fatalf("clones = %v", fixture.cloned)
		}
	}
}

func TestRestorePreservesExistingDestination(t *testing.T) {
	fixture := newRestoreFixture(t, "")
	target := filepath.Join(fixture.parent, "example")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(target, "theirs")
	if err := os.WriteFile(marker, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := fixture.restore(true)
	var failure RestoreFailure
	if !errors.As(err, &failure) || failure.Code != "destination-exists" {
		t.Fatalf("falha = %#v", err)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "keep" {
		t.Fatalf("destino existente foi alterado: %q, %v", data, err)
	}
	assertNoRestoreStaging(t, fixture.parent)
}

func TestRestoreRollsBackPromotionWhenFinalAuditCannotPersist(t *testing.T) {
	fixture := newRestoreFixture(t, entryJSON("api", "", apiOrigin))
	original := replaceRestoreAudit
	replaceRestoreAudit = func(temp, target string) error {
		data, err := os.ReadFile(temp)
		if err == nil && strings.Contains(string(data), `"status": "succeeded"`) {
			return errors.New("injected final audit failure")
		}
		return atomicReplaceFile(temp, target)
	}
	t.Cleanup(func() { replaceRestoreAudit = original })

	_, err := fixture.restore(true)
	if err == nil || pathExists(filepath.Join(fixture.parent, "example")) {
		t.Fatalf("falha final deveria reverter root: %v", err)
	}
	if audit := fixture.audit(t); !strings.Contains(audit, `"status": "started"`) {
		t.Fatalf("audit deveria preservar o último estado durável: %s", audit)
	}
}

func TestRestorePreservesPendingWorkflowWithoutExecutingProvider(t *testing.T) {
	fixture := newRestoreFixture(t, "")
	manifest := `{"name":"example","version":3,"repositories":[],"workflow":{"provider":"speckit"}}`
	if err := os.WriteFile(filepath.Join(fixture.knowledge, "cerne.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(fixture.knowledge, "specs", ".gitkeep")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(fixture.knowledge, "specs")); err != nil {
		t.Fatal(err)
	}
	called := false
	resolve := func(provider string) (WorkflowDefinition, error) {
		return WorkflowDefinition{Provider: provider, Executor: "specify", CanonicalSpecs: "specs", OwnedRoot: ".specify", Marker: ".specify/init-options.json", Available: true, Setup: func(string) error { called = true; return nil }}, nil
	}
	request := RestoreRequest{KnowledgeOrigin: fixture.knowledge, Declared: fixture.declared(true)}
	if _, err := Restore(fixture.parent, fixture.home, request, restoreInspector, copyRestoreTree, resolve); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("restore executou provider de workflow")
	}
}

func TestCleanupOwnedRestoreRejectsReplacedIdentity(t *testing.T) {
	parent := t.TempDir()
	target := filepath.Join(parent, ".cerne-restore-owned")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	owned, err := restorePathIdentity(target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(target, filepath.Join(parent, "retained-owned-object")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(target, "concurrent")
	if err := os.WriteFile(marker, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupOwnedRestore(target, parent, ".cerne-restore-", owned); err == nil {
		t.Fatal("cleanup deveria recusar identidade substituída")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("conteúdo concorrente removido: %v", err)
	}
}

func restoreRepository(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range files {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func copyRestoreTree(origin, destination string) error {
	return filepath.WalkDir(origin, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(origin, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func restoreInspector(path string) (LinkRepositoryFacts, error) {
	root := canonical(path)
	return LinkRepositoryFacts{RequestedPath: root, WorktreeRoot: root, CommonDir: filepath.Join(root, ".git"), HasWorktree: true}, nil
}

func containsAny(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if candidate != "" && strings.Contains(value, candidate) {
			return true
		}
	}
	return false
}

func assertNoRestoreStaging(t *testing.T, parent string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(parent, ".cerne-restore-*"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("staging restante: %v, %v", matches, err)
	}
}
