package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/chathook"
	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/skillinstall"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

func setupLine(out io.Writer, icon, text string) {
	fmt.Fprintln(out, mark(out, icon)+" "+text)
}

func setupUnchanged(out io.Writer, pt bool) {
	fmt.Fprintln(out)
	setupLine(out, "–", setupText(pt, "Nothing changed.", "Nada foi alterado."))
}

// renderSituation is shared by the assistant and the home screen.
func renderSituation(out io.Writer, state setupSituation, pt bool) {
	type row struct{ icon, label, value string }
	rows := []row{{"✓", "Workspace", state.Root}}
	switch {
	case state.ManifestOld:
		rows = append(rows, row{"!", setupText(pt, "Manifest", "Manifesto"), setupText(pt, "old format", "formato antigo")})
	case state.Context.Status == workspace.Invalid:
		rows = append(rows, row{"✗", setupText(pt, "Manifest", "Manifesto"), setupText(pt, "has problems; see cerne doctor", "com problemas; veja cerne doctor")})
	}
	for _, origin := range state.Origins {
		value := setupText(pt, "origin not recorded", "origem não registrada")
		if origin.State == workspace.OriginStateDiffers {
			value = setupText(pt, "origin differs from the remote", "origem difere do remoto")
		}
		rows = append(rows, row{"!", origin.Name, value})
	}
	for _, chat := range chathook.Chats {
		icon, value := "–", setupText(pt, "not found", "não encontrado")
		if state.Triage[chat] || state.Tools[chat] {
			value = setupText(pt, "not connected", "não conectado")
			if state.Triage[chat] {
				icon, value = "✓", setupText(pt, "connected", "conectado")
			}
			skillIcon, skills := state.skillSummary(chat, pt)
			if state.Triage[chat] && skillIcon != "✓" {
				icon = skillIcon
			}
			value += ", " + skills
		}
		rows = append(rows, row{icon, agentName(chat), value})
	}
	if root := state.Root; !state.Settings.TriageEnabled(root) {
		rows = append(rows, row{"–", setupText(pt, "Triage", "Triagem"), setupText(pt, "off in this workspace", "desligada neste workspace")})
	}
	implementer := row{"✓", setupText(pt, "Implementer", "Implementador"), setupText(pt, "this chat", "este chat")}
	if binding, bound := state.Settings.Resolve(state.Root, "implementer"); bound {
		implementer.value = agentName(binding.Runtime)
		if state.Settings.Blocked(state.Root, binding.Runtime) {
			implementer.icon, implementer.value = "!", implementer.value+setupText(pt, " (blocked here)", " (impedido aqui)")
		}
	}
	rows = append(rows, implementer)
	if workflow := state.Context.Workflow; workflow != nil {
		icon, value := "–", setupText(pt, "none", "nenhum")
		if workflow.Declared {
			icon, value = "✓", workflowName(workflow.Provider)
			switch workflow.State {
			case workspace.ContextWorkflowPending:
				icon, value = "!", value+setupText(pt, " (not prepared)", " (não preparado)")
			case workspace.ContextWorkflowInvalid:
				icon, value = "✗", value+setupText(pt, " (has problems)", " (com problemas)")
			}
		}
		rows = append(rows, row{icon, "Workflow", value})
	}
	labels := make([]string, len(rows))
	for i, row := range rows {
		labels[i] = row.label
	}
	width := columnWidth(labels)
	for _, row := range rows {
		fmt.Fprintln(out, "  "+mark(out, row.icon)+" "+alignedField(out, row.label, width, row.value))
	}
}

func (state setupSituation) skillSummary(chat string, pt bool) (string, string) {
	if state.skillsMissing(chat) {
		return "–", setupText(pt, "no Cerne skills", "sem skills do Cerne")
	}
	unmanaged := false
	for _, skill := range officialSkills {
		switch state.skill(chat, skill) {
		case skillinstall.SkillOutdated:
			return "!", setupText(pt, "outdated skills", "skills desatualizadas")
		case skillinstall.SkillUnmanaged:
			unmanaged = true
		}
	}
	if unmanaged {
		return "!", setupText(pt, "a skill was not installed by Cerne", "há skill que não foi instalada pelo Cerne")
	}
	return "✓", setupText(pt, "current skills", "skills atuais")
}

