package runtimeexec

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

// Marcadores substituídos nos argumentos de um runtime declarado.
const (
	placeholderModel      = "{model}"
	placeholderEffort     = "{effort}"
	placeholderRepository = "{repository}"
	placeholderTaskFile   = "{task_file}"
)

// Os textos são os códigos das recusas equivalentes de cerne runtime set.
var (
	ErrModelRequired     = errors.New("runtime-model-required")
	ErrModelUnsupported  = errors.New("runtime-model-unsupported")
	ErrEffortUnsupported = errors.New("runtime-effort-unsupported")
)

// custom executa o comando declarado pelo usuário, sem shell. O primeiro item é o executável e nunca é
// substituído. Vale para uma única execução, porque guarda o arquivo da tarefa.
func custom(command []string) adapter {
	uses := func(placeholder string) bool {
		return slices.ContainsFunc(command[1:], func(argument string) bool { return strings.Contains(argument, placeholder) })
	}
	taskFile := ""
	return adapter{
		prepare: func(request *Request) (func(), error) {
			if uses(placeholderModel) != (request.Model != "") {
				if request.Model == "" {
					return nil, ErrModelRequired
				}
				return nil, ErrModelUnsupported
			}
			if request.Effort != "" && !uses(placeholderEffort) {
				return nil, ErrEffortUnsupported
			}
			if !uses(placeholderTaskFile) {
				return func() {}, nil
			}
			file, remove, err := writeTaskFile(request.Repository, request.Task)
			if err != nil {
				return nil, err
			}
			taskFile, request.Task = file, ""
			return remove, nil
		},
		arguments: func(request Request) []string {
			// Replacer percorre o texto uma vez: um valor substituído não é expandido de novo.
			replacer := strings.NewReplacer(placeholderModel, request.Model, placeholderEffort, request.Effort, placeholderRepository, request.Repository, placeholderTaskFile, taskFile)
			arguments := make([]string, 0, len(command)-1)
			for _, argument := range command[1:] {
				arguments = append(arguments, replacer.Replace(argument))
			}
			return arguments
		},
		parse:       func(output []byte) (string, error) { return string(output), nil },
		readLimits:  []string{LimitReads, LimitShellWrites},
		writeLimits: []string{LimitReads, LimitShellWrites},
	}
}

// writeTaskFile grava a tarefa em um diretório temporário privado, fora do repositório.
func writeTaskFile(repository, task string) (string, func(), error) {
	temp, err := filepath.Abs(os.TempDir())
	if err != nil {
		return "", nil, err
	}
	if inside, err := isInside(temp, repository); err != nil {
		return "", nil, err
	} else if inside {
		return "", nil, errors.New("o diretório temporário fica dentro do repositório")
	}
	directory, err := os.MkdirTemp(temp, "cerne-task-")
	if err != nil {
		return "", nil, err
	}
	remove := func() {
		// No Windows, um processo que acabou de ser encerrado ainda pode prender o arquivo.
		for range 20 {
			if os.RemoveAll(directory) == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	file := filepath.Join(directory, "task.md")
	if err := privatefile.EnsureDir(directory); err != nil {
		remove()
		return "", nil, err
	}
	if err := privatefile.Write(file, []byte(task)); err != nil {
		remove()
		return "", nil, err
	}
	return file, remove, nil
}

// isInside compara a identidade dos diretórios, porque links e maiúsculas podem mudar o texto do caminho.
func isInside(path, root string) (bool, error) {
	rootInfo, err := os.Stat(root)
	if err != nil {
		return false, err
	}
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return false, err
	}
	for {
		info, err := os.Stat(path)
		if err != nil {
			return false, err
		}
		if os.SameFile(info, rootInfo) {
			return true, nil
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false, nil
		}
		path = parent
	}
}
