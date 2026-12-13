package gitexec

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrGitMissing = errors.New("Git não encontrado no PATH")

	fetchTimeout = 60 * time.Second
)

// FetchRevision materializes one public revision of origin in destination, which must not exist.
// It never uses the user's Git configuration, credentials, hooks, or prompts, and preserves the
// committed bytes on every platform.
func FetchRevision(origin, revision, destination string) error {
	git, err := exec.LookPath("git")
	if err != nil {
		return ErrGitMissing
	}
	failed := errors.New("não foi possível obter a revisão Git")
	root, err := os.MkdirTemp("", "cerne-git-fetch-")
	if err != nil {
		return failed
	}
	defer os.RemoveAll(root)
	config := filepath.Join(root, "config")
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		return failed
	}
	empty := filepath.Join(root, "empty")
	if err := os.Mkdir(empty, 0o700); err != nil {
		return failed
	}
	// An isolated home also hides ~/.netrc, which Git would otherwise send to the origin.
	environment := make([]string, 0, len(os.Environ())+8)
	for _, entry := range cleanEnvironment(os.Environ()) {
		name, _, _ := strings.Cut(entry, "=")
		if !strings.EqualFold(name, "HOME") && !strings.EqualFold(name, "XDG_CONFIG_HOME") {
			environment = append(environment, entry)
		}
	}
	environment = append(environment, "HOME="+empty, "XDG_CONFIG_HOME="+empty, "GIT_CONFIG_GLOBAL="+config,
		"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=Never", "GIT_ASKPASS=", "SSH_ASKPASS=", "GIT_LFS_SKIP_SMUDGE=1")

	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	for _, arguments := range [][]string{
		{"init", "--quiet", "--template=" + empty, destination},
		{"-C", destination, "fetch", "--quiet", "--depth=1", "--no-tags", "--", origin, revision},
		{"-C", destination, "checkout", "--quiet", "--detach", revision},
	} {
		arguments = append([]string{
			"-c", "credential.helper=",
			"-c", "credential.interactive=false",
			"-c", "protocol.allow=never",
			"-c", "protocol.file.allow=always",
			"-c", "protocol.https.allow=always",
			"-c", "core.hooksPath=" + empty,
			"-c", "core.autocrlf=false",
			"-c", "core.eol=lf",
			"-c", "gc.auto=0",
		}, arguments...)
		command := exec.CommandContext(ctx, git, arguments...)
		command.Env = environment
		command.WaitDelay = time.Second
		if err := command.Run(); err != nil {
			return failed
		}
	}
	return nil
}