func workflowName(provider string) string {
	switch provider {
	case "speckit":
		return "Spec Kit"
	case "openspec":
		return "OpenSpec"
	}
	return provider
}

// renderSetupSummary lists every effect before the only confirmation.
func renderSetupSummary(out io.Writer, plan setupPlan, state setupSituation, pt bool) {
	var personal, notes []string
	note := func(list *[]string, values ...string) {
		for _, value := range values {
			if !slices.Contains(*list, value) {
				*list = append(*list, value)
			}
		}
	}
	fmt.Fprintln(out, "\n"+styledText(out, setupText(pt, "What will be done", "O que será feito"), ansiBold))
	for _, step := range plan.steps {
		fmt.Fprintln(out, "\n  "+setupStepDescription(step.args, pt))
		detail := func(text string) { fmt.Fprintln(out, "    "+text) }
		detail(styledText(out, "cerne "+shellCommand(step.args...), ansiDim))
		switch step.args[0] {
		case "init":
			detail(setupText(pt, "Creates ", "Cria ") + plan.root)
			if slices.Contains(step.args, "--source") {
				detail(setupText(pt, "The code repository is linked and stays as it is.", "O repositório de código é vinculado e continua como está."))
			}
			if slices.Contains(step.args, "--clone") {
				note(&notes, setupText(pt, "The clone uses the network. As in cerne init --clone, Git does not ask for credentials.", "O clone usa a rede. Como em cerne init --clone, o Git não pede credenciais."))
			}
		case "link":
			detail(setupText(pt, "Records the origin in ", "Grava a origem em ") + filepath.Join(plan.root, "knowledge", "cerne.json"))
		case "workflow":
			detail(setupText(pt, "Adds files to ", "Acrescenta arquivos em ") + filepath.Join(plan.root, "knowledge"))
			detail(setupText(pt, "Existing documents stay as they are.", "Os documentos existentes continuam como estão."))
		case "triage":
			detail(setupText(pt, "Each message in this chat, in any Cerne workspace, gets the triage rules.", "Cada mensagem nesse chat, em qualquer workspace Cerne, recebe as regras da triagem."))
			chat := step.args[2]
			folder := chathook.Directory(chat, state.Home, os.LookupEnv)
			if chat == "codex" {
				note(&personal, filepath.Join(folder, "hooks.json"), filepath.Join(folder, "rules", "cerne.rules"))
			} else {
				note(&personal, filepath.Join(folder, "settings.json"))
			}
			note(&personal, delegation.SettingsPath(state.Home))
		case "runtime":
			detail(setupText(pt, "Only in this workspace.", "Somente neste workspace."))
			note(&personal, delegation.SettingsPath(state.Home))
		case "skill":
			chat := step.args[2]
			global := slices.Contains(step.args, "--global")
			folder, _ := skillinstall.WorkspacePath(plan.root, chat, skillinstall.RepoPolishSkill)
			if global {
				folder, _ = skillinstall.TargetPath(state.Home, chat, skillinstall.RepoPolishSkill)
			}
			folder = filepath.Dir(folder)
			note(&personal, filepath.Join(state.Home, ".cerne", "audit"))
			if global {
				note(&personal, filepath.Join(folder, step.args[3]))
				detail(setupText(pt, "Applies to all your projects.", "Vale para todos os seus projetos."))
				break
			}
			detail(setupText(pt, "Only in this workspace: ", "Somente neste workspace: ") + folder)
			if len(step.args) == 3 {
				detail(setupText(pt, "ponytail changes how the agent writes code here. To remove it, delete:", "A ponytail muda como o agente escreve código aqui. Para removê-la, exclua:"))
				detail(filepath.Join(folder, "ponytail"))
				note(&notes, setupText(pt, "The repo-polish and ponytail skills are downloaded from github.com.", "As skills repo-polish e ponytail são baixadas de github.com."))
			}
		}
		for i, arg := range step.args[:len(step.args)-1] {
			if arg == "--runtime" {
				folder := ".agents"
				if step.args[i+1] == "claude" {
					folder = ".claude"
				}
				detail(setupText(pt, "Gives the chat access in ", "Dá acesso ao chat em ") + filepath.Join(plan.root, folder))
			}
		}
	}
	if plan.chat != "" {
		implementer := plan.implementer
		if implementer == "" {
			implementer = plan.chat
			if binding, bound := state.Settings.Resolve(plan.root, "implementer"); bound {
				implementer = binding.Runtime
			}
		}
		note(&notes, fmt.Sprintf(setupText(pt, "When %s implements, the task and the files it reads may be sent to its vendor.", "Quando %s implementar, a tarefa e os arquivos lidos podem ser enviados ao fornecedor dele."), agentName(implementer)))
	}
	list := func(title string, items []string) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintln(out, "\n"+styledText(out, title, ansiBold))
		for _, item := range items {
			fmt.Fprintln(out, "  "+item)
		}
	}
	list(setupText(pt, "Changes in your home folder", "O que muda na sua pasta pessoal"), personal)
	list(setupText(pt, "Network and privacy", "Rede e privacidade"), notes)
	fmt.Fprintln(out)
}

