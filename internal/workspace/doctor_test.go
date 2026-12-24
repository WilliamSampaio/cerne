package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// baseDoctorChecks é a quantidade de checks sem workflow declarado e sem repositórios registrados.
const baseDoctorChecks = 9

func TestDoctorHealthyAndOutdatedManifest(t *testing.T) {
	t.Run("criado por init", func(t *testing.T) {
		got := Doctor(newDoctorWorkspace(t, "example"), fakeInspect(nil), allowAccess)
		if got.Status != Healthy || len(got.Checks) != baseDoctorChecks {
			t.Fatalf("diagnóstico = %#v", got)
		}
		assertCheck(t, got, "manifest", Pass)
		assertCheck(t, got, "manifest-version", Pass)
	})
	for _, content := range []string{
		`{"name":"example","source":"../source"}`,
		`{"name":"example","source":"../source","version":1}`,
		`{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true}]}`,
	} {
		t.Run("formato anterior", func(t *testing.T) {
			root := newDoctorWorkspace(t, "example")
			writeManifest(t, root, content)
			got := Doctor(root, fakeInspect(nil), allowAccess)
			for _, id := range []string{"manifest", "manifest-version", "manifest-paths"} {
				if check := byID(got, id); check.Severity != Error || !strings.Contains(check.Correction, "formato 3") {
					t.Fatalf("%s = %#v", id, check)
				}
			}
		})
	}
}

func TestDoctorNamesTheRejectedField(t *testing.T) {
	root := newDoctorWorkspace(t, "example")
	writeManifest(t, root, `{"name":"example","version":3,"repositories":[{"name":"app","primary":true}]}`)
	got := Doctor(root, fakeInspect(nil), allowAccess)
	if check := byID(got, "manifest"); check.Code != "field-rejected" || check.Target != "repositories[0].primary" || check.Severity != Error {
		t.Fatalf("manifest = %#v", check)
	}
}

func TestDoctorBlockingFailures(t *testing.T) {
	cases := map[string]func(*testing.T, string) (GitInspect, AccessCheck){
		"missing manifest": func(t *testing.T, root string) (GitInspect, AccessCheck) {
			if err := os.Remove(filepath.Join(root, "knowledge", "cerne.json")); err != nil {
				t.Fatal(err)
			}
			return fakeInspect(nil), allowAccess
		},
		"malformed manifest": func(t *testing.T, root string) (GitInspect, AccessCheck) {
			writeManifest(t, root, `{`)
			return fakeInspect(nil), allowAccess
		},
		"extra manifest content": func(t *testing.T, root string) (GitInspect, AccessCheck) {
			writeManifest(t, root, `{"name":"example","version":3,"repositories":[]} {"extra":true}`)
			return fakeInspect(nil), allowAccess
		},
		"invalid name": func(t *testing.T, root string) (GitInspect, AccessCheck) {
			writeManifest(t, root, `{"name":"bad/name","version":3,"repositories":[]}`)
			return fakeInspect(nil), allowAccess
		},
		"missing required directory": func(t *testing.T, root string) (GitInspect, AccessCheck) {
			if err := os.RemoveAll(filepath.Join(root, "knowledge", "product")); err != nil {
				t.Fatal(err)
			}
			return fakeInspect(nil), allowAccess
		},
		"ancestor git": func(t *testing.T, root string) (GitInspect, AccessCheck) {
			return fakeInspect(map[string]RepositoryFacts{
				filepath.Join(root, "knowledge"): {WorktreeRoot: root, CommonDir: filepath.Join(root, ".git")},
			}), allowAccess
		},
		"access denied": func(t *testing.T, root string) (GitInspect, AccessCheck) {
			return fakeInspect(nil), func(string) AccessResult {
				return AccessResult{Read: AccessAllowed, Write: AccessDenied}
			}
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			root := newDoctorWorkspace(t, "example")
			inspect, access := setup(t, root)
			got := Doctor(root, inspect, access)
			if got.Status != Invalid || len(got.Checks) != baseDoctorChecks {
				t.Fatalf("diagnóstico = %#v", got)
			}
		})
	}
}

func TestDoctorChecksEveryRepositoryPair(t *testing.T) {
	t.Run("histórico compartilhado", func(t *testing.T) {
		root := newDoctorWorkspace(t, "example")
		for _, name := range []string{"app", "api"} {
			mkRepo(t, root, name)
		}
		registerRepos(t, root, RepositoryEntry{Name: "app"}, RepositoryEntry{Name: "api"})
		common := filepath.Join(root, "common.git")
		got := Doctor(root, fakeInspect(map[string]RepositoryFacts{
			filepath.Join(root, "app"): {WorktreeRoot: filepath.Join(root, "app"), CommonDir: common},
			filepath.Join(root, "api"): {WorktreeRoot: filepath.Join(root, "api"), CommonDir: common},
		}), allowAccess)
		assertCheck(t, got, "git-independence", Error)
	})
	t.Run("um repositório contém outro", func(t *testing.T) {
		root, parent := newRepoWorkspace(t)
		mkRepo(t, parent, "mono/inner")
		registerRepos(t, root, RepositoryEntry{Name: "mono", Path: "../mono"}, RepositoryEntry{Name: "inner", Path: "../mono/inner"})
		got := Doctor(root, fakeInspect(nil), allowAccess)
		assertCheck(t, got, "versioning-isolation", Error)
	})
}

