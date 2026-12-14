package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetAndUnsetOrigin(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	inspect := fakeLinkInspect(nil, nil)
	if _, err := AddRepository(root, AddRepositoryRequest{Name: "frontend", PathInput: mkRepo(t, parent, "frontend")}, inspect); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "knowledge", "cerne.json")
	origin := "git@example.com:org/a.git"
	read := func(string) (string, error) { return origin, nil }
	accept := func(string) error { return nil }

	for _, name := range []string{"source", "frontend"} {
		origin = "git@example.com:org/a.git"
		result, err := SetOrigin(root, name, inspect, read, accept)
		if err != nil || !result.Changed || result.Name != name || result.ProjectName != "example" {
			t.Fatalf("set %s = %#v, %v", name, result, err)
		}
		before := readFileForWorkspaceTest(t, path)
		if result, err = SetOrigin(root, name, inspect, read, accept); err != nil || result.Changed || readFileForWorkspaceTest(t, path) != before {
			t.Fatalf("repetição %s = %#v, %v", name, result, err)
		}
		origin = "https://example.com/novo.git"
		if result, err = SetOrigin(root, name, inspect, read, accept); err != nil || !result.Changed {
			t.Fatalf("atualização %s = %#v, %v", name, result, err)
		}
	}
	data, err := readManifest(path)
	if err != nil || data.SourceOrigin != origin || data.Repositories[0].Origin != origin || data.Source != "../source" {
		t.Fatalf("manifesto = %#v, %v", data, err)
	}

	if err := os.RemoveAll(filepath.Join(parent, "frontend")); err != nil {
		t.Fatal(err)
	}
	for _, changed := range []bool{true, false} {
		if result, err := UnsetOrigin(root, "frontend"); err != nil || result.Changed != changed {
			t.Fatalf("unset = %#v, %v", result, err)
		}
	}
	if data, _ = readManifest(path); data.Repositories[0].Origin != "" || data.SourceOrigin == "" {
		t.Fatalf("manifesto = %#v", data)
	}
}

func TestSetOriginRefusalsPreserveManifestAndHideValue(t *testing.T) {
	root, _ := newRepoWorkspace(t)
	path := filepath.Join(root, "knowledge", "cerne.json")
	before := readFileForWorkspaceTest(t, path)
	accept := func(string) error { return nil }
	value := func(string) (string, error) { return "https://user:segredo@example.com/a", nil }
	cases := map[string]struct {
		name     string
		inspect  LinkGitInspect
		read     ReadOrigin
		validate ValidateOrigin
		code     string
	}{
		"nao registrado": {"fantasma", fakeLinkInspect(nil, nil), value, accept, "repository-not-registered"},
		"knowledge":      {"knowledge", fakeLinkInspect(nil, nil), value, accept, "repository-not-registered"},
		"git ausente":    {"source", nil, value, accept, "git-unavailable"},
		"repositorio":    {"source", fakeLinkInspect(nil, map[string]error{filepath.Join(root, "source"): errors.New("x")}), value, accept, "repository-invalid"},
		"sem remoto":     {"source", fakeLinkInspect(nil, nil), func(string) (string, error) { return "", ErrOriginNotFound }, accept, "origin-not-found"},
		"ambiguo":        {"source", fakeLinkInspect(nil, nil), func(string) (string, error) { return "", ErrOriginAmbiguous }, accept, "origin-ambiguous"},
		"ilegivel":       {"source", fakeLinkInspect(nil, nil), func(string) (string, error) { return "", errors.New("segredo") }, accept, "origin-unreadable"},
		"reprovado":      {"source", fakeLinkInspect(nil, nil), value, func(string) error { return errors.New("segredo") }, "origin-not-allowed"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := SetOrigin(root, test.name, test.inspect, test.read, test.validate)
			assertLinkCode(t, err, test.code)
			if strings.Contains(err.Error(), "segredo") || readFileForWorkspaceTest(t, path) != before {
				t.Fatalf("erro expôs o valor ou alterou o manifesto: %v", err)
			}
		})
	}
	_, err := UnsetOrigin(root, "fantasma")
	assertLinkCode(t, err, "repository-not-registered")
}

func TestReplacingRepositoryDropsDeclaredOrigin(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	inspect := fakeLinkInspect(nil, nil)
	frontend := mkRepo(t, parent, "frontend")
	if _, err := AddRepository(root, AddRepositoryRequest{Name: "frontend", PathInput: frontend}, inspect); err != nil {
		t.Fatal(err)
	}
	read := func(string) (string, error) { return "https://example.com/a.git", nil }
	for _, name := range []string{"source", "frontend"} {
		if _, err := SetOrigin(root, name, inspect, read, func(string) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(root, "knowledge", "cerne.json")
	if result, err := Link(root, LinkRequest{SourceInput: filepath.Join(root, "source"), Replace: true}, inspect); err != nil || result.Changed || result.OriginRemoved {
		t.Fatalf("mesmo source = %#v, %v", result, err)
	}
	if result, err := AddRepository(root, AddRepositoryRequest{Name: "frontend", PathInput: frontend, Replace: true}, inspect); err != nil || result.OriginRemoved {
		t.Fatalf("mesmo adicional = %#v, %v", result, err)
	}
	if data, _ := readManifest(path); data.SourceOrigin == "" || data.Repositories[0].Origin == "" {
		t.Fatalf("origem perdida: %#v", data)
	}
	if result, err := Link(root, LinkRequest{SourceInput: mkRepo(t, parent, "outro"), Replace: true}, inspect); err != nil || !result.OriginRemoved {
		t.Fatalf("troca do source = %#v, %v", result, err)
	}
	if result, err := AddRepository(root, AddRepositoryRequest{Name: "frontend", PathInput: mkRepo(t, parent, "novo"), Replace: true}, inspect); err != nil || !result.OriginRemoved {
		t.Fatalf("troca do adicional = %#v, %v", result, err)
	}
	if data, _ := readManifest(path); data.SourceOrigin != "" || data.Repositories[0].Origin != "" {
		t.Fatalf("origem antiga mantida: %#v", data)
	}
}
