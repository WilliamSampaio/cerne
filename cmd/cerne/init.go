package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workflowexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const initHelp = `Inicializa um workspace Cerne com repositórios Git independentes.

Uso:
  cerne init <project-name>
  cerne init <project-name> --source <caminho>
  cerne init <project-name> --clone <origem>
  cerne init <project-name> --workflow <speckit|openspec>
  cerne init <project-name> --workflow speckit --runtime <codex|claude>
  cerne init <project-name> --source <caminho> --workflow <speckit|openspec>
  cerne init <project-name> --clone <origem> --workflow <speckit|openspec>

Nome:
  1 a 255 caracteres ASCII; começa por letra ou número e continua com
  letras, números, ponto, hífen ou sublinhado. Nomes reservados e ponto final
  não são aceitos.

Knowledge:
  Cria README.md com a finalidade das coleções, os limites entre os repositórios
  e os primeiros comandos seguros para inspecionar o workspace, usando o idioma
  efetivo da invocação.

Repositório:
  Sem flag, cria só o knowledge. --source vincula a raiz de um working tree Git
  local non-bare, resolvido a partir do diretório atual, com o nome da pasta e
  o caminho dela em path, sem alterá-lo. --clone aceita path local, file, HTTPS
  ou SSH, inclusive SCP-like, e clona em <raiz>/<nome>, com o nome tirado do
  último segmento da origem sem .git. Uma origem https ou ssh sem credenciais é
  gravada no manifesto. --source e --clone são exclusivos; --workflow pode
  acompanhar qualquer modo. As opções ficam após o nome, em qualquer ordem.

Clone:
  HTTP, git://, ext::, helpers desconhecidos, opções, credenciais embutidas,
  query e fragmento são recusados. O clone é completo, sem submódulos, usa o
  checkout padrão e pode seguir redirects, autenticação externa e filtros já
  configurados no Git. Prompts controláveis pelo Git ficam desabilitados;
  helpers externos ainda podem falhar ou ter comportamento próprio.

Workflow:
  Sem a opção, mantém o layout padrão em knowledge/specs. Spec Kit também usa
  specs e cria .specify. OpenSpec usa openspec/specs e cria openspec.
  --runtime codex|claude pode acompanhar somente --workflow speckit. A escolha
  é local, cria descoberta na raiz do workspace e não entra no manifesto.
  O Cerne usa somente instalações locais existentes, sem instalar agentes,
  atualizar providers ou fornecer credenciais. Se ausente, o setup fica pendente.
  Para instalar a skill global, use cerne skill install <agent> --global.

Efeitos:
  Sempre cria knowledge como Git independente. O destino deve estar ausente ou
  vazio e nunca é substituído. Antes do clone, falhas revertem os artefatos da
  tentativa. Cada clone iniciado cria runs/source-clone.json antes do Git; uma
  falha posterior preserva knowledge e a auditoria, remove somente o staging
  privado e pode deixar o workspace incompleto. A origem e a saída Git não são
  gravadas na auditoria. Nenhum modo autoriza push, merge ou publicação.

Saídas:
  Sucesso e ajuda usam stdout. Erros usam stderr.
  Status 0: sucesso ou ajuda; 1: falha operacional; 2: uso ou nome inválido.

Erros:
  Status 1 após o clone pode preservar um repositório já promovido se a
  auditoria final falhar; uma pasta concorrente nunca é substituída. Consulte a
  correção exibida e knowledge/runs/source-clone.json antes de remover ou
  vincular o repositório.

Exemplos:
  cerne init exemplo
  cerne init exemplo --source ../aplicacao
  cerne init exemplo --clone https://host/organizacao/aplicacao.git
  cerne init exemplo --workflow speckit
  cerne init exemplo --workflow speckit --runtime codex
  cerne init exemplo --clone https://host/organizacao/aplicacao.git --workflow speckit
`

