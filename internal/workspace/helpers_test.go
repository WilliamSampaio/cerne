package workspace

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeLinkInspect(overrides map[string]LinkRepositoryFacts, failures map[string]error) LinkGitInspect {
	factsByPath := map[string]LinkRepositoryFacts{}
	for path, facts := range overrides {
		factsByPath[canonical(path)] = facts
	}
	errorsByPath := map[string]error{}
	for path, err := range failures {
		errorsByPath[canonical(path)] = err
	}
	return func(path string) (LinkRepositoryFacts, error) {
		path = canonical(path)
		if err, ok := errorsByPath[path]; ok {
			return LinkRepositoryFacts{}, err
		}
		if facts, ok := factsByPath[path]; ok {
			facts.RequestedPath = path
			return facts, nil
		}
		return LinkRepositoryFacts{
			RequestedPath: path,
			WorktreeRoot:  path,
			CommonDir:     filepath.Join(path, ".git"),
			HasWorktree:   true,
		}, nil
	}
}

// fakeOrigins devolve um leitor do remoto origin por pasta e um validador que aceita só https e ssh
// sem credenciais. Pasta ausente do mapa não tem remoto.
func fakeOrigins(remotes map[string]string) (ReadOrigin, ValidateOrigin) {
	byPath := map[string]string{}
	for path, origin := range remotes {
		byPath[canonical(path)] = origin
	}
	read := func(path string) (string, error) {
		origin, ok := byPath[canonical(path)]
		switch {
		case !ok:
			return "", ErrOriginNotFound
		case origin == "ambiguous":
			return "", ErrOriginAmbiguous
		}
		return origin, nil
	}
	validate := func(origin string) error {
		if strings.Contains(origin, "token@") || !strings.HasPrefix(origin, "https://") && !strings.HasPrefix(origin, "ssh://") {
			return errors.New("origem recusada")
		}
		return nil
	}
	return read, validate
}

func assertLinkFailure(t *testing.T, err error, cause string) {
	t.Helper()
	var failure LinkFailure
	if !errors.As(err, &failure) || !strings.Contains(failure.Cause, cause) || failure.Correction == "" {
		t.Fatalf("erro = %#v", err)
	}
}

func assertLinkCode(t *testing.T, err error, code string) {
	t.Helper()
	var failure LinkFailure
	if !errors.As(err, &failure) || failure.Code != code {
		t.Fatalf("erro = %#v, quer %s", err, code)
	}
}

func readManifestJSON(t *testing.T, root string) map[string]json.RawMessage {
	t.Helper()
	data := readFileForWorkspaceTest(t, filepath.Join(root, "knowledge", "cerne.json"))
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func readFileForWorkspaceTest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mustRel(t *testing.T, base, target string) string {
	t.Helper()
	rel, err := filepath.Rel(base, target)
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

// newRepoWorkspace cria um workspace sem repositórios e devolve a raiz e a pasta que a contém.
func newRepoWorkspace(t *testing.T) (root string, parent string) {
	t.Helper()
	root = newDoctorWorkspace(t, "example")
	return root, filepath.Dir(root)
}

func mkRepo(t *testing.T, parent, name string) string {
	t.Helper()
	path := filepath.Join(parent, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func manifestEntries(t *testing.T, root string) []RepositoryEntry {
	t.Helper()
	data, err := readManifest(filepath.Join(root, "knowledge", "cerne.json"))
	if err != nil {
		t.Fatalf("manifesto ilegível: %v", err)
	}
	return data.Repositories
}

func snapshotDir(t *testing.T, path string) string {
	t.Helper()
	var builder strings.Builder
	err := filepath.WalkDir(path, func(entry string, info os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		builder.WriteString(entry + "|")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return builder.String()
}

// registerRepos grava um manifesto 3 com as entradas dadas.
func registerRepos(t *testing.T, root string, entries ...RepositoryEntry) {
	t.Helper()
	if entries == nil {
		entries = []RepositoryEntry{}
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	writeManifest(t, root, `{"name":"example","version":3,"repositories":`+string(encoded)+`}`)
}
