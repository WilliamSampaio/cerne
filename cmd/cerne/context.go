package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/workflowexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const contextHelp = `Exibe o contexto estrutural comprovado do workspace Cerne.

Uso:
  cerne context
  cerne context --json
  cerne context --help

Localização:
  Procura o workspace ancestral mais próximo. Um repositório externo não realiza
  descoberta reversa do workspace.

Relatório:
  Informa workspace, knowledge, coleções, repositórios e workflow sem ler
  conteúdo. --json usa schema_version 1 estável para automação; repositories
  lista todos os repositórios e source é obsoleto, preenchido só quando há
  exatamente um.

Saídas:
  Relatórios e ajuda usam stdout. Uso inválido usa stderr.
  Status 0: saudável, avisos ou ajuda; 1: contexto inválido; 2: uso inválido.

Efeitos:
  Leitura estrutural exclusiva. Não executa Git, provider ou agente; não acessa
  rede, ambiente ou credenciais; não cria auditoria, cache ou instruções.

Exemplos:
  cerne context
  cerne context --json
`

func runContext(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageContextHelp))
		return 0
	}
	jsonOutput, selection, ok := parseContextArgs(args)
	if !ok {
		fmt.Fprint(stderr, messages.text("context.usage"))
		return 2
	}
	current, _ := currentDirectory()
	report := workspace.ContextWithRepositories(current, selection, workflowexec.Describe)
	if jsonOutput {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return 1
		}
	} else {
		renderContext(stdout, report, messages)
	}
	if report.Status == workspace.Invalid {
		return 1
	}
	return 0
}

// parseContextArgs aceita `cerne context [--json] [--repo <nome>]...`. --repo é repetível e
// seleciona, por nome, os repositórios adicionais que compõem o escopo da tarefa.
func parseContextArgs(args []string) (jsonOutput bool, selection []string, ok bool) {
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--json":
			if jsonOutput {
				return false, nil, false
			}
			jsonOutput = true
		case "--repo":
			if index+1 >= len(args) || args[index+1] == "" || strings.HasPrefix(args[index+1], "--") {
				return false, nil, false
			}
			index++
			selection = append(selection, args[index])
		default:
			return false, nil, false
		}
	}
	return jsonOutput, selection, true
}

func renderContext(stdout io.Writer, report workspace.ContextReport, messages localizer) {
	if !layoutEnabled(stdout) {
		renderContextPlain(stdout, report, messages)
		return
	}
	renderContextStyled(stdout, report, messages)
}

func renderContextPlain(stdout io.Writer, report workspace.ContextReport, messages localizer) {
	if report.Workspace != nil && report.Workspace.Name != "" {
		fmt.Fprint(stdout, messages.text("context.workspace", report.Workspace.Name))
	}
	fmt.Fprint(stdout, messages.text("context.status", contextStatus(messages, report.Status)))
	if report.Workspace != nil {
		fmt.Fprint(stdout, messages.text("context.root", report.Workspace.Root))
	}
	if report.Knowledge != nil {
		fmt.Fprint(stdout, messages.text("context.knowledge", report.Knowledge.Path))
		contextPathLine(stdout, messages, "context.label.product", report.Knowledge.ProductPath)
		contextPathLine(stdout, messages, "context.label.specs", report.Knowledge.SpecsPath)
		contextPathLine(stdout, messages, "context.label.decisions", report.Knowledge.DecisionsPath)
		contextPathLine(stdout, messages, "context.label.policies", report.Knowledge.PoliciesPath)
	}
	for _, repository := range report.Repositories {
		fmt.Fprint(stdout, messages.text("context.repository", repository.Name, repository.Path))
		fmt.Fprint(stdout, messages.text("context.location", contextLocation(messages, repository.InsideWorkspace)))
	}
	if report.Workflow != nil {
		fmt.Fprintln(stdout)
		if !report.Workflow.Declared {
			fmt.Fprint(stdout, messages.text("context.workflow.not-declared"))
		} else {
			fmt.Fprint(stdout, messages.text("context.workflow", report.Workflow.Provider, contextWorkflowState(messages, report.Workflow.State)))
		}
	}
	if len(report.Problems) > 0 {
		fmt.Fprintln(stdout)
	}
	for _, problem := range report.Problems {
		symbol := "✗"
		if problem.Severity == "warning" {
			symbol = "!"
		}
		fmt.Fprint(stdout, messages.text("context.problem", symbol, contextComponent(messages, problem.Component), contextProblemDetail(messages, problem.Code)))
		fmt.Fprint(stdout, messages.text("context.correction", contextProblemCorrection(messages, problem.Code)))
	}
}

