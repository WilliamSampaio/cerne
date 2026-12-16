package main

import (
	"fmt"
	"io"
	"os"

	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

// runHome answers `cerne` without arguments in a terminal. It only reads local state.
func runHome(stdout, stderr io.Writer, messages localizer, home string) int {
	pt := string(messages.language) == "pt-BR"
	current, err := currentDirectory()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.cwd"))
		return 1
	}
	state, err := readSetupSituation(current, home, setupLookPath)
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	if state.Root == "" {
		fmt.Fprintln(stdout, heading(stdout, "Cerne", version))
		fmt.Fprintln(stdout, "  "+setupText(pt, "Keeps your project's knowledge next to its code and gives AI agents the same rules.", "Guarda o conhecimento do projeto ao lado do código e dá as mesmas regras aos agentes de IA."))
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, nextStep(stdout, "cerne setup", setupText(pt, "set up a project in a few questions", "configure um projeto em poucas perguntas")))
	} else {
		fmt.Fprintln(stdout, heading(stdout, state.name(), "Cerne "+version))
		fmt.Fprintln(stdout)
		renderSituation(stdout, state, pt)
		fmt.Fprintln(stdout)
		command, explanation := suggestedStep(state, current, pt)
		fmt.Fprintln(stdout, nextStep(stdout, command, explanation))
	}
	fmt.Fprintln(stdout, "  "+styledText(stdout, setupText(pt, "All commands: cerne --help", "Todos os comandos: cerne --help"), ansiDim))
	return 0
}

// suggestedStep is the single next step for a person in a workspace.
func suggestedStep(state setupSituation, current string, pt bool) (string, string) {
	if state.Context.Status == workspace.Invalid && !state.ManifestOld {
		return "cerne doctor", setupText(pt, "see what is wrong with the workspace", "veja o que há de errado no workspace")
	}
	if state.Pending {
		return "cerne setup", setupText(pt, "finish the setup", "conclua a configuração")
	}
	if chat := state.activeChat(); chat != "" {
		return openChatCommand(state.Root, current, chat), setupText(pt, "open the chat", "abra o chat")
	}
	return "cerne context", setupText(pt, "see the project paths", "veja os caminhos do projeto")
}

// suggestSetup ends init and restore in a terminal while there is something left to set up.
func suggestSetup(stdout io.Writer, root string, messages localizer) {
	if !layoutEnabled(stdout) {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	state, err := readSetupSituation(root, home, setupLookPath)
	if err != nil || !sameDirectory(state.Root, root) || !state.Pending {
		return
	}
	pt := string(messages.language) == "pt-BR"
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, nextStep(stdout, openChatCommand(root, "", "cerne setup"), setupText(pt, "connect your chat", "conecte o seu chat")))
}