func TestSamePathUsesFilesystemIdentity(t *testing.T) {
	parent := t.TempDir()
	upper := filepath.Join(parent, "Source")
	lower := filepath.Join(parent, "source")
	if err := os.Mkdir(upper, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lower, 0o755); err != nil {
		t.Skip("sistema de arquivos não diferencia maiúsculas de minúsculas")
	}
	if samePath(upper, lower) {
		t.Fatal("diretórios distintos foram considerados iguais")
	}
}

func TestDoctorRejectsInvalidManifestVersions(t *testing.T) {
	for _, version := range []string{`"3"`, `3.0`, `null`, `4`} {
		t.Run(version, func(t *testing.T) {
			root := newDoctorWorkspace(t, "example")
			writeManifest(t, root, `{"name":"example","repositories":[],"version":`+version+`}`)
			got := Doctor(root, fakeInspect(nil), allowAccess)
			assertCheck(t, got, "manifest-version", Error)
			if got.Status != Invalid {
				t.Fatalf("status = %s", got.Status)
			}
		})
	}
}

func TestDoctorWarningsAndPrecedence(t *testing.T) {
	t.Run("name differs", func(t *testing.T) {
		root := newDoctorWorkspace(t, "example")
		writeManifest(t, root, `{"name":"other","version":3,"repositories":[]}`)
		got := Doctor(root, fakeInspect(nil), allowAccess)
		assertCheck(t, got, "manifest", Warning)
		if got.Status != Warnings {
			t.Fatalf("status = %s", got.Status)
		}
	})

	t.Run("access unknown", func(t *testing.T) {
		root := newDoctorWorkspace(t, "example")
		got := Doctor(root, fakeInspect(nil), func(string) AccessResult {
			return AccessResult{Read: AccessAllowed, Write: AccessUnknown}
		})
		assertCheck(t, got, "permissions", Warning)
		if got.Status != Warnings {
			t.Fatalf("status = %s", got.Status)
		}
	})

	t.Run("error beats warning", func(t *testing.T) {
		root := newDoctorWorkspace(t, "example")
		writeManifest(t, root, `{"name":"other","version":3,"repositories":[{"name":"gone","path":"../gone"}]}`)
		got := Doctor(root, fakeInspect(nil), allowAccess)
		assertCheck(t, got, "manifest", Warning)
		if got.Status != Invalid {
			t.Fatalf("diagnóstico = %#v", got)
		}
	})
}

func TestDoctorWorkflowStates(t *testing.T) {
	root := newDoctorWorkspace(t, "example")
	writeManifest(t, root, `{"name":"example","version":3,"repositories":[],"workflow":{"provider":"alpha"}}`)
	definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
	resolve := func(string) (WorkflowDefinition, error) { return definition, nil }

	definition.Available = false
	got := DoctorWithWorkflow(root, fakeInspect(nil), allowAccess, resolve)
	assertCheck(t, got, "workflow", Warning)
	if got.Status != Warnings || len(got.Checks) != baseDoctorChecks+1 {
		t.Fatalf("diagnóstico=%#v", got)
	}

	definition.Available = true
	if err := definition.Setup(filepath.Join(root, "knowledge")); err != nil {
		t.Fatal(err)
	}
	got = DoctorWithWorkflow(root, fakeInspect(nil), allowAccess, resolve)
	assertCheck(t, got, "workflow", Pass)
	if got.Status != Healthy {
		t.Fatalf("status=%s", got.Status)
	}

	definition.Available = false
	got = DoctorWithWorkflow(root, fakeInspect(nil), allowAccess, resolve)
	assertCheck(t, got, "workflow", Warning)
}

func TestDoctorAcceptsWorkflowWithoutTopLevelSpecs(t *testing.T) {
	definition := readyDefinition("beta", "beta/specs", "beta", "beta/config.yaml")
	base, _, err := InitWithWorkflow(t.TempDir(), "example", definition, fakeInitRepository)
	if err != nil {
		t.Fatal(err)
	}
	accessExisting := func(path string) AccessResult {
		if _, err := os.Stat(path); err != nil {
			return AccessResult{Read: AccessDenied, Write: AccessDenied}
		}
		return allowAccess(path)
	}
	got := DoctorWithWorkflow(filepath.Dir(base.KnowledgePath), fakeInspect(nil), accessExisting, func(string) (WorkflowDefinition, error) { return definition, nil })
	if got.Status != Healthy {
		t.Fatalf("diagnóstico=%#v", got)
	}
}