func runInit(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageInitHelp))
		return 0
	}
	parsed, ok := parseInitArgs(args)
	if !ok {
		return initUsageError(stderr, messages, "init.invalid-argument")
	}
	if parsed.RuntimeDeprecated {
		fmt.Fprint(stderr, messages.text("init.agent-deprecated", parsed.Runtime))
	}
	if err := workspace.ValidateName(parsed.Name); err != nil {
		return initUsageError(stderr, messages, "init.invalid-name")
	}
	var definition workspace.WorkflowDefinition
	if parsed.Workflow != "" {
		var err error
		definition, err = workflowexec.Resolve(parsed.Workflow)
		if err != nil {
			return initUsageError(stderr, messages, "init.invalid-workflow")
		}
	}
	var current string
	var origin gitexec.CloneOrigin
	var err error
	if parsed.SourceMode == workspace.SourceClone {
		current, err = currentDirectory()
		if err != nil {
			fmt.Fprint(stderr, messages.text("common.cwd"))
			return 1
		}
		origin, err = gitexec.ClassifyCloneOrigin(current, parsed.SourceValue)
		if err != nil {
			return initUsageError(stderr, messages, "init.invalid-clone-origin")
		}
		repositoryName := workspace.RepositoryNameFromOrigin(parsed.SourceValue)
		if workspace.ValidateName(repositoryName) != nil || strings.EqualFold(repositoryName, "knowledge") {
			return initUsageError(stderr, messages, "init.invalid-repository-name")
		}
	}

	initRepository, err := gitexec.Find()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.git"))
		return 1
	}
	if current == "" {
		current, err = currentDirectory()
		if err != nil {
			fmt.Fprint(stderr, messages.text("common.cwd"))
			return 1
		}
	}
	if parsed.SourceMode != "" {
		inspect, inspectErr := gitexec.FindLinkInspector()
		if inspectErr != nil {
			fmt.Fprint(stderr, messages.text("common.git"))
			return 1
		}
		read, validate := originReaders()
		request := workspace.SourceInitRequest{Mode: parsed.SourceMode, Input: parsed.SourceValue, ReadOrigin: read, ValidateOrigin: validate}
		var clone workspace.CloneSource
		if parsed.SourceMode == workspace.SourceClone {
			clone, err = gitexec.FindClone()
			if err != nil {
				fmt.Fprint(stderr, messages.text("common.git"))
				return 1
			}
			request.Input = origin.Location
			request.OriginTransport = origin.Transport
			request.OriginFingerprint = origin.Fingerprint
		}
		result, workflow, err := workspace.InitWithSourceAndWorkflowAndRuntimeInLanguage(current, parsed.Name, request, definition, parsed.Runtime, messages.language, initRepository, adaptLink(inspect), clone)
		if err != nil {
			var workflowFailure workspace.WorkflowFailure
			if errors.As(err, &workflowFailure) {
				fmt.Fprint(stderr, messages.text("init.workflow.failure", parsed.Workflow, workflowCause(messages, err)))
				fmt.Fprint(stderr, messages.text("init.workflow.correction", parsed.Workflow, workflowSetupCommand(parsed.Runtime), filepath.Dir(result.KnowledgePath)))
				return 1
			}
			renderSourceInitFailure(stderr, messages, err)
			return 1
		}
		fmt.Fprint(stdout, messages.text("init.result.knowledge", result.Name, result.KnowledgePath))
		if result.SourceMode == workspace.SourceLocal {
			fmt.Fprint(stdout, messages.text("init.repository.linked", result.RepositoryName, result.RepositoryPath))
		} else {
			fmt.Fprint(stdout, messages.text("init.repository.cloned", result.RepositoryName, result.RepositoryPath))
		}
		renderOriginOutcome(stdout, stderr, messages, result.RepositoryName, result.Origin)
		if parsed.Workflow != "" {
			fmt.Fprint(stdout, messages.text("init.workflow.result", parsed.Workflow, workflowState(messages, workflow.State)))
			if parsed.Runtime != "" && workflow.State != workspace.WorkflowPending {
				fmt.Fprint(stdout, messages.text("agent.discovery", parsed.Runtime))
			}
			if workflow.State == workspace.WorkflowPending {
				fmt.Fprint(stderr, messages.text("workflow.pending.warning", definition.Executor, parsed.Workflow))
				fmt.Fprint(stderr, messages.text("workflow.pending.correction", parsed.Workflow, workflowSetupCommand(parsed.Runtime)))
			}
		}
		return 0
	}
	if parsed.Workflow != "" {
		result, workflow, err := workspace.InitWithWorkflowAndRuntimeInLanguage(current, parsed.Name, definition, parsed.Runtime, messages.language, initRepository)
		if err != nil {
			if result.KnowledgePath == "" {
				if errors.Is(err, workspace.ErrUnsafeDestination) {
					fmt.Fprint(stderr, messages.text("init.destination-unsafe"))
				} else {
					fmt.Fprint(stderr, messages.text("init.failure.default"))
				}
				return 1
			}
			fmt.Fprint(stderr, messages.text("init.workflow.failure", parsed.Workflow, workflowCause(messages, err)))
			fmt.Fprint(stderr, messages.text("init.workflow.correction", parsed.Workflow, workflowSetupCommand(parsed.Runtime), filepath.Dir(result.KnowledgePath)))
			return 1
		}
		fmt.Fprint(stdout, messages.text("init.result.workflow", result.Name, result.KnowledgePath, parsed.Workflow, workflowState(messages, workflow.State)))
		if parsed.Runtime != "" && workflow.State != workspace.WorkflowPending {
			fmt.Fprint(stdout, messages.text("agent.discovery", parsed.Runtime))
		}
		if workflow.State == workspace.WorkflowPending {
			fmt.Fprint(stderr, messages.text("workflow.pending.warning", definition.Executor, parsed.Workflow))
			fmt.Fprint(stderr, messages.text("workflow.pending.correction", parsed.Workflow, workflowSetupCommand(parsed.Runtime)))
		}
		return 0
	}

	result, err := workspace.InitInLanguage(current, parsed.Name, messages.language, initRepository)
	if err != nil {
		if errors.Is(err, workspace.ErrUnsafeDestination) {
			fmt.Fprint(stderr, messages.text("init.destination-unsafe"))
		} else {
			fmt.Fprint(stderr, messages.text("init.failure.default"))
		}
		return 1
	}

	fmt.Fprint(stdout, messages.text("init.result.knowledge", result.Name, result.KnowledgePath))
	return 0
}

