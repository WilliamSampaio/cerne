package gitexec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	// diffTimeout limita a leitura: um Git travado não pode segurar a delegação.
	diffTimeout = 15 * time.Second
	// maxUntracked limita os processos Git abertos para arquivos novos.
	maxUntracked = 200
)

// FindDiffReader lê as mudanças sem commit de um repositório sem tocar no índice: o diff dos
// arquivos rastreados contra HEAD e o conteúdo dos novos que o .gitignore não exclui. A leitura para
// quando passa de limit bytes ou de maxUntracked arquivos novos, e devolve complete false.
func FindDiffReader() (func(context.Context, string, int) (string, bool, error), error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("Git não encontrado no PATH: %w", err)
	}
	return func(ctx context.Context, directory string, limit int) (string, bool, error) {
		ctx, cancel := context.WithTimeout(ctx, diffTimeout)
		defer cancel()
		return readDiff(ctx, git, directory, limit)
	}, nil
}

func readDiff(ctx context.Context, git, directory string, limit int) (string, bool, error) {
	flags := []string{"--no-color", "--no-ext-diff", "--no-textconv"}
	diff := &boundedBuffer{limit: limit}
	if err := diffOutput(ctx, git, directory, diff, append([]string{"diff", "HEAD"}, flags...)...); err != nil {
		return "", false, err
	}
	if diff.overflow {
		return "", false, nil
	}
	list := &boundedBuffer{limit: 1 << 20}
	if err := diffOutput(ctx, git, directory, list, "ls-files", "--others", "--exclude-standard", "-z"); err != nil {
		return "", false, err
	}
	paths := strings.Split(strings.TrimSuffix(list.String(), "\x00"), "\x00")
	if list.overflow || len(paths) > maxUntracked {
		return "", false, nil
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		// --no-index sai com 1 quando os arquivos diferem, que é sempre o caso aqui. Um arquivo que
		// some ou um repositório aninhado falham só para si: o resto do diff continua útil.
		err := diffOutput(ctx, git, directory, diff, append(append([]string{"diff", "--no-index"}, flags...), "--", os.DevNull, path)...)
		var exit *exec.ExitError
		if err != nil && ctx.Err() != nil {
			return "", false, err
		}
		if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
			continue
		}
		if diff.overflow {
			return "", false, nil
		}
	}
	return diff.String(), true, nil
}

// diffOutput escreve só o stdout do Git em out: avisos do stderr não podem virar diff nem caminho.
func diffOutput(ctx context.Context, git, directory string, out *boundedBuffer, args ...string) error {
	command := exec.CommandContext(ctx, git, append(readOnlyGitArgs(directory), args...)...)
	command.Env = gitEnvironment(os.Environ())
	command.Stdout = out
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return err
		}
		return fmt.Errorf("consulta Git falhou em %q: %w", directory, err)
	}
	return nil
}

// boundedBuffer guarda até limit bytes e marca o que passou disso. O buffer não é embutido: o
// ReadFrom dele deixaria a cópia do exec passar por fora de Write e do limite.
type boundedBuffer struct {
	data     bytes.Buffer
	limit    int
	overflow bool
}

func (buffer *boundedBuffer) Write(data []byte) (int, error) {
	if room := buffer.limit - buffer.data.Len(); len(data) > room {
		buffer.overflow = true
		if room > 0 {
			buffer.data.Write(data[:room])
		}
		return len(data), nil
	}
	return buffer.data.Write(data)
}

func (buffer *boundedBuffer) String() string { return buffer.data.String() }
