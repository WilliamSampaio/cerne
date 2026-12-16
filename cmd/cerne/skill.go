package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/skillinstall"
)

const skillHelp = `Instala o portfólio de skills do Cerne no perfil do agente.

Uso:
  cerne skill install <codex|claude|antigravity>
  cerne skill install <codex|claude|antigravity> <cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish|ponytail>
  cerne skill install --help
  cerne skill --help

Autorização:
  Este comando é a autorização explícita para modificar somente o perfil do
  usuário atual do agente informado. init, restore e workflow setup não
  instalam skills por implicação.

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
  ponytail 5.4.0 (MIT) muda como o agente escreve código em todos os seus projetos.
  Origem: https://github.com/DietrichGebert/ponytail
  "stop ponytail" a desliga nesta conversa. Excluir a pasta da skill a remove;
  instalar o portfólio novamente a traz de volta. Segue as mesmas regras de
  download fixado, integridade e cópias existentes.

Destinos:
  codex:  ~/.codex/skills/cerne-context
  claude: ~/.claude/skills/cerne-context
  codex:  ~/.codex/skills/cerne-product-discovery
  claude: ~/.claude/skills/cerne-product-discovery
  codex:  ~/.codex/skills/cerne-git-workflow
  claude: ~/.claude/skills/cerne-git-workflow
  antigravity: ~/.gemini/config/skills/cerne-git-workflow
  codex:  ~/.codex/skills/repo-polish
  claude: ~/.claude/skills/repo-polish
  antigravity: ~/.gemini/config/skills/repo-polish
  codex:  ~/.codex/skills/ponytail
  claude: ~/.claude/skills/ponytail
  antigravity: ~/.gemini/config/skills/ponytail

Saídas:
  Sucesso e ajuda usam stdout. Falhas usam stderr.
  Status 0: instalada, já instalada ou atualizada; 1: falha operacional;
  2: uso inválido.

Efeitos:
  Cria auditoria privada em ~/.cerne/audit. Recusa destino desconhecido,
  symlinks e pacote incompatível; reinstalação da mesma versão é no-op.

Exemplos:
  cerne skill install codex
  cerne skill install claude cerne-product-discovery
  cerne skill install antigravity cerne-git-workflow
  cerne skill install claude repo-polish
  cerne skill install claude ponytail
`

func runSkill(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" || len(args) == 2 && args[0] == "install" && args[1] == "--help" {
		fmt.Fprint(stdout, messages.text(messageSkillHelp))
		return 0
	}
	if (len(args) != 2 && len(args) != 3) || args[0] != "install" || !skillinstall.SupportedRuntime(args[1]) {
		fmt.Fprint(stderr, messages.text("skill.usage"))
		return 2
	}
	skill := skillinstall.SkillName
	if len(args) == 3 {
		skill = args[2]
	}
	if len(args) == 3 && !skillinstall.SupportsSkill(args[1], skill) {
		fmt.Fprint(stderr, messages.text("skill.usage"))
		return 2
	}
	skills := []string{skill}
	if len(args) == 2 {
		skills = skillinstall.SupportedSkills(args[1])
	}
	for _, skill := range skills {
		result, err := skillinstall.Install(args[1], skillinstall.Options{Skill: skill})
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
			}
			if thirdParty && len(args) == 2 {
				// The official skills are already installed and do not depend on this origin.
				_, detail, _ := strings.Cut(text, ": ")
				fmt.Fprint(stderr, messages.text("skill.third-party.skipped", skill, detail, args[1], skill))
				continue
			}
			fmt.Fprint(stderr, text)
			return 1
		}
		switch result.Outcome {
		case "already":
			fmt.Fprint(stdout, messages.text("skill.already", result.Skill))
		case "available":
			fmt.Fprint(stdout, messages.text("skill.available", result.Skill))
		case "upgraded":
			fmt.Fprint(stdout, messages.text("skill.upgraded", result.Skill))
		default:
			fmt.Fprint(stdout, messages.text("skill.installed", result.Skill))
		}
		fmt.Fprint(stdout, messages.text("skill.result", result.Runtime, result.Version, result.Destination))
		if result.Outcome == "available" {
			fmt.Fprint(stdout, messages.text("skill.available.note"))
		} else if thirdParty {
			fmt.Fprint(stdout, messages.text("skill.third-party.source", entry.Origin, entry.License))
		}
	}
	return 0
}
