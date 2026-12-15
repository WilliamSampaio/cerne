package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseRestoreArgsRequiresOneExclusiveSourceMode(t *testing.T) {
	tests := []struct {
		args []string
		ok   bool
		mode string
	}{
		{[]string{"knowledge", "--clone", "source"}, true, "clone"},
		{[]string{"knowledge", "--source", "../source"}, true, "local"},
		{[]string{"--clone", "source", "knowledge"}, false, ""},
		{[]string{"knowledge"}, true, "declared"},
		{[]string{"knowledge", "--use-declared-origins"}, true, "declared"},
		{[]string{"knowledge", "--use-declared-origins", "--clone", "source"}, true, "clone"},
		{[]string{"knowledge", "--source", "../source", "--use-declared-origins"}, true, "local"},
		{[]string{"knowledge", "--use-declared-origins", "--use-declared-origins"}, false, ""},
		{[]string{"knowledge", "--clone", "source", "--source", "other"}, false, ""},
		{[]string{"knowledge", "--clone"}, false, ""},
		{[]string{"--use-declared-origins", "knowledge"}, false, ""},
		{nil, false, ""},
		{[]string{"knowledge", "--clone", "source", "extra"}, false, ""},
		{[]string{"knowledge", "--clone", "--source"}, false, ""},
	}
	for _, test := range tests {
		parsed, ok := parseRestoreArgs(test.args)
		if ok != test.ok || ok && string(parsed.SourceMode) != test.mode {
			t.Fatalf("parseRestoreArgs(%v) = %#v, %v", test.args, parsed, ok)
		}
	}
}

func TestCLIRestoreHelpAndInvalidUsage(t *testing.T) {
	binary := buildCLI(t)
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "restore", "--help")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne restore <origem-knowledge> --clone <origem-source>") ||
		!strings.Contains(stdout, "~/.cerne/audit") {
		t.Fatalf("help: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	status, stdout, stderr = executeCLI(t, binary, t.TempDir(), nil, "restore", "knowledge", "extra")
	expected := "erro: argumento inválido\nuso: cerne restore <origem-knowledge> [--source <caminho> | --clone <origem-source>] [--use-declared-origins]\n"
	if status != 2 || stdout != "" || stderr != expected {
		t.Fatalf("uso: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func TestCLIRestoreHelpStatesAuthorizationAndStatusRules(t *testing.T) {
	binary := buildCLI(t)
	for language, required := range map[string][]string{
		"pt-BR": {
			"Sem --clone nem --source, a flag é obrigatória quando a entrada não é um terminal.",
			"1: falha operacional, inclusive origem inválida no manifesto; 2: uso inválido ou origem inválida nos argumentos.",
		},
		"en": {
			"Without --clone or --source, the flag is required when the input is not a terminal.",
			"1: operational failure, including an invalid origin in the manifest; 2: invalid usage or an invalid origin in the arguments.",
		},
	} {
		t.Run(language, func(t *testing.T) {
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "--lang", language, "restore", "--help")
			help := strings.Join(strings.Fields(stdout), " ")
			if status != 0 || stderr != "" {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
			}
			for _, text := range required {
				if !strings.Contains(help, text) {
					t.Errorf("ajuda sem %q: %q", text, stdout)
				}
			}
		})
	}
}

func TestCLIRestoreCloneEndToEnd(t *testing.T) {
	binary := buildCLI(t)
	parent, home := t.TempDir(), t.TempDir()
	knowledge := createRestoreGitRepository(t, map[string]string{
		"cerne.json":       `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true}]}`,
		"product/.gitkeep": "", "specs/.gitkeep": "", "decisions/.gitkeep": "",
		"policies/.gitkeep": "", "runs/.gitkeep": "",
	})
	source := createRestoreGitRepository(t, map[string]string{"README.md": "source\n"})
	environment := skillHomeEnvironment(home)
	status, stdout, stderr := executeCLI(t, binary, parent, environment, "restore", knowledge, "--clone", source)
	expected := "Restored workspace \"example\".\nKnowledge: " + displayPath(filepath.Join(parent, "example", "knowledge")) +
		"\nCloned source: " + displayPath(filepath.Join(parent, "example", "source")) + "\n"
	if status != 0 || stdout != expected || stderr != "" {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	entries, err := os.ReadDir(filepath.Join(home, ".cerne", "audit"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("audit = %d, %v", len(entries), err)
	}
	audit := readFile(t, filepath.Join(home, ".cerne", "audit", entries[0].Name()))
	if strings.Contains(audit, knowledge) || strings.Contains(audit, source) || !strings.Contains(audit, `"status": "succeeded"`) {
		t.Fatalf("audit inválido: %s", audit)
	}
}

func TestCLIRestoreLocalSourceUpdatesOnlyManifestReference(t *testing.T) {
	binary := buildCLI(t)
	parent, home := t.TempDir(), t.TempDir()
	knowledge := createRestoreGitRepository(t, map[string]string{
		"cerne.json":       `{"name":"example","version":2,"repositories":[{"name":"source","path":"../old","primary":true}],"custom":true}`,
		"product/.gitkeep": "", "specs/.gitkeep": "", "decisions/.gitkeep": "",
		"policies/.gitkeep": "", "runs/.gitkeep": "",
	})
	source := createRestoreGitRepository(t, map[string]string{"README.md": "untouched\n"})
	before := snapshotTreeWithoutGit(t, source)
	environment := skillHomeEnvironment(home)
	status, stdout, stderr := executeCLI(t, binary, parent, environment, "restore", knowledge, "--source", source)
	if status != 0 || stderr != "" || !strings.Contains(stdout, "Linked source: "+displayPath(source)+"\n") ||
		!strings.HasSuffix(stdout, "Manifest: source reference updated.\n") {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	if after := snapshotTreeWithoutGit(t, source); !reflect.DeepEqual(before, after) {
		t.Fatal("source local foi alterado")
	}
	manifest := readFile(t, filepath.Join(parent, "example", "knowledge", "cerne.json"))
	if !strings.Contains(manifest, `"custom": true`) {
		t.Fatalf("manifesto perdeu campo: %s", manifest)
	}
}

func TestCLIRestoreRejectsInvalidOriginBeforeAudit(t *testing.T) {
	binary := buildCLI(t)
	parent, home := t.TempDir(), t.TempDir()
	environment := skillHomeEnvironment(home)
	secret := "https://user:password@example.invalid/knowledge.git"
	status, stdout, stderr := executeCLI(t, binary, parent, environment, "restore", secret, "--clone", "source")
	if status != 2 || stdout != "" || strings.Contains(stderr, secret) || strings.Contains(stderr, "password") {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".cerne")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("uso inválido criou audit: %v", err)
	}
}
