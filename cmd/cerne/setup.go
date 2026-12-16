package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/WilliamSampaio/cerne-cli/internal/prompt"
)

var setupIsTerminal = func(value io.Writer) bool {
	file, ok := value.(*os.File)
	return ok && terminalInput(file)
}

var setupInput = func() io.Reader { return os.Stdin }
var setupInputIsTerminal = func() bool { return terminalInput(os.Stdin) }

func runSetup(args []string, stdout, stderr io.Writer, messages localizer, home string) int {
	pt := string(messages.language) == "pt-BR"
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, setupText(pt, setupHelpEN, setupHelpPT))
		return 0
	}
	if len(args) > 1 || len(args) == 1 && args[0] != "--plain" {
		fmt.Fprint(stderr, setupText(pt, "error: invalid argument\nusage: cerne setup [--plain]\n", "erro: argumento inválido\nuso: cerne setup [--plain]\n"))
		return 2
	}
	if !setupInputIsTerminal() || !setupIsTerminal(stdout) {
		fmt.Fprint(stderr, setupText(pt,
			"error: cerne setup needs a terminal\ncorrection: run cerne init, cerne migrate, cerne workflow setup, cerne skill install, cerne triage install, and cerne runtime set separately\n",
			"erro: cerne setup precisa de um terminal\ncorreção: execute cerne init, cerne migrate, cerne workflow setup, cerne skill install, cerne triage install e cerne runtime set separadamente\n"))
		return 1
	}
	current, err := currentDirectory()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.cwd"))
		return 1
	}
	state, err := readSetupSituation(current, home, setupLookPath)
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	fmt.Fprintln(stdout, heading(stdout, setupText(pt, "Set up Cerne", "Configurar o Cerne"), state.name()))
	fmt.Fprintln(stdout)
	if state.Root != "" {
		renderSituation(stdout, state, pt)
		fmt.Fprintln(stdout)
		if state.complete() {
			setupReady(stdout, state.Root, current, state.activeChat(), pt)
			return 0
		}
	}
	if !state.Tools["cerne"] {
		setupLine(stdout, "!", setupText(pt, "cerne is not in PATH, and triage needs it. Add its folder first:", "cerne não está no PATH, e a triagem precisa dele. Antes, acrescente a pasta:"))
		if executable, err := os.Executable(); err == nil {
			folder := filepath.Dir(executable)
			if runtime.GOOS == "windows" {
				fmt.Fprintln(stdout, "  "+folder)
			} else {
				fmt.Fprintf(stdout, "  export PATH=\"%s:$PATH\"\n", folder)
			}
		}
		fmt.Fprintln(stdout)
	}
	plain := len(args) == 1 || os.Getenv("TERM") == "dumb"
	plan, err := setupQuestions(setupInput(), stdout, plain, state, current, pt)
	if err != nil {
		if errors.Is(err, prompt.ErrCancelled) {
			setupUnchanged(stdout, pt)
			return 0
		}
		return renderDelegationFailure(stderr, messages, err)
	}
	if len(plan.steps) == 0 {
		fmt.Fprintln(stdout)
		if !setupPendingNext(stdout, plan, pt) {
			setupReady(stdout, plan.root, current, plan.chat, pt)
		}
		return 0
	}
	renderSetupSummary(stdout, plan, state, pt)
	accepted, err := prompt.New(setupInput(), stdout, plain).Confirm(setupText(pt, "Apply? [y/N]", "Aplicar? [s/N]"))
	if err != nil || !accepted {
		setupUnchanged(stdout, pt)
		return 0
	}
	fmt.Fprintln(stdout)
	plan.plain = plain
	return executeSetupPlan(plan, stdout, messages, home, current, pt)
}

const setupHelpEN = `Set up a Cerne workspace and chat.

Usage:
  cerne setup [--plain]
  cerne setup --help

Requires an interactive terminal. --plain uses numbered choices. Shows every change
and asks once before writing. Enter or no refuses; refusal exits with status 0.
Errors exit with status 1; invalid arguments exit with status 2.
Run cerne setup again to finish any failed steps.
`

const setupHelpPT = `Configura um workspace Cerne e o chat.

Uso:
  cerne setup [--plain]
  cerne setup --help

Exige um terminal interativo. --plain usa escolhas por número. Mostra todas as
alterações e confirma uma vez antes de gravar. Enter ou não recusa, com status 0.
Falhas retornam 1; argumentos inválidos retornam 2.
Execute cerne setup novamente para concluir etapas que falharam.
`
