package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctorHealthyAndOutdatedManifest(t *testing.T) {
	t.Run("criado por init", func(t *testing.T) {
		got := Doctor(newDoctorWorkspace(t, "example"), fakeInspect(nil), allowAccess)
		if got.Status != Healthy || len(got.Checks) != 10 {
			t.Fatalf("diagnóstico = %#v", got)
		}
		assertCheck(t, got, "manifest", Pass)
		assertCheck(t, got, "manifest-version", Pass)
	})
	for _, version := range []string{"", `,"version":1`} {
		t.Run("formato anterior"+version, func(t *testing.T) {
			root := newDoctorWorkspace(t, "example")
			writeManifest(t, root, `{"name":"example","source":"../source"`+version+`}`)
			got := Doctor(root, fakeInspect(nil), allowAccess)
			for _, id := range []string{"manifest", "manifest-version", "manifest-paths"} {
				if check := byID(got, id); check.Severity != Error || !strings.Contains(check.Correction, "cerne migrate") {
					t.Fatalf("%s = %#v", id, check)
				}
			}
		})
	}

	t.Run("external source", func(t *testing.T) {
		root := newDoctorWorkspace(t, "example")
		external := filepath.Join(filepath.Dir(root), "external-source")
		if err := os.Mkdir(external, 0o755); err != nil {
			t.Fatal(err)
		}
		source := filepath.ToSlash(mustRel(t, filepath.Join(root, "knowledge"), external))
		writeManifest(t, root, fmt.Sprintf(`{"name":"example","version":2,"repositories":[{"name":"source","path":%q,"primary":true}]}`, source))
		got := Doctor(root, fakeInspect(nil), allowAccess)
		if got.Status != Healthy {
			t.Fatalf("diagnóstico = %#v", got)
		}
	})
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
			writeManifest(t, root, `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true}]} {"extra":true}`)
			return fakeInspect(nil), allowAccess
		},
		"invalid name": func(t *testing.T, root string) (GitInspect, AccessCheck) {
			writeManifest(t, root, `{"name":"bad/name","version":2,"repositories":[{"name":"source","path":"../source","primary":true}]}`)
			return fakeInspect(nil), allowAccess
		},
		"source symlink": func(t *testing.T, root string) (GitInspect, AccessCheck) {
			if err := os.RemoveAll(filepath.Join(root, "source")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), filepath.Join(root, "source")); err != nil {
				t.Skip(err)
			}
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
		"shared common dir": func(t *testing.T, root string) (GitInspect, AccessCheck) {
			common := filepath.Join(root, "common.git")
			return fakeInspect(map[string]RepositoryFacts{
				filepath.Join(root, "knowledge"): {WorktreeRoot: filepath.Join(root, "knowledge"), CommonDir: common},
				filepath.Join(root, "source"):    {WorktreeRoot: filepath.Join(root, "source"), CommonDir: common},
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
			if got.Status != Invalid || len(got.Checks) != 10 {
				t.Fatalf("diagnóstico = %#v", got)
			}
			if !hasSeverity(got, Error) {
				t.Fatalf("nenhum erro em %#v", got)
			}
		})
	}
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
	for _, version := range []string{`"2"`, `2.0`, `null`, `3`} {
		t.Run(version, func(t *testing.T) {
			root := newDoctorWorkspace(t, "example")
			writeManifest(t, root, `{"name":"example","repositories":[{"name":"source","path":"../source","primary":true}],"version":`+version+`}`)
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
		writeManifest(t, root, `{"name":"other","version":2,"repositories":[{"name":"source","path":"../source","primary":true}]}`)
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
		writeManifest(t, root, `{"name":"other","version":2,"repositories":[{"name":"source","path":"../missing","primary":true}]}`)
		got := Doctor(root, fakeInspect(nil), allowAccess)
		assertCheck(t, got, "manifest", Warning)
		assertCheck(t, got, "manifest-paths", Error)
		if got.Status != Invalid || len(got.Checks) != 10 {
			t.Fatalf("diagnóstico = %#v", got)
		}
	})
}

