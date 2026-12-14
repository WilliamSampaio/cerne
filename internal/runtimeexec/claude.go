package runtimeexec

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// claude, para ler, recebe somente ferramentas de leitura e alcança o repositório e as referências. Para
// escrever, edita só o repositório, mas um comando de shell ainda alcança outros arquivos.
var claude = adapter{
	arguments: func(request Request) []string {
		tools, allowed := "Read,Grep,Glob", []string{}
		if request.Write {
			tools, allowed = "Read,Grep,Glob,Edit,Write,Bash", []string{"Edit(" + claudePath(request.Repository) + ")", "Bash"}
		}
		for _, reference := range request.References {
			allowed = append(allowed, "Read("+claudePath(reference)+")")
		}
		arguments := []string{
			"-p", "--no-session-persistence", "--strict-mcp-config",
			"--permission-mode", "dontAsk", "--tools", tools,
		}
		if len(allowed) > 0 {
			arguments = append(append(arguments, "--allowedTools"), allowed...)
		}
		if request.Write {
			arguments = append(arguments, "--disallowedTools")
			for _, command := range claudeDeniedGit {
				arguments = append(arguments, "Bash(git "+command+")", "Bash(git "+command+" *)")
			}
		}
		if request.Model != "" {
			arguments = append(arguments, "--model", request.Model)
		}
		return append(arguments, "--output-format", "json")
	},
	parse: func(output []byte) (string, error) {
		var response struct {
			IsError bool   `json:"is_error"`
			Result  string `json:"result"`
		}
		if err := json.Unmarshal(output, &response); err != nil {
			return "", ErrNoResult
		}
		if response.IsError {
			return response.Result, errors.New("claude informou erro")
		}
		return response.Result, nil
	},
	writeLimits: []string{LimitReads, LimitShellWrites},
}

// claudeDeniedGit são os comandos Git que alteram o repositório ou o remoto. "-*" cobre opções antes do
// comando, como git -C. O que escapar daqui é percebido pela comparação feita depois do passo.
var claudeDeniedGit = []string{
	"-*", "add", "am", "apply", "branch", "checkout", "cherry-pick", "clean", "commit", "config", "fetch",
	"gc", "merge", "mv", "notes", "pull", "push", "rebase", "remote", "replace", "reset", "restore",
	"revert", "rm", "stash", "submodule", "switch", "symbolic-ref", "tag", "update-index", "update-ref",
	"worktree",
}

// claudePath escreve um caminho absoluto no formato das regras do Claude Code: //caminho, ou
// //c/caminho no Windows, com /** para diretórios.
func claudePath(path string) string {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		path = filepath.Join(path, "**")
	}
	volume := filepath.VolumeName(path)
	rule := "/" + filepath.ToSlash(path[len(volume):])
	if len(volume) == 2 {
		rule = "//" + strings.ToLower(volume[:1]) + rule[1:]
	}
	return rule
}
