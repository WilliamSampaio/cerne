package gitexec

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func snapshotGit(t *testing.T, directory string, arguments ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", directory, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, arguments...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", arguments, err, output)
	}
}

func snapshotWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotRevealsEachKindOfChange(t *testing.T) {
	read, err := FindSnapshotReader()
	if err != nil {
		t.Skip("Git não está disponível")
	}
	prepare := func(t *testing.T) string {
		directory := t.TempDir()
		snapshotGit(t, directory, "init", "-q", "-b", "main")
		snapshotWrite(t, filepath.Join(directory, "a.txt"), "a")
		snapshotWrite(t, filepath.Join(directory, "b.txt"), "b")
		snapshotGit(t, directory, "add", ".")
		snapshotGit(t, directory, "commit", "-qm", "first")
		snapshotWrite(t, filepath.Join(directory, "a.txt"), "user change")
		return directory
	}
	for name, test := range map[string]struct {
		change func(t *testing.T, directory string)
		fields []string
	}{
		"nada":                  {func(*testing.T, string) {}, nil},
		"arquivo já alterado":   {func(t *testing.T, d string) { snapshotWrite(t, filepath.Join(d, "a.txt"), "again") }, []string{"Files"}},
		"arquivo novo":          {func(t *testing.T, d string) { snapshotWrite(t, filepath.Join(d, "dir", "ç d.txt"), "x") }, []string{"Files"}},
		"arquivo removido":      {func(t *testing.T, d string) { _ = os.Remove(filepath.Join(d, "b.txt")) }, []string{"Files"}},
		"índice":                {func(t *testing.T, d string) { snapshotGit(t, d, "add", "a.txt") }, []string{"Index"}},
		"branch novo":           {func(t *testing.T, d string) { snapshotGit(t, d, "branch", "other") }, []string{"Refs"}},
		"troca de branch":       {func(t *testing.T, d string) { snapshotGit(t, d, "switch", "-qc", "other") }, []string{"Branch", "Refs"}},
		"commit":                {func(t *testing.T, d string) { snapshotGit(t, d, "commit", "-qam", "x") }, []string{"Head", "Refs", "Index", "Files"}},
		"stash":                 {func(t *testing.T, d string) { snapshotGit(t, d, "stash", "-q") }, []string{"Refs", "Files"}},
		"configuração":          {func(t *testing.T, d string) { snapshotGit(t, d, "config", "alias.x", "y") }, []string{"Config"}},
		"hook":                  {func(t *testing.T, d string) { snapshotWrite(t, filepath.Join(d, ".git", "hooks", "pre-commit"), "x") }, []string{"Hooks"}},
		"diretório de hooks":    {func(t *testing.T, d string) { snapshotGit(t, d, "config", "core.hooksPath", "hooks") }, []string{"Config", "Hooks"}},
		"somente data alterada": {func(t *testing.T, d string) { snapshotWrite(t, filepath.Join(d, "b.txt"), "b") }, nil},
		"config.worktree": {func(t *testing.T, d string) {
			snapshotWrite(t, filepath.Join(d, ".git", "config.worktree"), "[alias]\n x = y\n")
		}, []string{"Config"}},
	} {
		t.Run(name, func(t *testing.T) {
			directory := prepare(t)
			before, err := read(directory)
			if err != nil {
				t.Fatal(err)
			}
			if len(before.Files) != 1 {
				t.Fatalf("arquivos = %v", before.Files)
			}
			test.change(t, directory)
			after, err := read(directory)
			if err != nil {
				t.Fatal(err)
			}
			var fields []string
			left, right := reflect.ValueOf(before), reflect.ValueOf(after)
			for index := range left.NumField() {
				if !reflect.DeepEqual(left.Field(index).Interface(), right.Field(index).Interface()) {
					fields = append(fields, left.Type().Field(index).Name)
				}
			}
			if !reflect.DeepEqual(fields, test.fields) {
				t.Fatalf("campos = %v; quero %v", fields, test.fields)
			}
		})
	}
}

func TestSnapshotIgnoresEmptyWorktreeConfigAndHooksDirectory(t *testing.T) {
	read, err := FindSnapshotReader()
	if err != nil {
		t.Skip("Git não está disponível")
	}
	directory := t.TempDir()
	snapshotGit(t, directory, "init", "-q", "-b", "main", "--template=")
	before, err := read(directory)
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(directory, ".git", "config.worktree")
	hooks := filepath.Join(directory, ".git", "hooks")
	snapshotWrite(t, config, "")
	if err := os.Mkdir(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	empty, err := read(directory)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Config != before.Config {
		t.Error("config.worktree vazio alterou Config")
	}
	if empty.Hooks != before.Hooks {
		t.Error("diretório de hooks vazio alterou Hooks")
	}
	snapshotWrite(t, config, "[alias]\n x = y\n")
	snapshotWrite(t, filepath.Join(hooks, "config.worktree"), "")
	after, err := read(directory)
	if err != nil {
		t.Fatal(err)
	}
	if after.Config == empty.Config {
		t.Error("conteúdo de config.worktree não alterou Config")
	}
	if after.Hooks == empty.Hooks {
		t.Error("arquivo vazio em hooks não alterou Hooks")
	}
}

func TestSnapshotWorktreeAndRepositoryWithoutCommits(t *testing.T) {
	read, err := FindSnapshotReader()
	if err != nil {
		t.Skip("Git não está disponível")
	}
	directory := t.TempDir()
	snapshotGit(t, directory, "init", "-q", "-b", "main")
	snapshot, err := read(directory)
	if err != nil || snapshot.Head != NoCommits || snapshot.Branch != "main" {
		t.Fatalf("sem commits = %#v, %v", snapshot, err)
	}
	snapshotWrite(t, filepath.Join(directory, "a.txt"), "a")
	snapshotGit(t, directory, "add", ".")
	snapshotGit(t, directory, "commit", "-qm", "first")
	worktree := filepath.Join(t.TempDir(), "worktree")
	snapshotGit(t, directory, "worktree", "add", "-q", "-b", "other", worktree)
	before, err := read(worktree)
	if err != nil || before.Branch != "other" {
		t.Fatalf("worktree = %#v, %v", before, err)
	}
	snapshotWrite(t, filepath.Join(directory, ".git", "hooks", "pre-commit"), "x")
	if after, err := read(worktree); err != nil || after.Hooks == before.Hooks {
		t.Fatalf("hook comum não detectado: %v", err)
	}
	if _, err := read(filepath.Join(directory, ".git")); err == nil {
		t.Fatal("diretório que não é raiz foi aceito")
	}
}
