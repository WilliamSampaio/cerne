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

type declaredFixture struct {
	parent, home string
	knowledge    string
	cloned       []string
	plan         *RestorePlan
	failOn       string
	answer       bool
}

func newDeclaredFixture(t *testing.T, repositories string) *declaredFixture {
	t.Helper()
	return &declaredFixture{parent: t.TempDir(), home: t.TempDir(), answer: true, knowledge: restoreRepository(t, "knowledge", map[string]string{
		"cerne.json":       `{"name":"example","version":2,"repositories":[` + repositories + `]}`,
		"product/.gitkeep": "", "specs/.gitkeep": "", "decisions/.gitkeep": "",
		"policies/.gitkeep": "", "runs/.gitkeep": "",
	})}
}

func (fixture *declaredFixture) restore(mode SourceMode, input string, declared, flag bool) (RestoreResult, error) {
	request := RestoreRequest{KnowledgeOrigin: fixture.knowledge, SourceMode: mode, SourceInput: input}
	if declared {
		request.Declared = &DeclaredOrigins{
			Preauthorized: flag,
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

func (fixture *declaredFixture) audit(t *testing.T) string {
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

func (fixture *declaredFixture) assertReverted(t *testing.T, err error, code, repository string) {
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

func primaryEntry(path, origin string) string {
	return `{"name":"source","path":"` + path + `","primary":true,"origin":"` + origin + `"}`
}

func additionalEntry(name, path, origin string) string {
	entry := `{"name":"` + name + `","path":"` + path + `"`
	if origin != "" {
		entry += `,"origin":"` + origin + `"`
	}
	return entry + "}"
}

func TestRestoreDeclaredClonesAuthorizedPlan(t *testing.T) {
	fixture := newDeclaredFixture(t, primaryEntry("../api", apiOrigin)+","+additionalEntry("web", "../apps/web", webOrigin)+","+additionalEntry("infra", "../infra", ""))
	result, err := fixture.restore(SourceDeclared, "", true, false)
	if err != nil {
		t.Fatal(err)
	}
	want := &RestorePlan{WorkspaceName: "example", Clones: []PlannedClone{
		{Name: "source", Origin: apiOrigin, Destination: "api"}, {Name: "web", Origin: webOrigin, Destination: "apps/web"},
	}}
	if !reflect.DeepEqual(fixture.plan, want) || !reflect.DeepEqual(fixture.cloned, []string{apiOrigin, webOrigin}) {
		t.Fatalf("plano = %#v, clones = %v", fixture.plan, fixture.cloned)
	}
	root := filepath.Join(fixture.parent, "example")
	if !samePath(result.SourcePath, filepath.Join(root, "api")) || len(result.Repositories) != 1 || !samePath(result.Repositories[0].Path, filepath.Join(root, "apps", "web")) {
		t.Fatalf("resultado = %#v", result)
	}
	if len(result.Missing) != 1 || result.Missing[0].Name != "infra" || result.ManifestChanged {
		t.Fatalf("resultado = %#v", result)
	}
	audit := fixture.audit(t)
	for _, required := range []string{`"interactive-confirmation"`, `"source_mode": "declared"`, `"name": "web"`, `"status": "succeeded"`} {
		if !strings.Contains(audit, required) {
			t.Fatalf("audit sem %s: %s", required, audit)
		}
	}
}

func TestRestoreDeclaredOptions(t *testing.T) {
	repositories := primaryEntry("../api", apiOrigin) + "," + additionalEntry("web", "../web", webOrigin)
	t.Run("clone sem flag nao usa origens declaradas", func(t *testing.T) {
		fixture := newDeclaredFixture(t, repositories)
		result, err := fixture.restore(SourceClone, "outra", false, false)
		if err != nil || fixture.plan != nil || !reflect.DeepEqual(fixture.cloned, []string{"outra"}) || len(result.Missing) != 1 {
			t.Fatalf("%#v, %v, %v", result, fixture.cloned, err)
		}
	})
	t.Run("clone com flag inclui somente adicionais", func(t *testing.T) {
		fixture := newDeclaredFixture(t, repositories)
		result, err := fixture.restore(SourceClone, "outra", true, true)
		if err != nil || len(fixture.plan.Clones) != 1 || !reflect.DeepEqual(fixture.cloned, []string{"outra", webOrigin}) || len(result.Missing) != 0 {
			t.Fatalf("%#v, %v, %v", result, fixture.cloned, err)
		}
		if audit := fixture.audit(t); !strings.Contains(audit, `"restore --clone --use-declared-origins"`) {
			t.Fatalf("audit = %s", audit)
		}
	})
	t.Run("source local com flag", func(t *testing.T) {
		fixture := newDeclaredFixture(t, repositories)
		local := restoreRepository(t, "local", nil)
		result, err := fixture.restore(SourceLocal, local, true, true)
		if err != nil || !reflect.DeepEqual(fixture.cloned, []string{webOrigin}) || !samePath(result.SourcePath, local) {
			t.Fatalf("%#v, %v, %v", result, fixture.cloned, err)
		}
	})
	t.Run("principal nao portatil usa source", func(t *testing.T) {
		fixture := newDeclaredFixture(t, primaryEntry("../../fora", apiOrigin)+","+additionalEntry("externo", "../../externo", webOrigin))
		result, err := fixture.restore(SourceDeclared, "", true, false)
		if err != nil || fixture.plan.Clones[0].Destination != "source" || len(fixture.plan.Clones) != 1 || !result.ManifestChanged || len(result.Missing) != 1 {
			t.Fatalf("%#v, %#v, %v", result, fixture.plan, err)
		}
		if data, err := readManifest(filepath.Join(result.KnowledgePath, "cerne.json")); err != nil || data.Source != "../source" || data.SourceOrigin != apiOrigin {
			t.Fatalf("manifesto = %#v, %v", data, err)
		}
	})
}

func TestRestoreDeclaredRefusesBeforeCloningCode(t *testing.T) {
	cases := map[string]struct {
		repositories, code, repository string
	}{
		"principal sem origem":    {`{"name":"source","path":"../api","primary":true}`, "origin-not-declared", ""},
		"origem do principal":     {primaryEntry("../api", "https://u:p@example.com/x"), "declared-origin-invalid", "source"},
		"origem do adicional":     {primaryEntry("../api", apiOrigin) + "," + additionalEntry("web", "../web", "ext::sh -c x"), "declared-origin-invalid", "web"},
		"destinos iguais":         {primaryEntry("../api", apiOrigin) + "," + additionalEntry("web", "../api", webOrigin), "restore-destinations-conflict", "web"},
		"destinos por maiusculas": {primaryEntry("../api", apiOrigin) + "," + additionalEntry("web", "../API", webOrigin), "restore-destinations-conflict", "web"},
		"destino aninhado":        {primaryEntry("../api", apiOrigin) + "," + additionalEntry("web", "../api/web", webOrigin), "restore-destinations-conflict", "web"},
		"destino contem":          {primaryEntry("../apps/api", apiOrigin) + "," + additionalEntry("web", "../apps", webOrigin), "restore-destinations-conflict", "web"},
		"destino knowledge":       {primaryEntry("../api", apiOrigin) + "," + additionalEntry("web", "../Knowledge/x", webOrigin), "restore-destinations-conflict", "web"},
		"principal sob knowledge": {primaryEntry("../knowledge/api", apiOrigin), "source-path-invalid", ""},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			fixture := newDeclaredFixture(t, test.repositories)
			_, err := fixture.restore(SourceDeclared, "", true, true)
			fixture.assertReverted(t, err, test.code, test.repository)
			if fixture.plan != nil || len(fixture.cloned) != 0 {
				t.Fatalf("plano %#v ou clones %v antes da recusa", fixture.plan, fixture.cloned)
			}
		})
	}
}

func TestRestoreDeclaredRefusalAndFailureRollBack(t *testing.T) {
	repositories := primaryEntry("../api", apiOrigin) + "," + additionalEntry("web", "../web", webOrigin)
	t.Run("recusa", func(t *testing.T) {
		fixture := newDeclaredFixture(t, repositories)
		fixture.answer = false
		_, err := fixture.restore(SourceDeclared, "", true, false)
		fixture.assertReverted(t, err, "restore-declined", "")
		if len(fixture.cloned) != 0 || !strings.Contains(fixture.audit(t), `"declined"`) {
			t.Fatalf("clones = %v, audit = %s", fixture.cloned, fixture.audit(t))
		}
	})
	t.Run("falha no segundo clone", func(t *testing.T) {
		fixture := newDeclaredFixture(t, repositories)
		fixture.failOn = webOrigin
		_, err := fixture.restore(SourceDeclared, "", true, true)
		fixture.assertReverted(t, err, "repository-clone-failed", "web")
		if len(fixture.cloned) != 2 || !strings.Contains(fixture.audit(t), `"failure": "clone-failed"`) {
			t.Fatalf("clones = %v, audit = %s", fixture.cloned, fixture.audit(t))
		}
	})
	t.Run("staging substituido e preservado", func(t *testing.T) {
		fixture := newDeclaredFixture(t, repositories)
		request := RestoreRequest{KnowledgeOrigin: fixture.knowledge, SourceMode: SourceDeclared, Declared: &DeclaredOrigins{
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
	fixture := newDeclaredFixture(t, "")
	if err := os.WriteFile(filepath.Join(fixture.knowledge, "cerne.json"), []byte(`{"name":"example","source":"../source"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := fixture.restore(SourceClone, "outra", false, false)
	fixture.assertReverted(t, err, "manifest-outdated", "")
	if len(fixture.cloned) != 0 {
		t.Fatalf("clones = %v", fixture.cloned)
	}
}
