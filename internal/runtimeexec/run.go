// Package runtimeexec executa uma tarefa em um agente externo, com os limites que cada um oferece.
package runtimeexec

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
	// ErrUnavailable indica runtime ausente do PATH ou sem suporte nesta versão.
	ErrUnavailable = errors.New("runtime indisponível")
	// ErrNoResult indica um agente que terminou sem devolver resposta utilizável.
	ErrNoResult = errors.New("runtime sem resultado")
)

// Limites que o runtime não garante, informados ao usuário.
const (
	LimitReads       = "reads-not-contained"
	LimitShellWrites = "shell-writes-not-contained"
)

// DelegationVariable marca os processos de um agente delegado: impede que ele delegue de novo e
// silencia a triagem.
const DelegationVariable = "CERNE_DELEGATION"

const (
	maxOutput     = 8 << 20
	maxDiagnostic = 2000
	killDelay     = 5 * time.Second
)

type Request struct {
	Repository string
	Task       string
	Model      string
	// References são caminhos absolutos fora do repositório que a tarefa pode ler.
	References []string
	// Write permite alterar arquivos do repositório. Sem ele, a tarefa só lê.
	Write bool
}

type Result struct {
	Output string
	// Diagnostic é o fim da saída de erro, para explicar uma falha.
	Diagnostic string
}

type adapter struct {
	arguments   func(Request) []string
	parse       func([]byte) (string, error)
	readLimits  []string
	writeLimits []string
}

var adapters = map[string]adapter{"codex": codex, "claude": claude}

// Available informa se o runtime pode ser executado.
func Available(name string) bool {
	_, ok := adapters[name]
	_, err := exec.LookPath(name)
	return ok && err == nil
}

// Limits devolve o que o runtime não garante em uma tarefa que só lê ou que também escreve.
func Limits(name string, write bool) []string {
	if write {
		return adapters[name].writeLimits
	}
	return adapters[name].readLimits
}

// Run executa uma tarefa. O cancelamento de ctx encerra o agente e os processos que ele iniciou.
func Run(ctx context.Context, name string, request Request) (Result, error) {
	adapter, ok := adapters[name]
	if !ok {
		return Result{}, ErrUnavailable
	}
	executable, err := exec.LookPath(name)
	if err != nil {
		return Result{}, ErrUnavailable
	}
	if executable, err = filepath.Abs(executable); err != nil {
		return Result{}, ErrUnavailable
	}
	stdout, stderr := &limitedBuffer{limit: maxOutput}, &tailBuffer{limit: maxDiagnostic}
	command := exec.CommandContext(ctx, executable, adapter.arguments(request)...)
	command.Dir = request.Repository
	command.Env = append(os.Environ(), DelegationVariable+"=1")
	command.Stdin = strings.NewReader(request.Task)
	command.Stdout, command.Stderr = stdout, stderr
	command.WaitDelay = killDelay
	err = runTree(command)
	result := Result{Diagnostic: strings.TrimSpace(strings.ToValidUTF8(string(stderr.data), ""))}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	output, parseErr := adapter.parse(stdout.data)
	result.Output = strings.TrimSpace(strings.ToValidUTF8(output, "�"))
	if err != nil {
		return result, err
	}
	if parseErr != nil {
		return result, parseErr
	}
	if result.Output == "" {
		return result, ErrNoResult
	}
	return result, nil
}

// limitedBuffer guarda o começo e descarta o excesso, sem bloquear o agente.
type limitedBuffer struct {
	data  []byte
	limit int
}

func (buffer *limitedBuffer) Write(data []byte) (int, error) {
	if room := buffer.limit - len(buffer.data); room > 0 {
		buffer.data = append(buffer.data, data[:min(room, len(data))]...)
	}
	return len(data), nil
}

// tailBuffer guarda somente o fim.
type tailBuffer struct {
	data  []byte
	limit int
}

func (buffer *tailBuffer) Write(data []byte) (int, error) {
	buffer.data = append(buffer.data, data...)
	if excess := len(buffer.data) - buffer.limit; excess > 0 {
		buffer.data = append([]byte(nil), buffer.data[excess:]...)
	}
	return len(data), nil
}
