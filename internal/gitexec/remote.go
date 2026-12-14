package gitexec

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

var (
	ErrRemoteNotFound  = errors.New("remoto origin ausente")
	ErrRemoteAmbiguous = errors.New("remoto origin com mais de uma URL")
)

// FindRemoteReader devolve um leitor da URL literal de remote.origin.url na configuração local do
// repositório. Não usa `git remote get-url`, que aplicaria url.<base>.insteadOf e poderia revelar
// credenciais da máquina, e ignora includes. Os erros nunca contêm o valor.
func FindRemoteReader() (func(string) (string, error), error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("Git não encontrado no PATH: %w", err)
	}
	return func(directory string) (string, error) {
		arguments := append(readOnlyGitArgs(directory), "config", "--local", "--no-includes", "--null", "--get-all", "remote.origin.url")
		command := exec.Command(git, arguments...)
		command.Env = gitEnvironment(os.Environ())
		output, err := command.Output()
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return "", ErrRemoteNotFound
		}
		if err != nil {
			return "", errors.New("não foi possível ler remote.origin.url")
		}
		values := strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00")
		if len(values) != 1 {
			return "", ErrRemoteAmbiguous
		}
		return values[0], nil
	}, nil
}
