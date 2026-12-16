package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
)

// executeSetupPlan runs each step through the same function that serves the command line.
func executeSetupPlan(plan setupPlan, out io.Writer, messages localizer, home, current string, pt bool) int {
	if plan.manifest != nil {
		manifest, err := os.ReadFile(filepath.Join(plan.root, "knowledge", "cerne.json"))
		if err != nil || !bytes.Equal(manifest, plan.manifest) {
			setupLine(out, "✗", setupText(pt, "The workspace manifest changed in the meantime. Nothing was done.", "O manifesto do workspace mudou nesse meio-tempo. Nada foi feito."))
			fmt.Fprintln(out, nextStep(out, "cerne setup", setupText(pt, "start again", "comece novamente")))
			return 1
		}
	}
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	failed, workspaceFailed, interrupted := false, false, false
	for _, step := range plan.steps {
		select {
		case <-interrupt:
			interrupted = true
		default:
		}
		description := setupStepDescription(step.args, pt)
		if interrupted || workspaceFailed && step.needsWorkspace {
			setupLine(out, "–", description+setupText(pt, ": not run", ": não executado"))
			continue
		}
		setupProgress(out, description, plan.plain)
		output, status := runSetupStep(step, messages, home)
		icon := "✓"
		if status != 0 {
			icon, failed = "✗", true
			workspaceFailed = workspaceFailed || step.args[0] == "init" || step.args[0] == "migrate"
		} else if output != "" {
			icon = "!"
		}
		setupLine(out, icon, description)
		for _, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
			if line != "" {
				fmt.Fprintln(out, "  "+presentLine(out, line))
			}
		}
		select {
		case <-interrupt:
			interrupted = true
		default:
		}
	}
	fmt.Fprintln(out)
	if interrupted || failed {
		text := setupText(pt, "Some steps failed. The completed ones were kept.", "Algumas etapas falharam. As concluídas foram mantidas.")
		if interrupted {
			text = setupText(pt, "Interrupted. The completed steps were kept.", "Interrompido. As etapas concluídas foram mantidas.")
		}
		setupLine(out, "!", text)
		fmt.Fprintln(out, nextStep(out, "cerne setup", setupText(pt, "continue from what is missing", "continue do que falta")))
		return 1
	}
	if !setupPendingNext(out, plan, pt) {
		setupReady(out, plan.root, current, plan.chat, pt)
	}
	return 0
}

// runSetupStep returns the diagnostics of the step. Its regular output is replaced by the step line.
func runSetupStep(step setupStep, messages localizer, home string) (string, int) {
	previous := currentDirectory
	currentDirectory = func() (string, error) { return step.dir, nil }
	defer func() { currentDirectory = previous }()
	var diagnostics bytes.Buffer
	status := runLocalized(step.args, io.Discard, &diagnostics, messages, home)
	return diagnostics.String(), status
}

// setupProgress shows the running step. The final line takes its place when the terminal allows.
func setupProgress(out io.Writer, description string, plain bool) {
	if plain || !layoutEnabled(out) {
		fmt.Fprintln(out, "… "+description)
		return
	}
	fmt.Fprint(out, styledText(out, "… "+description, ansiDim)+"\r")
}
