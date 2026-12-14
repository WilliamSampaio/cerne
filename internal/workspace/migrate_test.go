package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const legacyManifest = `{"name":"example","source":"../source","custom":{"keep":true},"repositories":[{"name":"zeta","path":"/srv/z","owner":"ops"},{"name":"alfa","path":"../a"}],"workflow":{"provider":"future"}}`

func legacyWorkspace(t *testing.T, content string) (string, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "example")
	if err := os.MkdirAll(filepath.Join(root, "knowledge", "product"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeManifest(t, root, content)
	return root, filepath.Join(root, "knowledge", "cerne.json")
}

// TestMigrateConvertsWithoutRepositoriesOnDisk usa somente knowledge no disco, como em um clone
// recém-feito em outra máquina.
func TestMigrateConvertsWithoutRepositoriesOnDisk(t *testing.T) {
	for name, version := range map[string]string{"implicita": "", "explicita": `"version":1,`} {
		t.Run(name, func(t *testing.T) {
			root, path := legacyWorkspace(t, `{`+version+legacyManifest[1:])
			result, err := Migrate(filepath.Join(root, "knowledge", "product"))
			if err != nil || !result.Changed || result.ProjectName != "example" {
				t.Fatalf("resultado = %#v, %v", result, err)
			}
			want := `{
  "custom": {
    "keep": true
  },
  "name": "example",
  "repositories": [
    {
      "name": "source",
      "path": "../source",
      "primary": true
    },
    {
      "name": "zeta",
      "owner": "ops",
      "path": "/srv/z"
    },
    {
      "name": "alfa",
      "path": "../a"
    }
  ],
  "version": 2,
  "workflow": {
    "provider": "future"
  }
}
`
			if got := readFileForWorkspaceTest(t, path); got != want {
				t.Fatalf("manifesto:\n%s", got)
			}
			again, err := Migrate(root)
			if err != nil || again.Changed || readFileForWorkspaceTest(t, path) != want {
				t.Fatalf("repetição = %#v, %v", again, err)
			}
		})
	}
}

func TestMigrateRefusalsPreserveManifest(t *testing.T) {
	cases := map[string]struct{ content, code string }{
		"origem presente":       {`{"name":"example","source":"../source","repositories":[{"name":"a","path":"../a","origin":"https://example.com/a"}]}`, "migration-origin-present"},
		"formatos misturados":   {`{"name":"example","source":"../source","repositories":[{"name":"a","path":"../a","primary":true}]}`, "manifest-mixed"},
		"adicional source":      {`{"name":"example","source":"../source","repositories":[{"name":"source","path":"../a"}]}`, "manifest-invalid"},
		"nome duplicado":        {`{"name":"example","source":"../source","repositories":[{"name":"a","path":"../a"},{"name":"a","path":"../b"}]}`, "manifest-invalid"},
		"sem source":            {`{"name":"example"}`, "manifest-invalid"},
		"nome inseguro":         {`{"name":"../x","source":"../source"}`, "manifest-invalid"},
		"json invalido":         {`{`, "manifest-invalid"},
		"null":                  {`null`, "manifest-invalid"},
		"formato 2 invalido":    {`{"name":"example","version":2}`, "manifest-invalid"},
		"versao futura":         {`{"name":"example","version":3}`, "manifest-version-unsupported"},
		"repositories invalido": {`{"name":"example","source":"../source","repositories":{}}`, "manifest-invalid"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			root, path := legacyWorkspace(t, test.content)
			before := readFileForWorkspaceTest(t, path)
			_, err := Migrate(root)
			assertLinkCode(t, err, test.code)
			if readFileForWorkspaceTest(t, path) != before {
				t.Fatal("manifesto alterado")
			}
		})
	}
}

func TestMigrateWriteFailurePreservesManifest(t *testing.T) {
	root, path := legacyWorkspace(t, legacyManifest)
	before := readFileForWorkspaceTest(t, path)
	original := replaceManifestFile
	replaceManifestFile = func(string, string) error { return errors.New("falha simulada") }
	t.Cleanup(func() { replaceManifestFile = original })
	_, err := Migrate(root)
	assertLinkCode(t, err, "manifest-update-failed")
	if readFileForWorkspaceTest(t, path) != before {
		t.Fatal("manifesto alterado")
	}
}

// TestCommandsRefuseOutdatedManifest cobre FR-003: nenhum comando além da conversão lê o formato 1.
func TestCommandsRefuseOutdatedManifest(t *testing.T) {
	root, path := legacyWorkspace(t, `{"name":"example","source":"../source"}`)
	before := readFileForWorkspaceTest(t, path)
	inspect := fakeLinkInspect(nil, nil)
	_, err := Link(root, LinkRequest{SourceInput: root, Replace: true}, inspect)
	assertLinkCode(t, err, "manifest-outdated")
	_, err = AddRepository(root, AddRepositoryRequest{Name: "a", PathInput: root}, inspect)
	assertLinkCode(t, err, "manifest-outdated")
	_, err = RemoveRepository(root, "a")
	assertLinkCode(t, err, "manifest-outdated")
	_, err = UnsetOrigin(root, "source")
	assertLinkCode(t, err, "manifest-outdated")
	var status StatusFailure
	if _, err := CurrentStatus(root, nil); !errors.As(err, &status) || status.Code != "manifest-outdated" {
		t.Fatalf("status = %#v", err)
	}
	var workflow WorkflowFailure
	if _, err := SetupWorkflow(root, nil); !errors.As(err, &workflow) || workflow.Code != "manifest-outdated" {
		t.Fatalf("workflow = %#v", err)
	}
	if report := Context(root, nil); report.Status != Invalid || !hasContextProblem(report, "manifest-outdated", "manifest") {
		t.Fatalf("context = %#v", report)
	}
	if readFileForWorkspaceTest(t, path) != before {
		t.Fatal("manifesto alterado")
	}
}

func assertLinkCode(t *testing.T, err error, code string) {
	t.Helper()
	var failure LinkFailure
	if !errors.As(err, &failure) || failure.Code != code || failure.Correction == "" {
		t.Fatalf("erro = %#v, esperado %s", err, code)
	}
}