func TestDoctorRejectsMalformedUnknownPartialAndNestedGitWorkflow(t *testing.T) {
	for _, test := range []struct {
		name, workflow string
		prepare        func(*testing.T, string)
		resolve        WorkflowResolver
	}{
		{"malformed", `{"provider":""}`, nil, func(string) (WorkflowDefinition, error) { return WorkflowDefinition{}, errors.New("unknown") }},
		{"unknown", `{"provider":"other"}`, nil, func(string) (WorkflowDefinition, error) { return WorkflowDefinition{}, errors.New("unknown") }},
		{"partial", `{"provider":"alpha"}`, func(t *testing.T, knowledge string) {
			if err := os.Mkdir(filepath.Join(knowledge, ".alpha"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, func(string) (WorkflowDefinition, error) {
			return readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json"), nil
		}},
		{"nested git", `{"provider":"alpha"}`, func(t *testing.T, knowledge string) {
			definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
			if err := definition.Setup(knowledge); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(knowledge, ".alpha", "nested", ".git"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, func(string) (WorkflowDefinition, error) {
			return readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json"), nil
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := newDoctorWorkspace(t, "example")
			writeManifest(t, root, `{"name":"example","version":3,"repositories":[],"workflow":`+test.workflow+`}`)
			if test.prepare != nil {
				test.prepare(t, filepath.Join(root, "knowledge"))
			}
			got := DoctorWithWorkflow(root, fakeInspect(nil), allowAccess, test.resolve)
			assertCheck(t, got, "workflow", Error)
			if got.Status != Invalid {
				t.Fatalf("status=%s", got.Status)
			}
		})
	}
}

func newDoctorWorkspace(t *testing.T, name string) string {
	t.Helper()
	parent := t.TempDir()
	result, err := Init(parent, name, func(path string) error {
		return os.Mkdir(filepath.Join(path, ".git"), 0o755)
	})
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(result.KnowledgePath)
}

func writeManifest(t *testing.T, root, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"), []byte(content+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fakeInspect(overrides map[string]RepositoryFacts) GitInspect {
	canonicalOverrides := map[string]RepositoryFacts{}
	for path, facts := range overrides {
		canonicalOverrides[canonical(path)] = facts
	}
	return func(path string) (RepositoryFacts, error) {
		path = canonical(path)
		if facts, ok := canonicalOverrides[path]; ok {
			facts.RequestedRoot = path
			return facts, nil
		}
		return RepositoryFacts{
			RequestedRoot: path,
			WorktreeRoot:  path,
			CommonDir:     filepath.Join(path, ".git"),
		}, nil
	}
}

func allowAccess(string) AccessResult {
	return AccessResult{Read: AccessAllowed, Write: AccessAllowed}
}

func byID(diagnosis Diagnosis, id string) CheckResult {
	for _, check := range diagnosis.Checks {
		if check.ID == id {
			return check
		}
	}
	return CheckResult{}
}

func assertCheck(t *testing.T, diagnosis Diagnosis, id string, severity Severity) {
	t.Helper()
	got := byID(diagnosis, id)
	if got.ID == "" || got.Severity != severity {
		t.Fatalf("%s = %#v, severidade esperada %v", id, got, severity)
	}
}

func hasSeverity(diagnosis Diagnosis, severity Severity) bool {
	for _, check := range diagnosis.Checks {
		if check.Severity == severity {
			return true
		}
	}
	return false
}

func TestDoctorReportsRegisteredRepositories(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	mkRepo(t, root, "app")
	mkRepo(t, parent, "frontend")
	absolute := mkRepo(t, t.TempDir(), "far")
	registerRepos(t, root,
		RepositoryEntry{Name: "app"},
		RepositoryEntry{Name: "frontend", Path: "../frontend"},
		RepositoryEntry{Name: "sumido", Path: "../nao-existe"},
		RepositoryEntry{Name: "dentro", Path: "knowledge/x"},
		RepositoryEntry{Name: "far", Path: absolute},
	)
	got := Doctor(root, fakeInspect(nil), allowAccess)
	var checks []CheckResult
	for _, check := range got.Checks {
		if check.ID == "repository" {
			checks = append(checks, check)
		}
	}
	want := []struct {
		target, code string
		severity     Severity
	}{
		{"app", "found", Pass}, {"frontend", "found", Pass}, {"sumido", "missing", Error},
		{"dentro", "path-inside", Error}, {"far", "path-not-portable", Warning},
	}
	if len(checks) != len(want) {
		t.Fatalf("checks de repositório = %#v", checks)
	}
	for index, expected := range want {
		if checks[index].Target != expected.target || checks[index].Code != expected.code || checks[index].Severity != expected.severity {
			t.Fatalf("check %d = %#v, quer %v", index, checks[index], expected)
		}
	}
	if got.Status != Invalid || len(got.Checks) != baseDoctorChecks+len(want) {
		t.Fatalf("diagnóstico = %#v", got)
	}
}

func TestDoctorWithoutRepositoriesIsHealthy(t *testing.T) {
	got := Doctor(newDoctorWorkspace(t, "example"), fakeInspect(nil), allowAccess)
	for _, check := range got.Checks {
		if check.ID == "repository" {
			t.Fatalf("check de repositório em workspace sem registros: %#v", check)
		}
	}
	if got.Status != Healthy {
		t.Fatalf("status = %s", got.Status)
	}
}
