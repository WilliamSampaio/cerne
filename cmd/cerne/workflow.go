package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/WilliamSampaio/cerne-cli/internal/workflowexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const workflowHelp = `Prepara o workflow declarado ou adota um provider neste workspace.

Uso:
  cerne workflow setup
  cerne workflow setup --runtime <codex|claude>
  cerne workflow setup --provider <speckit|openspec> [--runtime <codex|claude>]
  cerne workflow --help

Localização:
  Procura o workspace ancestral mais próximo por knowledge/cerne.json.

Comportamento:
  Executa o provider declarado ou declara um com --provider, se estiver instalado.
  Um layout pronto não é alterado. Um layout parcial é recusado.
  --runtime codex|claude prepara descoberta local para Spec Kit na raiz do
  workspace sem persistir agente no manifesto.

Saídas:
  Sucesso e ajuda usam stdout. Falhas usam stderr.
  Status 0: concluído, já pronto ou ajuda; 1: falha operacional; 2: uso inválido.

Efeitos:
  Registra tentativas em knowledge/runs. Não instala agentes externos, não troca
  o provider, não altera repositórios e não autoriza rede, Git remoto ou credenciais.
  Para instalar a skill global, use cerne skill install <agent> --global.

Exemplo:
  cerne workflow setup
  cerne workflow setup --runtime claude
  cerne workflow setup --provider speckit --runtime codex
`

func runWorkflow(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageWorkflowHelp))
		return 0
	}
	parsed, ok := parseWorkflowSetupArgs(args)
	if !ok {
		fmt.Fprint(stderr, messages.text("workflow.usage"))
		return 2
	}
	if parsed.RuntimeDeprecated {
		fmt.Fprint(stderr, messages.text("workflow.agent-deprecated", parsed.Runtime))
	}
	current, err := currentDirectory()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.cwd"))
		return 1
	}
	result, err := workspace.SetupWorkflowWithProvider(current, workflowexec.Resolve, parsed.Provider, parsed.Runtime)
	if err != nil {
		var failure workspace.WorkflowFailure
		if errors.As(err, &failure) {
			switch failure.Code {
			case "workflow-switch-unsupported":
				fmt.Fprint(stderr, messages.text("workflow.switch-unsupported", failure.Cause))
			case "workflow-executor-missing":
				fmt.Fprint(stderr, messages.text("workflow.provider-missing", failure.Cause, parsed.Provider))
			case "manifest-changed":
				fmt.Fprint(stderr, messages.text("workflow.manifest-changed", result.LayoutPath))
			default:
				renderFailure(stderr, messages, "workflow", failure.Code, failure.Cause, "", failure.Correction)
			}
		} else {
			fmt.Fprint(stderr, messages.text("workflow.failure.default"))
		}
		return 1
	}
	if result.State == workspace.WorkflowPending {
		fmt.Fprint(stderr, messages.text("workflow.executor.missing", result.Executor, result.Provider))
		return 1
	}
	fmt.Fprint(stdout, messages.text("workflow.result", result.Provider, result.KnowledgePath))
	if result.State == workspace.WorkflowUnchanged {
		fmt.Fprint(stdout, messages.text("workflow.unchanged"))
	} else {
		fmt.Fprint(stdout, messages.text("workflow.completed"))
	}
	if result.Runtime != "" && result.Discovery == workspace.WorkflowDiscoveryReady {
		fmt.Fprint(stdout, messages.text("agent.discovery", result.Runtime))
	}
	return 0
}

type workflowSetupArguments struct {
	Provider          string
	Runtime           string
	RuntimeDeprecated bool
}

func parseWorkflowSetupArgs(args []string) (workflowSetupArguments, bool) {
	if len(args) == 0 || args[0] != "setup" || len(args)%2 == 0 {
		return workflowSetupArguments{}, false
	}
	var parsed workflowSetupArguments
	for index := 1; index < len(args); index += 2 {
		value := args[index+1]
		switch args[index] {
		case "--provider":
			if parsed.Provider != "" || (value != "speckit" && value != "openspec") {
				return workflowSetupArguments{}, false
			}
			parsed.Provider = value
		case "--runtime", "--agent":
			if parsed.Runtime != "" || (value != "codex" && value != "claude") {
				return workflowSetupArguments{}, false
			}
			parsed.Runtime = value
			parsed.RuntimeDeprecated = args[index] == "--agent"
		default:
			return workflowSetupArguments{}, false
		}
	}
	if parsed.Provider != "" && (parsed.RuntimeDeprecated || parsed.Provider == "openspec" && parsed.Runtime != "") {
		return workflowSetupArguments{}, false
	}
	return parsed, true
}

func workflowSetupCommand(runtime string) string {
	if runtime == "" {
		return "cerne workflow setup"
	}
	return "cerne workflow setup --runtime " + runtime
}

func workflowState(messages localizer, state workspace.WorkflowState) string {
	return messages.text(messageID("workflow.state." + string(state)))
}

func workflowCause(messages localizer, err error) string {
	var failure workspace.WorkflowFailure
	if errors.As(err, &failure) {
		return localizedFailureCause(messages, "workflow", failure.Code, failure.Cause)
	}
	return messages.text("failure.operational")
}
