package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/skillinstall"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const skillHelp = `Instala o portfólio de skills do Cerne no workspace ancestral mais próximo por padrão.

Uso:
  cerne skill install <codex|claude|antigravity> [--global]
  cerne skill install <codex|claude|antigravity> <cerne-context|repo-polish|ponytail> [--global]
  cerne skill install --help
  cerne skill --help

Destinos:
  Por padrão, Claude Code usa <workspace>/.claude/skills; Codex e Antigravity
  usam <workspace>/.agents/skills. Essas skills afetam só este projeto.
  --global instala para todos os projetos: Claude Code usa ~/.claude/skills,
  Codex ~/.codex/skills e Antigravity ~/.gemini/config/skills.
  Se o agente já carrega uma cópia da máquina igual ou mais nova, o Cerne a usa.
  Cópias mais antigas ou não reconhecidas impedem aquela skill.

Pacote:
  Usa o pacote oficial cerne-skills incorporado ao binário, sem rede. O
  manifesto, a skill solicitada, o adaptador do agente e o schema
  cerne.context.v1 são validados antes de alterar o destino.

Skill de terceiros:
  repo-polish 0.1.2 (MIT) avalia a apresentação de repositórios GitHub.
  Origem: https://github.com/WilliamSampaio/repo-polish
  Não vem no binário: o Cerne a baixa com Git, sem credenciais, e confere a
  revisão e a integridade fixadas nesta versão antes de instalar. Nada dela é
  executado na instalação. Para usá-la é preciso Python 3.11+, Git e internet.
  Se você já tem a mesma versão ou uma mais nova no perfil do agente, ou em
  ~/.agents/skills para codex e antigravity, o Cerne usa a sua cópia e não baixa nada.
  Sem o nome de uma skill, ela é instalada depois das oficiais; se falhar, as
  oficiais permanecem e o comando avisa em stderr com status 0. Pedida pelo
  nome, a falha retorna status 1.
  ponytail 5.4.0 (MIT) muda como o agente escreve código só neste projeto por padrão;
  com --global afeta todos os seus projetos.
  Origem: https://github.com/DietrichGebert/ponytail
  "stop ponytail" a desliga nesta conversa. Excluir a pasta da skill a remove;
  instalar o portfólio novamente a traz de volta. Segue as mesmas regras de
  download fixado, integridade e cópias existentes.

Saídas:
  Sucesso e ajuda usam stdout. Falhas usam stderr.
  Status 0: instalada, já instalada ou atualizada; 1: falha operacional;
  2: uso inválido.

Efeitos:
  Cria auditoria privada em ~/.cerne/audit. Recusa destino desconhecido,
  symlinks e pacote incompatível; reinstalação da mesma versão é no-op.

Exemplos:
  cerne skill install codex
  cerne skill install antigravity repo-polish
  cerne skill install claude repo-polish
  cerne skill install claude ponytail --global
`

// retiredSkills were official skills; asking for one explains where it went.
var retiredSkills = map[string]bool{"cerne-git-workflow": true, "cerne-product-discovery": true}

func runSkill(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" || len(args) == 2 && args[0] == "install" && args[1] == "--help" {
		fmt.Fprint(stdout, messages.text(messageSkillHelp))
		return 0
	}
	if len(args) < 2 || args[0] != "install" {
		fmt.Fprint(stderr, messages.text("skill.usage"))
		return 2
	}
	global := false
	var positionals []string
	for _, arg := range args[1:] {
		if arg == "--global" {
			if global {
				fmt.Fprint(stderr, messages.text("skill.usage"))
				return 2
			}
			global = true
		} else if strings.HasPrefix(arg, "-") {
			fmt.Fprint(stderr, messages.text("skill.usage"))
			return 2
		} else {
			positionals = append(positionals, arg)
		}
	}
	if len(positionals) < 1 || len(positionals) > 2 || !skillinstall.SupportedRuntime(positionals[0]) {
		fmt.Fprint(stderr, messages.text("skill.usage"))
		return 2
	}
	agent := positionals[0]
	skill := skillinstall.SkillName
	if len(positionals) == 2 {
		skill = positionals[1]
	}
	if len(positionals) == 2 && retiredSkills[skill] {
		fmt.Fprint(stderr, messages.text(messageID("skill.retired."+skill)))
		return 2
	}
	if len(positionals) == 2 && !skillinstall.SupportsSkill(agent, skill) {
		fmt.Fprint(stderr, messages.text("skill.usage"))
		return 2
	}
	root := ""
	if !global {
		current, err := currentDirectory()
		if err == nil {
			root, _ = workspace.FindRoot(current)
		}
		if root == "" {
			fmt.Fprint(stderr, messages.text("skill.workspace-required"))
			return 1
		}
	}
	skills := []string{skill}
	if len(positionals) == 1 {
		skills = skillinstall.SupportedSkills(agent)
	}
	failed := false
	for _, skill := range skills {
		result, err := skillinstall.Install(agent, skillinstall.Options{Skill: skill, WorkspaceRoot: root})
		entry, thirdParty := skillinstall.ThirdParty(skill)
		if err != nil {
			var failure skillinstall.Failure
			id := messageID("skill.failure.default")
			if errors.As(err, &failure) {
				if _, ok := messages.find(messageID("skill.failure." + failure.Code)); ok {
					id = messageID("skill.failure." + failure.Code)
				}
			}
			text := messages.text(id)
			if id == "skill.failure.existing-outdated" {
				text = messages.text(id, result.Version, entry.Version, result.Destination)
			} else if id == "skill.failure.machine-outdated-managed" {
				text = messages.text(id, agent, skill)
			}
			if thirdParty && len(positionals) == 1 {
				// The official skills are already installed and do not depend on this origin.
				_, detail, _ := strings.Cut(text, ": ")
				retrySkill := skill
				if global {
					retrySkill += " --global"
				}
				fmt.Fprint(stderr, messages.text("skill.third-party.skipped", skill, detail, agent, retrySkill))
				continue
			}
			fmt.Fprint(stderr, text)
			if len(positionals) == 1 {
				failed = true
				continue
			}
			return 1
		}
		switch result.Outcome {
		case "already":
			fmt.Fprint(stdout, messages.text("skill.already", result.Skill))
		case "available":
			fmt.Fprint(stdout, messages.text("skill.available", result.Skill))
		case "machine":
			fmt.Fprint(stdout, messages.text("skill.machine", result.Skill))
		case "upgraded":
			fmt.Fprint(stdout, messages.text("skill.upgraded", result.Skill))
		default:
			fmt.Fprint(stdout, messages.text("skill.installed", result.Skill))
		}
		fmt.Fprint(stdout, messages.text("skill.result", result.Runtime, result.Version, result.Destination))
		if result.Outcome == "available" {
			fmt.Fprint(stdout, messages.text("skill.available.note"))
		} else if result.Outcome == "machine" {
			// The machine copy is already loaded by this agent.
		} else if thirdParty {
			fmt.Fprint(stdout, messages.text("skill.third-party.source", entry.Origin, entry.License))
		}
	}
	if failed {
		return 1
	}
	return 0
}