type initArguments struct {
	Name              string
	Workflow          string
	Runtime           string
	RuntimeDeprecated bool
	SourceMode        workspace.SourceMode
	SourceValue       string
}

func parseInitArgs(args []string) (initArguments, bool) {
	if len(args) == 1 && !strings.HasPrefix(args[0], "--") {
		return initArguments{Name: args[0]}, true
	}
	if (len(args) != 3 && len(args) != 5 && len(args) != 7) || strings.HasPrefix(args[0], "--") {
		return initArguments{}, false
	}
	parsed := initArguments{Name: args[0]}
	for index := 1; index < len(args); index += 2 {
		value := args[index+1]
		if value == "" || strings.HasPrefix(value, "--") {
			return initArguments{}, false
		}
		switch args[index] {
		case "--workflow":
			if parsed.Workflow != "" || value != "speckit" && value != "openspec" {
				return initArguments{}, false
			}
			parsed.Workflow = value
		case "--runtime":
			if parsed.Runtime != "" || value != "codex" && value != "claude" {
				return initArguments{}, false
			}
			parsed.Runtime = value
		case "--agent":
			if parsed.Runtime != "" || value != "codex" && value != "claude" {
				return initArguments{}, false
			}
			parsed.Runtime = value
			parsed.RuntimeDeprecated = true
		case "--source":
			if parsed.SourceMode != "" {
				return initArguments{}, false
			}
			parsed.SourceMode, parsed.SourceValue = workspace.SourceLocal, value
		case "--clone":
			if parsed.SourceMode != "" {
				return initArguments{}, false
			}
			parsed.SourceMode, parsed.SourceValue = workspace.SourceClone, value
		default:
			return initArguments{}, false
		}
	}
	if parsed.Runtime != "" && parsed.Workflow != "speckit" {
		return initArguments{}, false
	}
	return parsed, true
}

func renderSourceInitFailure(stderr io.Writer, messages localizer, err error) {
	var cloneFailure workspace.SourceInitFailure
	if errors.As(err, &cloneFailure) {
		renderFailure(stderr, messages, "source-init", cloneFailure.Code, cloneFailure.Cause, "", cloneFailure.Correction)
		return
	}
	var linkFailure workspace.LinkFailure
	if errors.As(err, &linkFailure) {
		renderFailure(stderr, messages, "link", linkFailure.Code, linkFailure.Cause, linkFailure.Path, linkFailure.Correction)
		return
	}
	if errors.Is(err, workspace.ErrUnsafeDestination) {
		fmt.Fprint(stderr, messages.text("init.destination-unsafe"))
	} else {
		fmt.Fprint(stderr, messages.text("init.failure.default"))
	}
}

func initUsageError(stderr io.Writer, messages localizer, cause messageID) int {
	fmt.Fprint(stderr, messages.text(cause), messages.text("init.usage"))
	return 2
}
