package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const previousFormatManifest = `{"name":"example","source":"../source","custom":{"keep":1}}` + "\n"

func TestCLIMigrateConvertsOnceAndRestoresCommands(t *testing.T) {
	binary := buildCLI(t)
	root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
	manifest := filepath.Join(root, "knowledge", "cerne.json")
	if err := os.WriteFile(manifest, []byte(previousFormatManifest), 0o644); err != nil {
		t.Fatal(err)
	}

	status, stdout, stderr := executeCLI(t, binary, root, nil, "migrate")
	expected := "Projeto: example\nManifesto convertido para o formato 2.\nRevise e faça commit de cerne.json no repositório knowledge.\n"
	if status != 0 || stdout != expected || stderr != "" {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	converted := readFile(t, manifest)
	if !strings.Contains(converted, `"primary": true`) || !strings.Contains(converted, `"keep": 1`) {
		t.Fatalf("manifesto convertido = %s", converted)
	}

	status, stdout, stderr = executeCLI(t, binary, root, nil, "migrate")
	if status != 0 || stdout != "Projeto: example\nNenhuma alteração necessária.\n" || stderr != "" || readFile(t, manifest) != converted {
		t.Fatalf("segunda execução: status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	if status, stdout, stderr = executeCLI(t, binary, root, nil, "status"); status != 0 {
		t.Fatalf("status após conversão = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
}

func TestCLIMigrateHelpAndInvalidUsage(t *testing.T) {
	binary := buildCLI(t)
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "migrate", "--help")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne migrate") {
		t.Fatalf("help: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	for _, args := range [][]string{{"migrate", "extra"}, {"migrate", "--force"}} {
		status, stdout, stderr = executeCLI(t, binary, t.TempDir(), nil, args...)
		if status != 2 || stdout != "" || stderr != "erro: argumento inválido\nuso: cerne migrate\n" {
			t.Fatalf("%v: status=%d stdout=%q stderr=%q", args, status, stdout, stderr)
		}
	}
	status, _, stderr = executeCLI(t, binary, t.TempDir(), nil, "migrate")
	if status != 1 || !strings.Contains(stderr, "workspace Cerne não localizado") {
		t.Fatalf("fora do workspace: status=%d stderr=%q", status, stderr)
	}
}

func TestCLICommandsRefusePreviousFormat(t *testing.T) {
	binary := buildCLI(t)
	parent := t.TempDir()
	root := initWorkspaceWithCLI(t, binary, parent, "example")
	other := createRestoreGitRepository(t, map[string]string{"README.md": "other\n"})
	manifest := filepath.Join(root, "knowledge", "cerne.json")
	if err := os.WriteFile(manifest, []byte(previousFormatManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"pt-BR", "en"} {
		for _, args := range [][]string{
			{"status"}, {"doctor"}, {"context"}, {"context", "--json"}, {"git", "inspect", "--runtime", "claude", "--task", "t1", "--json"},
			{"link", other, "--replace"}, {"link", other, "--as", "other"}, {"unlink", "other"},
			{"origin", "set", "source"}, {"origin", "unset", "source"}, {"workflow", "setup"},
		} {
			t.Run(language+" "+strings.Join(args[:1], " ")+" "+args[len(args)-1], func(t *testing.T) {
				environment := skillHomeEnvironment(t.TempDir())
				status, stdout, stderr := executeCLI(t, binary, root, environment, append([]string{"--lang", language}, args...)...)
				expected := "cerne migrate"
				if args[len(args)-1] == "--json" {
					expected = "manifest-outdated"
				}
				if args[0] == "git" {
					expected = "manifest_outdated"
				}
				if status != 1 || !strings.Contains(stdout+stderr, expected) {
					t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
				}
				if readFile(t, manifest) != previousFormatManifest {
					t.Fatal("comando alterou o manifesto anterior")
				}
			})
		}
	}
}
