package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/chathook"
	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/prompt"
	"github.com/WilliamSampaio/cerne-cli/internal/runtimeexec"
	"github.com/WilliamSampaio/cerne-cli/internal/skillinstall"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

type setupStep struct {
	dir            string
	args           []string
	needsWorkspace bool
}

type setupPlan struct {
	root, chat, implementer string
	steps                   []setupStep
	conversionDeclined      bool
	manifest                []byte
	workflowMissing         string
	cerneMissing            bool
	plain                   bool
}

var setupRuntimeAvailable = runtimeexec.Available

func (p *setupPlan) add(dir string, needsWorkspace bool, args ...string) {
	p.steps = append(p.steps, setupStep{dir: dir, needsWorkspace: needsWorkspace, args: args})
}

func setupQuestions(input io.Reader, output io.Writer, plain bool, state setupSituation, current string, pt bool) (setupPlan, error) {
	p := prompt.New(input, output, plain)
	plan := setupPlan{root: state.Root}
	choose := func(title string, options []prompt.Option, suggested int) (int, error) {
		invalid := setupText(pt, "Choose an available number.", "Escolha um número disponível.")
		return p.Select(title, options, suggested, invalid)
	}
	if state.Root == "" {
		var sourceMode, source string
		currentRepo := ""
		if !sameDirectory(current, state.Home) && current != filepath.VolumeName(current)+string(filepath.Separator) {
			if inspect, err := gitexec.FindLinkInspector(); err == nil {
				if repo, err := inspect(current); err == nil && repo.HasWorktree && !repo.IsBare {
					if !sameDirectory(repo.WorktreeRoot, state.Home) && repo.WorktreeRoot != filepath.VolumeName(repo.WorktreeRoot)+string(filepath.Separator) {
						currentRepo = repo.WorktreeRoot
					}
				}
			}
		}
		repoDetail := currentRepo
		if repoDetail == "" {
			repoDetail = setupText(pt, "not in a repository", "fora de um repositório")
		}
		choices := []prompt.Option{{Label: setupText(pt, "Current Git repository", "Repositório Git atual"), Detail: repoDetail, Disabled: currentRepo == ""}, {Label: setupText(pt, "Another repository", "Outro repositório")}, {Label: setupText(pt, "Clone a repository", "Clonar repositório")}, {Label: setupText(pt, "New project", "Projeto novo")}}
		selected, err := choose(setupText(pt, "Where is your code?", "Onde está o código?"), choices, 0)
		if err != nil {
			return plan, err
		}
		switch selected {
		case 0:
			sourceMode, source = "--source", currentRepo
		case 1:
			sourceMode = "--source"
			source, err = p.Text(setupText(pt, "Repository path", "Caminho do repositório"), "", func(value string) error {
				path := setupExpandPath(value, current, state.Home)
				inspect, e := gitexec.FindLinkInspector()
				if e == nil {
					var repo gitexec.LinkRepository
					repo, e = inspect(path)
					if e == nil && (repo.IsBare || !repo.HasWorktree) {
						e = errors.New(setupText(pt, "Choose a Git working tree.", "Escolha um repositório Git com arquivos de trabalho."))
					}
				}
				if e != nil {
					return errors.New(setupText(pt, "Choose an existing Git working tree.", "Escolha um repositório Git existente com arquivos de trabalho."))
				}
				return nil
			})
			if err != nil {
				return plan, err
			}
			source = setupExpandPath(source, current, state.Home)
		case 2:
			sourceMode = "--clone"
			source, err = p.Text(setupText(pt, "Clone origin", "Origem para clonar"), "", func(value string) error {
				_, e := gitexec.ClassifyCloneOrigin(current, setupCloneOrigin(value, current, state.Home))
				if e != nil {
					return errors.New(setupText(pt, "Enter a valid local path or HTTPS/SSH origin.", "Informe um caminho local ou origem HTTPS/SSH válida."))
				}
				return nil
			})
			if err != nil {
				return plan, err
			}
			if origin, err := gitexec.ClassifyCloneOrigin(current, setupCloneOrigin(source, current, state.Home)); err == nil {
				source = origin.Location
			}
		}
		name := "project"
		if sourceMode == "--source" {
			name = setupName(filepath.Base(source))
		}
		if sourceMode == "--clone" {
			name = setupName(strings.TrimSuffix(filepath.Base(source), ".git"))
		}
		base := current
		if sourceMode == "--source" {
			base = filepath.Dir(source)
		}
		suggested := filepath.Join(base, name+"-workspace")
		for n := 2; ; n++ {
			if _, err := os.Lstat(suggested); errors.Is(err, os.ErrNotExist) {
				break
			}
			if _, ok := workspace.FindRoot(suggested); ok {
				break
			}
			suggested = filepath.Join(base, fmt.Sprintf("%s-workspace-%d", name, n))
		}
		destination, err := p.Text(setupText(pt, "Where should the workspace be created?", "Onde criar o workspace?"), suggested, func(value string) error {
			path := setupExpandPath(value, current, state.Home)
			if err := workspace.ValidateName(filepath.Base(path)); err != nil {
				return errors.New(setupText(pt, "Choose a valid workspace name.", "Escolha um nome de workspace válido."))
			}
			if parent, err := os.Stat(filepath.Dir(path)); err != nil {
				return errors.New(setupText(pt, "The parent directory must exist.", "A pasta pai precisa existir."))
			} else if !parent.IsDir() {
				return errors.New(setupText(pt, "Parent is not a directory.", "A pasta pai não é um diretório."))
			}
			if _, err := os.Lstat(path); err == nil {
				if root, ok := workspace.FindRoot(path); !ok || !sameDirectory(root, path) {
					return errors.New(setupText(pt, "Destination exists.", "O destino já existe."))
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		})
		if err != nil {
			return plan, err
		}
		plan.root = setupExpandPath(destination, current, state.Home)
		if root, ok := workspace.FindRoot(plan.root); ok && sameDirectory(root, plan.root) {
			plan.root = root
			setupLine(output, "✓", setupText(pt, "This workspace already exists; continuing in it.", "Esse workspace já existe; continuando nele."))
			state, err = readSetupSituation(plan.root, state.Home, setupLookPath)
			if err != nil {
				return plan, err
			}
		} else {
			args := []string{"init", filepath.Base(plan.root)}
			if sourceMode != "" {
				args = append(args, sourceMode, source)
			}
			plan.add(filepath.Dir(plan.root), false, args...)
		}
	}
	plan.manifest = state.Manifest
	convert := true
	if state.ManifestOld {
		setupLine(output, "!", setupText(pt, "The manifest uses an old format. After converting it, everyone in this workspace needs a recent Cerne version.", "O manifesto usa um formato antigo. Depois da conversão, todos neste workspace precisam de uma versão recente do Cerne."))
		var err error
		convert, err = p.Confirm(setupText(pt, "Convert the manifest? [y/N]", "Converter o manifesto? [s/N]"))
		if err != nil {
			return plan, err
		}
		if convert {
			plan.add(plan.root, false, "migrate")
		}
	}
	if !convert {
		plan.conversionDeclined = true
	}
	chat := state.activeChat()
	if chat == "" && (state.Tools["claude"] || state.Tools["codex"]) {
		var choices []prompt.Option
		suggested := -1
		for i, name := range chathook.Chats {
			choices = append(choices, prompt.Option{Label: agentName(name), Detail: setupToolDetail(state.Tools[name], pt), Disabled: !state.Tools[name]})
			if suggested < 0 && state.Tools[name] {
				suggested = i
			}
		}
		choices = append(choices,
			prompt.Option{Label: agentName("antigravity"), Detail: setupText(pt, "can implement, but has no triage", "pode implementar, mas não tem triagem"), Disabled: true},
			prompt.Option{Label: setupText(pt, "Not now", "Agora não")})
		index, err := choose(setupText(pt, "Which chat do you talk to?", "Em qual chat você conversa?"), choices, suggested)
		if err != nil {
			return plan, err
		}
		if index < len(chathook.Chats) {
			chat = chathook.Chats[index]
		}
	}
	plan.chat = chat
	plan.cerneMissing = chat != "" && !state.Tools["cerne"]
	if chat != "" {
		if _, bound := state.Settings.Resolve(plan.root, "implementer"); !bound {
			choices, ids := []prompt.Option{{Label: setupText(pt, "This chat", "Este chat"), Detail: agentName(chat)}}, []string{""}
			available := false
			for _, name := range runtimeNames(state.Settings) {
				if name == chat || state.Settings.Blocked(plan.root, name) {
					continue
				}
				installed := setupRuntimeAvailable(name, state.Settings.Command(name))
				available = available || installed
				choices = append(choices, prompt.Option{Label: agentName(name), Detail: setupToolDetail(installed, pt), Disabled: !installed})
				ids = append(ids, name)
			}
			if available {
				index, err := choose(setupText(pt, "Who writes the code?", "Quem escreve o código?"), choices, 0)
				if err != nil {
					return plan, err
				}
				plan.implementer = ids[index]
			}
		}
	}
	workflow := state.Context.Workflow
	if convert && (workflow == nil || !workflow.Declared) {
		choices := []prompt.Option{{Label: setupText(pt, "Not now", "Agora não")}, {Label: "Spec Kit", Detail: setupToolDetail(state.Tools["speckit"], pt)}, {Label: "OpenSpec", Detail: setupToolDetail(state.Tools["openspec"], pt)}}
		index, err := choose(setupText(pt, "Use a specification workflow?", "Usar um workflow de especificação?"), choices, 0)
		if err != nil {
			return plan, err
		}
		if index > 0 {
			provider := []string{"", "speckit", "openspec"}[index]
			if state.Tools[provider] {
				if len(plan.steps) > 0 && plan.steps[0].args[0] == "init" {
					plan.steps[0].args = append(plan.steps[0].args, "--workflow", provider)
					if provider == "speckit" && chat != "" {
						plan.steps[0].args = append(plan.steps[0].args, "--runtime", chat)
					}
				} else {
					args := []string{"workflow", "setup", "--provider", provider}
					if provider == "speckit" && chat != "" {
						args = append(args, "--runtime", chat)
					}
					plan.add(plan.root, true, args...)
				}
			} else {
				plan.workflowMissing = provider
				origin := map[string]string{"speckit": "https://github.com/github/spec-kit", "openspec": "https://github.com/Fission-AI/OpenSpec"}[provider]
				command := map[string]string{"speckit": "specify", "openspec": "openspec"}[provider]
				setupLine(output, "!", fmt.Sprintf(setupText(pt, "The command %s was not found. Get it at %s and run cerne setup again.", "O comando %s não foi encontrado. Obtenha-o em %s e execute cerne setup de novo."), command, origin))
			}
		}
	} else if convert && workflow.State == workspace.ContextWorkflowPending && state.Tools[workflow.Provider] {
		plan.add(plan.root, true, "workflow", "setup")
	}
	if chat != "" {
		if !state.Triage[chat] && state.Tools["cerne"] && state.Settings.TriageEnabled(plan.root) {
			plan.add(plan.root, false, "triage", "install", chat)
		}
		chats := state.activeChats()
		if !slices.Contains(chats, chat) {
			chats = append(chats, chat)
		}
		for _, name := range chats {
			if state.skillsMissing(name) {
				plan.add(plan.root, true, "skill", "install", name)
				continue
			}
			for _, skill := range officialSkills {
				if state.skill(name, skill) != skillinstall.SkillOutdated {
					continue
				}
				if state.Machine[name][skill] == skillinstall.SkillOutdated {
					plan.add(plan.root, false, "skill", "install", name, skill, "--global")
				} else {
					plan.add(plan.root, true, "skill", "install", name, skill)
				}
			}
		}
		if plan.implementer != "" {
			plan.add(plan.root, true, "runtime", "set", "implementer", plan.implementer, "--workspace")
		}
	}
	return plan, nil
}

func setupText(pt bool, english, portuguese string) string {
	if pt {
		return portuguese
	}
	return english
}
func setupToolDetail(installed, pt bool) string {
	if installed {
		return setupText(pt, "installed", "instalado")
	}
	return setupText(pt, "not found", "não encontrado")
}
func setupExpandPath(value, current, home string) string {
	if value == "~" {
		value = home
	} else if strings.HasPrefix(value, "~/") {
		value = filepath.Join(home, value[2:])
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(current, value)
	}
	return filepath.Clean(value)
}

func setupCloneOrigin(value, current, home string) string {
	if value == "~" || strings.HasPrefix(value, "~/") {
		return setupExpandPath(value, current, home)
	}
	return value
}

func setupName(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	name := strings.Trim(b.String(), ".-_")
	if len(name) > 255 {
		name = name[:255]
	}
	if workspace.ValidateName(name) != nil {
		return "project"
	}
	return name
}
