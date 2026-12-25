// Package runtimeexec executa uma tarefa em um agente externo, com os limites que cada um oferece.
package runtimeexec

import (
	"context"
	"errors"
	"github.com/WilliamSampaio/cerne-cli/internal/proctree"
	"io"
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

var modelTimeout = 15 * time.Second

type Request struct {
	Repository string
	Task       string
	Model      string
	Effort     string
	// References são caminhos absolutos fora do repositório que a tarefa pode ler.
	References []string
	// Write permite alterar arquivos do repositório. Sem ele, a tarefa só lê.
	Write bool
}

type Result struct {
	Output string
	Usage  *Usage
	// Steps são as chamadas de ferramenta do agente, quando ele as informa.
	Steps []Step
	// Diagnostic é o fim da saída de erro, para explicar uma falha.
	Diagnostic string
}

// Usage contains token counts reported by the runtime. Input includes cached input.
type Usage struct {
	InputTokens       int64 `json:"input_tokens"`
	CachedInputTokens int64 `json:"cached_input_tokens"`
	OutputTokens      int64 `json:"output_tokens"`
}

type adapter struct {
	// prepare, opcional, pode recusar ou ajustar o pedido antes de iniciar. A função devolvida é chamada
	// quando a execução termina.
	prepare     func(*Request) (func(), error)
	arguments   func(Request) []string
	parse       func([]byte) (string, error)
	usage       func([]byte) *Usage
	readLimits  []string
	writeLimits []string
	// environment, opcional, devolve variáveis que substituem as herdadas.
	environment func(Request) []string
	models      *modelQuery
}

var adapters = map[string]adapter{"codex": codex, "claude": claude, "antigravity": antigravity}

// find devolve o adaptador e o executável. command é o comando declarado pelo usuário, ou nil; um nome
// com suporte pronto nunca o usa.
func find(name string, command []string) (adapter, string) {
	if builtin, ok := adapters[name]; ok {
		if name == "antigravity" {
			return builtin, "agy"
		}
		return builtin, name
	}
	if len(command) == 0 {
		return adapter{}, ""
	}
	return custom(command), command[0]
}

// locate aceita um nome do PATH ou um caminho absoluto. Um caminho relativo poderia executar um arquivo
// do repositório.
func locate(executable string) (string, error) {
	path, err := exec.LookPath(executable)
	if err != nil || !filepath.IsAbs(path) {
		return "", ErrUnavailable
	}
	return path, nil
}

// Available informa se o runtime pode ser executado.
func Available(name string, command []string) bool {
	_, executable := find(name, command)
	_, err := locate(executable)
	return err == nil
}

// Limits devolve o que o runtime não garante em uma tarefa que só lê ou que também escreve.
func Limits(name string, command []string, write bool) []string {
	adapter, _ := find(name, command)
	if write {
		return adapter.writeLimits
	}
	return adapter.readLimits
}

// Run executa uma tarefa. O cancelamento de ctx encerra o agente e os processos que ele iniciou.
func Run(ctx context.Context, name string, declared []string, request Request) (Result, error) {
	adapter, executable := find(name, declared)
	executable, err := locate(executable)
	if err != nil {
		return Result{}, err
	}
	if adapter.prepare != nil {
		finish, err := adapter.prepare(&request)
		if err != nil {
			return Result{}, err
		}
		defer finish()
	}
	stdout, stderr := &limitedBuffer{limit: maxOutput}, &tailBuffer{limit: maxDiagnostic}
	var output io.Writer = stdout
	var results *resultLineBuffer
	var codexEvents *codexEventReader
	var claudeEvents *claudeEventReader
	if name == "claude" {
		claudeEvents = &claudeEventReader{repository: request.Repository}
		results = &resultLineBuffer{onLine: claudeEvents.accept}
		output = results
	} else if name == "codex" {
		codexEvents = &codexEventReader{}
		results = &resultLineBuffer{onLine: codexEvents.accept}
		output = results
	} else if name == "antigravity" {
		results = &resultLineBuffer{}
		output = results
	}
	command := externalCommand(ctx, executable, adapter.arguments(request), request.Repository, request.Task, output, stderr)
	if adapter.environment != nil {
		command.Env = append(command.Env, adapter.environment(request)...)
	}
	err = proctree.Run(command)
	result := Result{Diagnostic: strings.TrimSpace(strings.ToValidUTF8(string(stderr.data), ""))}
	if results != nil {
		results.finish()
		if codexEvents != nil {
			result.Output = strings.TrimSpace(strings.ToValidUTF8(codexEvents.answer, "�"))
			result.Usage = codexEvents.usage
			result.Diagnostic = appendDiagnostic(result.Diagnostic, codexEvents.diagnostic)
			result.Steps = codexEvents.steps
		} else if claudeEvents != nil {
			stdout.data = claudeEvents.final()
		} else {
			stdout.data = results.data
		}
	}
	var parseErr error
	if codexEvents == nil {
		var parsed string
		parsed, parseErr = adapter.parse(stdout.data)
		result.Output = strings.TrimSpace(strings.ToValidUTF8(parsed, "�"))
		if claudeEvents != nil {
			result.Usage, result.Steps = claudeEvents.usage(), claudeEvents.steps
		} else if adapter.usage != nil {
			result.Usage = adapter.usage(stdout.data)
		}
		if parseErr != nil && !errors.Is(parseErr, ErrNoResult) {
			result.Diagnostic = appendDiagnostic(result.Diagnostic, parseErr.Error())
		}
	}
	if codexEvents != nil {
		parseErr = codexEvents.failed
	}
	if ctx.Err() != nil {
		result.Output = ""
		return result, ctx.Err()
	}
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

func externalCommand(ctx context.Context, executable string, args []string, dir, input string, stdout, stderr io.Writer) *exec.Cmd {
	command := exec.CommandContext(ctx, executable, args...)
	command.Dir = dir
	// Em uma variável repetida, vale o último valor.
	command.Env = append(os.Environ(), DelegationVariable+"=1")
	command.Stdin = strings.NewReader(input)
	command.Stdout, command.Stderr = stdout, stderr
	command.WaitDelay = killDelay
	return command
}

func appendDiagnostic(stderr, event string) string {
	if event == "" {
		return stderr
	}
	if len(event) > maxDiagnostic/2 {
		event = strings.ToValidUTF8(event[:maxDiagnostic/2], "")
	}
	room := maxDiagnostic - len(event) - 1
	if stderr == "" {
		return event
	}
	if len(stderr) > room {
		stderr = strings.ToValidUTF8(stderr[len(stderr)-room:], "")
	}
	return stderr + "\n" + event
}

// limitedBuffer guarda o começo e descarta o excesso, sem bloquear o agente.
type limitedBuffer struct {
	data     []byte
	limit    int
	overflow bool
}

func (buffer *limitedBuffer) Write(data []byte) (int, error) {
	if len(data) > buffer.limit-len(buffer.data) {
		buffer.overflow = true
	}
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
