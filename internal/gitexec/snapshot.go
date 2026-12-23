package gitexec

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Snapshot é o estado de um repositório, completo o bastante para revelar o que mudou entre dois
// momentos. Files traz o conteúdo dos arquivos que diferem do último commit.
type Snapshot struct {
	Branch string
	Head   string
	Refs   map[string]string
	Index  string
	Files  map[string]string
	Config string
	Hooks  string
}

const missingFile = "missing"

func FindSnapshotReader() (func(string) (Snapshot, error), error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("Git não encontrado no PATH: %w", err)
	}
	return func(directory string) (Snapshot, error) { return readSnapshot(git, directory) }, nil
}

func readSnapshot(git, directory string) (Snapshot, error) {
	root, err := statusOutput(git, directory, "rev-parse", "--show-toplevel")
	if err != nil {
		return Snapshot{}, err
	}
	if cleanPath(root) != cleanPath(directory) {
		return Snapshot{}, fmt.Errorf("%q não é raiz Git própria", directory)
	}
	snapshot := Snapshot{Branch: DetachedHEAD, Head: NoCommits, Refs: map[string]string{}, Files: map[string]string{}}
	if branch, err := statusOutput(git, directory, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		snapshot.Branch = branch
	}
	if head, err := statusOutput(git, directory, "rev-parse", "--verify", "--quiet", "HEAD"); err == nil {
		snapshot.Head = head
	}
	refs, err := statusOutput(git, directory, "for-each-ref", "--format=%(refname) %(objectname)")
	if err != nil {
		return Snapshot{}, err
	}
	for _, line := range sortedLines(refs) {
		name, object, _ := strings.Cut(line, " ")
		snapshot.Refs[name] = object
	}
	index, err := workflowReadOnlyOutput(git, directory, "ls-files", "--stage", "-z")
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Index = digestStrings(index)
	if snapshot.Files, err = changedFiles(git, directory); err != nil {
		return Snapshot{}, err
	}
	gitDir, err := gitPath(git, directory, "--git-dir")
	if err != nil {
		return Snapshot{}, err
	}
	commonDir, err := gitPath(git, directory, "--git-common-dir")
	if err != nil {
		return Snapshot{}, err
	}
	configPaths := []string{filepath.Join(commonDir, "config")}
	worktreeConfig := filepath.Join(gitDir, "config.worktree")
	info, err := os.Lstat(worktreeConfig)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, err
	}
	// O sandbox do Claude Code cria config.worktree vazio sem alterar a configuração do Git.
	if info != nil && (!info.Mode().IsRegular() || info.Size() != 0) {
		configPaths = append(configPaths, worktreeConfig)
	}
	config, err := digestFiles(configPaths...)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Config = config
	hooks, err := gitPath(git, directory, "--git-path", "hooks")
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Hooks, err = digestDirectories(filepath.Join(commonDir, "hooks"), hooks)
	return snapshot, err
}

// changedFiles usa o formato sem detecção de renomeação, para que cada caminho apareça sozinho.
func changedFiles(git, directory string) (map[string]string, error) {
	output, err := workflowReadOnlyOutput(git, directory, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, item := range strings.Split(output, "\x00") {
		if len(item) < 4 {
			continue
		}
		digest, err := digestPath(filepath.Join(directory, filepath.FromSlash(item[3:])))
		if err != nil {
			return nil, err
		}
		files[item[3:]] = digest
	}
	return files, nil
}

func gitPath(git, directory string, arguments ...string) (string, error) {
	path, err := statusOutput(git, directory, append([]string{"rev-parse"}, arguments...)...)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(directory, path)
	}
	return filepath.Clean(path), nil
}

func digestPath(path string) (string, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return missingFile, nil
	case err != nil:
		return "", err
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(path)
		return digestStrings("link", target), err
	case !info.Mode().IsRegular():
		return "special", nil
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	fmt.Fprintf(hash, "%v\x00", info.Mode().Perm()&0o111 != 0)
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func digestFiles(paths ...string) (string, error) {
	var parts []string
	for _, path := range paths {
		digest, err := digestPath(path)
		if err != nil {
			return "", err
		}
		parts = append(parts, path, digest)
	}
	return digestStrings(parts...), nil
}

func digestDirectories(directories ...string) (string, error) {
	var paths []string
	for _, directory := range directories {
		entries, err := os.ReadDir(directory)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		for _, entry := range entries {
			paths = append(paths, filepath.Join(directory, entry.Name()))
		}
	}
	return digestFiles(paths...)
}

func workflowReadOnlyOutput(git, directory string, args ...string) (string, error) {
	command := exec.Command(git, append(readOnlyGitArgs(directory), args...)...)
	command.Env = gitEnvironment(os.Environ())
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("consulta Git falhou em %q: %w", directory, err)
	}
	return string(output), nil
}

func sortedLines(output string) []string {
	if strings.TrimSpace(output) == "" {
		return nil
	}
	lines := strings.Split(strings.TrimRight(output, "\r\n"), "\n")
	sort.Strings(lines)
	return lines
}

func digestStrings(values ...string) string {
	h := sha256.New()
	for _, value := range values {
		h.Write([]byte(value))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