func setupStepDescription(args []string, pt bool) string {
	switch args[0] {
	case "init":
		return setupText(pt, "Create the workspace", "Criar o workspace")
	case "link":
		name := filepath.Base(args[1])
		if len(args) == 4 && args[2] == "--as" {
			name = args[3]
		}
		return setupText(pt, "Record the origin of ", "Registrar a origem de ") + name
	case "workflow":
		for i, arg := range args {
			if arg == "--provider" && i+1 < len(args) {
				return setupText(pt, "Prepare ", "Preparar o ") + workflowName(args[i+1])
			}
		}
		return setupText(pt, "Prepare the workflow", "Preparar o workflow")
	case "skill":
		if len(args) > 3 {
			return setupText(pt, "Update skill ", "Atualizar a skill ") + args[3] + setupText(pt, " in ", " no ") + agentName(args[2])
		}
		return setupText(pt, "Install the skills for ", "Instalar as skills para o ") + agentName(args[2])
	case "triage":
		return setupText(pt, "Connect ", "Conectar o ") + agentName(args[2])
	case "runtime":
		return setupText(pt, "Implement with ", "Implementar com o ") + agentName(args[3])
	}
	return strings.Join(args, " ")
}

// setupPendingNext shows what the user must do first and reports whether there was something.
func setupPendingNext(out io.Writer, plan setupPlan, pt bool) bool {
	switch {
	case plan.manifestOutdated:
		fmt.Fprintln(out, nextStep(out, "cerne doctor", setupText(pt, "after rewriting knowledge/cerne.json in format 3", "depois de reescrever knowledge/cerne.json no formato 3")))
	case plan.workflowMissing != "":
		fmt.Fprintln(out, nextStep(out, "cerne setup", setupText(pt, "after installing ", "depois de instalar ")+workflowName(plan.workflowMissing)))
	case plan.cerneMissing:
		fmt.Fprintln(out, nextStep(out, "cerne setup", setupText(pt, "after adding cerne to PATH", "depois de acrescentar o cerne ao PATH")))
	default:
		return false
	}
	return true
}

func setupReady(out io.Writer, root, current, chat string, pt bool) {
	if chat == "" {
		setupLine(out, "✓", setupText(pt, "The workspace is ready, without a connected chat.", "O workspace está pronto, sem um chat conectado."))
		fmt.Fprintln(out, nextStep(out, "cerne setup", setupText(pt, "when you want to connect Claude Code or Codex", "quando quiser conectar o Claude Code ou o Codex")))
		return
	}
	setupLine(out, "✓", setupText(pt, "Everything is ready.", "Tudo está pronto."))
	fmt.Fprintln(out, nextStep(out, openChatCommand(root, current, chat), setupText(pt, "open the chat and ask for something", "abra o chat e faça um pedido")))
	if chat == "codex" {
		fmt.Fprintln(out, "  "+setupText(pt, "The first time, approve the Cerne hook in /hooks.", "Na primeira vez, aprove o hook do Cerne em /hooks."))
	}
	fmt.Fprintln(out, "  "+setupText(pt, "If the chat was already open, restart it.", "Se o chat já estava aberto, reinicie-o."))
}