func TestDoctorWorkflowStates(t *testing.T) {
	root := newDoctorWorkspace(t, "example")
	writeManifest(t, root, `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true}],"workflow":{"provider":"alpha"}}`)
	definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
	resolve := func(string) (WorkflowDefinition, error) { return definition, nil }

	definition.Available = false
	got := DoctorWithWorkflow(root, fakeInspect(nil), allowAccess, resolve)
	assertCheck(t, got, "workflow", Warning)
	if got.Status != Warnings || len(got.Checks) != 11 {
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
			writeManifest(t, root, `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true}],"workflow":`+test.workflow+`}`)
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

func TestReadManifestRepositoriesField(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    []RepositoryEntry
		invalid bool
	}{
		{name: "ausente", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true}]}`},
		{name: "sem version", content: `{"name":"example","repositories":[{"name":"source","path":"../source","primary":true}]}`, invalid: true},
		{
			name:    "ordem preservada",
			content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"zeta","path":"../z"},{"name":"alfa","path":"../a"}]}`,
			want:    []RepositoryEntry{{Name: "zeta", Path: "../z"}, {Name: "alfa", Path: "../a"}},
		},
		{
			name:    "caminho inexistente continua valido",
			content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"sumido","path":"../nao-existe"}]}`,
			want:    []RepositoryEntry{{Name: "sumido", Path: "../nao-existe"}},
		},
		{name: "nao array", content: `{"name":"example","version":2,"repositories":{"a":"../a"}}`, invalid: true},
		{name: "entrada nao objeto", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},"../a"]}`, invalid: true},
		{name: "name ausente", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"path":"../a"}]}`, invalid: true},
		{name: "name vazio", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"","path":"../a"}]}`, invalid: true},
		{name: "name invalido", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"com espaco","path":"../a"}]}`, invalid: true},
		{name: "name duplicado", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"a","path":"../a"},{"name":"a","path":"../b"}]}`, invalid: true},
		{name: "name reservado source", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"source","path":"../a"}]}`, invalid: true},
		{name: "name reservado knowledge", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"knowledge","path":"../a"}]}`, invalid: true},
		{name: "path ausente", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"a"}]}`, invalid: true},
		{name: "path vazio", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"a","path":""}]}`, invalid: true},
		{name: "origem declarada", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"a","path":"../a","origin":"https://example.com/a.git"}]}`, want: []RepositoryEntry{{Name: "a", Path: "../a", Origin: "https://example.com/a.git"}}},
		{name: "origem reprovada continua legivel", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true,"origin":"ext::sh"}]}`},
		{name: "principal false e adicional", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"a","path":"../a","primary":false}]}`, want: []RepositoryEntry{{Name: "a", Path: "../a"}}},
		{name: "source no topo", content: `{"name":"example","version":2,"source":"../source","repositories":[{"name":"source","path":"../source","primary":true}]}`, invalid: true},
		{name: "sem lista", content: `{"name":"example","version":2}`, invalid: true},
		{name: "lista vazia", content: `{"name":"example","version":2,"repositories":[]}`, invalid: true},
		{name: "sem principal", content: `{"name":"example","version":2,"repositories":[{"name":"a","path":"../a"}]}`, invalid: true},
		{name: "dois principais", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"source","path":"../b","primary":true}]}`, invalid: true},
		{name: "principal com outro nome", content: `{"name":"example","version":2,"repositories":[{"name":"app","path":"../source","primary":true}]}`, invalid: true},
		{name: "primary nao booleano", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":"true"}]}`, invalid: true},
		{name: "primary null", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},{"name":"a","path":"../a","primary":null}]}`, invalid: true},
		{name: "origin nao textual", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true,"origin":1}]}`, invalid: true},
		{name: "origin null", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true,"origin":null}]}`, invalid: true},
		{name: "entrada null", content: `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true},null]}`, invalid: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			root := newDoctorWorkspace(t, "example")
			writeManifest(t, root, testCase.content)
			data, err := readManifest(filepath.Join(root, "knowledge", "cerne.json"))
			if testCase.invalid {
				if err == nil {
					t.Fatalf("manifesto inválido aceito: %#v", data.Repositories)
				}
				return
			}
			if err != nil {
				t.Fatalf("manifesto válido recusado: %v", err)
			}
			if len(data.Repositories) != len(testCase.want) {
				t.Fatalf("repositories = %#v, quer %#v", data.Repositories, testCase.want)
			}
			for i, entry := range testCase.want {
				if data.Repositories[i] != entry {
					t.Fatalf("repositories[%d] = %#v, quer %#v", i, data.Repositories[i], entry)
				}
			}
		})
	}
}

func TestDoctorReportsRegisteredRepositories(t *testing.T) {
	root := newDoctorWorkspace(t, "example")
	parent := filepath.Dir(root)
	if err := os.Mkdir(filepath.Join(parent, "frontend"), 0o755); err != nil {
		t.Fatal(err)
	}
	registerRepos(t, root,
		RepositoryEntry{Name: "frontend", Path: "../../frontend"},
		RepositoryEntry{Name: "sumido", Path: "../../nao-existe"},
	)

	got := Doctor(root, fakeInspect(nil), allowAccess)

	var checks []CheckResult
	for _, check := range got.Checks {
		if check.ID == "repository" {
			checks = append(checks, check)
		}
	}
	if len(checks) != 2 {
		t.Fatalf("checks de repositório = %#v", checks)
	}
	if checks[0].Target != "frontend" || checks[0].Code != "found" || checks[0].Severity != Pass {
		t.Fatalf("entrada sã = %#v", checks[0])
	}
	// FR-028: o laço continua após a entrada inválida, e FR-027 exige nome e caminho afetados.
	if checks[1].Target != "sumido" || checks[1].Code != "missing" || checks[1].Severity != Error {
		t.Fatalf("entrada quebrada = %#v", checks[1])
	}
	if got.Status != Invalid {
		t.Fatalf("status = %s, quer invalid", got.Status)
	}
}

func TestDoctorWithoutRegisteredRepositoriesKeepsCheckCount(t *testing.T) {
	root := newDoctorWorkspace(t, "example")
	got := Doctor(root, fakeInspect(nil), allowAccess)
	for _, check := range got.Checks {
		if check.ID == "repository" {
			t.Fatalf("check de repositório em workspace sem registros: %#v", check)
		}
	}
	if len(got.Checks) != 10 {
		t.Fatalf("contagem de checks alterada: %d", len(got.Checks))
	}
}