func contextLocation(messages localizer, inside bool) string {
	if inside {
		return messages.text("context.location.inside")
	}
	return messages.text("context.location.outside")
}

func contextPathLine(output io.Writer, messages localizer, label messageID, path string) {
	if path != "" {
		fmt.Fprintf(output, "%s: %s\n", messages.text(label), path)
	}
}

func renderContextStyled(stdout io.Writer, report workspace.ContextReport, messages localizer) {
	width := columnWidth([]string{
		"Status", "Root",
		messages.text("status.label.path"),
		messages.text("context.label.product"),
		messages.text("context.label.specs"),
		messages.text("context.label.decisions"),
		messages.text("context.label.policies"),
		messages.text("context.label.location"),
	})

	title := "Workspace"
	if report.Workspace != nil && report.Workspace.Name != "" {
		title = report.Workspace.Name
	}
	fmt.Fprintln(stdout, heading(stdout, title, ""))
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "  "+alignedField(stdout, "Status", width, contextStatus(messages, report.Status)))
	if report.Workspace != nil {
		fmt.Fprintln(stdout, "  "+alignedField(stdout, "Root", width, report.Workspace.Root))
	}

	if report.Knowledge != nil {
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, sectionTitle(stdout, "Knowledge"))
		fmt.Fprintln(stdout, "  "+alignedField(stdout, messages.text("status.label.path"), width, report.Knowledge.Path))
		contextStyledField(stdout, messages, "context.label.product", width, report.Knowledge.ProductPath)
		contextStyledField(stdout, messages, "context.label.specs", width, report.Knowledge.SpecsPath)
		contextStyledField(stdout, messages, "context.label.decisions", width, report.Knowledge.DecisionsPath)
		contextStyledField(stdout, messages, "context.label.policies", width, report.Knowledge.PoliciesPath)
	}

	for _, repository := range report.Repositories {
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, sectionTitle(stdout, repository.Name))
		fmt.Fprintln(stdout, "  "+alignedField(stdout, messages.text("status.label.path"), width, repository.Path))
		fmt.Fprintln(stdout, "  "+alignedField(stdout, messages.text("context.label.location"), width, contextLocation(messages, repository.InsideWorkspace)))
	}

	if report.Workflow != nil {
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, sectionTitle(stdout, "Workflow"))
		if !report.Workflow.Declared {
			fmt.Fprintln(stdout, "  "+styledText(stdout, messages.text("context.workflow.unset"), ansiDim))
		} else {
			line := report.Workflow.Provider + " (" + contextWorkflowState(messages, report.Workflow.State) + ")"
			fmt.Fprintln(stdout, "  "+line)
		}
	}

	if len(report.Problems) > 0 {
		fmt.Fprintln(stdout)
	}
	for _, problem := range report.Problems {
		symbol := "✗"
		if problem.Severity == "warning" {
			symbol = "!"
		}
		fmt.Fprint(stdout, messages.text("context.problem", mark(stdout, symbol), contextComponent(messages, problem.Component), contextProblemDetail(messages, problem.Code)))
		fmt.Fprintln(stdout, "  "+mark(stdout, "›")+" "+contextProblemCorrection(messages, problem.Code))
	}
}

func contextStyledField(output io.Writer, messages localizer, label messageID, width int, path string) {
	if path != "" {
		fmt.Fprintln(output, "  "+alignedField(output, messages.text(label), width, path))
	}
}

func contextStatus(messages localizer, status workspace.Status) string {
	return messages.text(messageID("context.status." + string(status)))
}

func contextWorkflowState(messages localizer, state workspace.ContextWorkflowState) string {
	return messages.text(messageID("context.workflow." + string(state)))
}

func contextComponent(messages localizer, component string) string {
	if translated, ok := messages.find(messageID("context.component." + component)); ok {
		return translated
	}
	return component
}

func contextProblemDetail(messages localizer, code string) string {
	return messages.text(messageID("context.problem." + code + ".detail"))
}

func contextProblemCorrection(messages localizer, code string) string {
	return messages.text(messageID("context.problem." + code + ".correction"))
}
