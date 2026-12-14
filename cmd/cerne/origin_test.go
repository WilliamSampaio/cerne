package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIOriginSetAndUnsetNeverPrintURL(t *testing.T) {
	binary := buildCLI(t)
	root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
	source, manifest := filepath.Join(root, "source"), filepath.Join(root, "knowledge", "cerne.json")
	url := "https://example.invalid/team/private.git"
	gitOutput(t, source, "remote", "add", "origin", url)

	steps := []struct {
		args     []string
		expected string
		declared bool
	}{
		{[]string{"origin", "set", "source"}, "Projeto: example\nOrigem declarada: source\nAviso: ", true},
		{[]string{"origin", "set", "source"}, "Projeto: example\nNenhuma alteração necessária.\n", true},
		{[]string{"origin", "unset", "source"}, "Projeto: example\nOrigem removida: source\nAviso: ", false},
		{[]string{"origin", "unset", "source"}, "Projeto: example\nNenhuma alteração necessária.\n", false},
	}
	for _, step := range steps {
		status, stdout, stderr := executeCLI(t, binary, root, nil, step.args...)
		if status != 0 || stderr != "" || !strings.HasPrefix(stdout, step.expected) || strings.Contains(stdout, "private") {
			t.Fatalf("%v: status = %d\nstdout = %q\nstderr = %q", step.args, status, stdout, stderr)
		}
		if strings.Contains(readFile(t, manifest), url) != step.declared {
			t.Fatalf("%v: manifesto = %s", step.args, readFile(t, manifest))
		}
	}
}

func TestCLIOriginFailuresDoNotExposeRemote(t *testing.T) {
	binary := buildCLI(t)
	root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
	source, manifest := filepath.Join(root, "source"), filepath.Join(root, "knowledge", "cerne.json")
	before := readFile(t, manifest)
	expectFailure := func(name, cause string) {
		t.Helper()
		status, stdout, stderr := executeCLI(t, binary, root, nil, "origin", "set", name)
		if status != 1 || stdout != "" || !strings.Contains(stderr, cause) || strings.Contains(stderr, "secret") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
		if readFile(t, manifest) != before {
			t.Fatal("falha alterou o manifesto")
		}
	}
	expectFailure("knowledge", "repositório não registrado")
	expectFailure("absent", "repositório não registrado")
	expectFailure("source", "repositório sem remoto origin")
	gitOutput(t, source, "remote", "add", "origin", "https://user:secret@example.invalid/x.git")
	expectFailure("source", "remoto origin não pode ser declarado")
	gitOutput(t, source, "config", "remote.origin.url", "/srv/secret/x.git")
	expectFailure("source", "remoto origin não pode ser declarado")
	gitOutput(t, source, "config", "--add", "remote.origin.url", "https://example.invalid/secret.git")
	expectFailure("source", "mais de uma URL")
}

func TestCLIOriginHelpAndInvalidUsage(t *testing.T) {
	binary := buildCLI(t)
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "origin", "--help")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne origin unset <nome>") {
		t.Fatalf("help: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	for _, args := range [][]string{{}, {"set"}, {"get", "source"}, {"set", "source", "extra"}, {"set", "--all"}, {"set", ""}} {
		status, stdout, stderr = executeCLI(t, binary, t.TempDir(), nil, append([]string{"origin"}, args...)...)
		if status != 2 || stdout != "" || !strings.Contains(stderr, "uso: cerne origin <set|unset> <nome>") {
			t.Fatalf("%v: status=%d stdout=%q stderr=%q", args, status, stdout, stderr)
		}
	}
}

func TestCLILinkReplacementReportsRemovedOrigin(t *testing.T) {
	binary := buildCLI(t)
	root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
	manifest := filepath.Join(root, "knowledge", "cerne.json")
	extra := createRestoreGitRepository(t, map[string]string{"README.md": "extra\n"})
	if status, _, stderr := executeCLI(t, binary, root, nil, "link", extra, "--as", "extra"); status != 0 {
		t.Fatal(stderr)
	}
	removed := "Origem declarada do repositório anterior removida.\n"
	for _, test := range []struct {
		name, directory string
		args            []string
	}{
		{"source", filepath.Join(root, "source"), nil},
		{"extra", extra, []string{"--as", "extra"}},
	} {
		gitOutput(t, test.directory, "remote", "add", "origin", "https://example.invalid/"+test.name+".git")
		if status, _, stderr := executeCLI(t, binary, root, nil, "origin", "set", test.name); status != 0 {
			t.Fatal(stderr)
		}
		same := append([]string{"link", test.directory, "--replace"}, test.args...)
		status, stdout, stderr := executeCLI(t, binary, root, nil, same...)
		if status != 0 || strings.Contains(stdout, removed) || !strings.Contains(readFile(t, manifest), test.name+".git") {
			t.Fatalf("mesmo repositório: status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		replacement := createRestoreGitRepository(t, map[string]string{"README.md": "new " + test.name + "\n"})
		status, stdout, stderr = executeCLI(t, binary, root, nil, append([]string{"link", replacement, "--replace"}, test.args...)...)
		if status != 0 || !strings.Contains(stdout, removed) || strings.Contains(readFile(t, manifest), test.name+".git") {
			t.Fatalf("troca: status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
	}
}
