package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workflowexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const statusHelp = `Apresenta o estado atual de um workspace Cerne sem modificar arquivos.

Uso:
  cerne status
  cerne status --help

Localização:
  Procura, a partir do diretório atual, o workspace ancestral mais próximo
  identificado por knowledge/cerne.json.

Relatório:
  Exibe projeto, caminho absoluto do workspace e, para knowledge e cada
  repositório registrado, caminho, branch, commit, estado e contagens de
  modificados, stage e não rastreados. Avisa em stderr, sem gravar, quando a
  origem de um repositório falta no manifesto ou difere do remoto atual.

Próximo comando:
  O relatório termina com o próximo comando sugerido, sem executá-lo:
  cerne workflow setup quando o workflow declarado ainda não foi preparado;
  cerne context --json nos demais casos.

Estados especiais:
  Branch: detached HEAD quando não há branch simbólica.
  Commit: sem commits quando o repositório ainda não possui commit.
  Estado: limpo sem alterações; alterações pendentes com qualquer contagem.

Saídas:
  Relatório e ajuda usam stdout. Uso inválido e falhas usam stderr.
  Status 0: consulta obtida ou ajuda; 1: falha operacional; 2: uso inválido.

Efeitos:
  Leitura exclusiva. Não cria, corrige, altera stage, faz commit, checkout,
  reset, fetch, pull, acessa remotos, credenciais ou agentes de IA.

Exemplo:
  cerne status
`

func runStatus(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageStatusHelp))
		return 0
	}
	if len(args) != 0 {
		fmt.Fprint(stderr, messages.text("status.usage"))
		return 2
	}

	current, err := currentDirectory()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.cwd"))
		return 1
	}
	collect, err := gitexec.FindStatus()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.git"))
		return 1
	}
	read, validate := originReaders()
	report, err := workspace.CurrentStatusWithOrigins(current, adaptStatus(collect), read, validate)
	if err != nil {
		var failure workspace.StatusFailure
		if errors.As(err, &failure) {
			renderFailure(stderr, messages, "status", failure.Code, failure.Cause, failure.Path, failure.Correction)
		} else {
			fmt.Fprint(stderr, messages.text("status.failure.default"))
		}
		return 1
	}
	var state workspace.ContextWorkflowState
	if workflow := workspace.Context(current, workflowexec.Describe).Workflow; workflow != nil {
		state = workflow.State
	}
	next := nextCommand(state)
	if home, err := os.UserHomeDir(); err == nil && layoutEnabled(stdout) {
		if situation, err := readSetupSituation(current, home, setupLookPath); err == nil {
			next, _ = suggestedStep(situation, current, string(messages.language) == "pt-BR")
		}
	}
	renderStatus(stdout, report, next, messages)
	renderOriginWarnings(stderr, report, messages)
	return 0
}

func renderStatus(stdout io.Writer, report workspace.WorkspaceReport, next string, messages localizer) {
	if layoutEnabled(stdout) {
		renderStatusStyled(stdout, report, messages)
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, nextStep(stdout, next, ""))
		return
	}
	renderStatusPlain(stdout, report, messages)
	fmt.Fprintln(stdout)
	fmt.Fprint(stdout, messages.text("status.next", next))
}

// renderOriginWarnings avisa, sem gravar, os repositórios cuja origem falta no manifesto ou difere
// do remoto atual. O endereço nunca é exibido.
func renderOriginWarnings(stderr io.Writer, report workspace.WorkspaceReport, messages localizer) {
	for _, repository := range report.Repositories {
		switch repository.Origin {
		case workspace.OriginStateMissing, workspace.OriginStateDiffers:
			fmt.Fprint(stderr, messages.text(messageID("origin.warning."+string(repository.Origin)), repository.Name, repository.Path))
		}
	}
}

// statusRepositoryLabel devolve o rótulo traduzido de knowledge; para um repositório o próprio
// nome registrado é o rótulo — ele não é traduzível.
func statusRepositoryLabel(messages localizer, name string) string {
	if label, ok := messages.find(messageID("status.repository." + name)); ok {
		return label
	}
	return name
}

func renderStatusPlain(stdout io.Writer, report workspace.WorkspaceReport, messages localizer) {
	fmt.Fprint(stdout, messages.text("status.project", report.ProjectName))
	fmt.Fprint(stdout, messages.text("status.workspace", report.Root))
	for index, repository := range report.Repositories {
		if index > 0 {
			fmt.Fprintln(stdout)
		}
		fmt.Fprintln(stdout, statusRepositoryLabel(messages, repository.Name))
		fmt.Fprint(stdout, messages.text("status.path", repository.Path))
		branch, commit := statusBranchCommit(repository, messages)
		fmt.Fprint(stdout, messages.text("status.branch", branch))
		fmt.Fprint(stdout, messages.text("status.commit", commit))
		stateSeverity := repositorySeverity(repository.State)
		stateIcon := colorizeIcon(stdout, symbol(stateSeverity), severityColor(stateSeverity))
		stateLabel := messages.text(messageID("status.state." + repository.State))
		fmt.Fprint(stdout, messages.text("status.state", stateIcon+" "+stateLabel))
		fmt.Fprint(stdout, messages.text("status.modified", repository.ModifiedCount))
		fmt.Fprint(stdout, messages.text("status.staged", repository.StagedCount))
		fmt.Fprint(stdout, messages.text("status.untracked", repository.UntrackedCount))
	}
}

func renderStatusStyled(stdout io.Writer, report workspace.WorkspaceReport, messages localizer) {
	fmt.Fprintln(stdout, heading(stdout, report.ProjectName, report.Root))

	width := columnWidth([]string{
		messages.text("status.label.path"),
		messages.text("status.label.branch"),
		messages.text("status.label.state"),
	})
	for _, repository := range report.Repositories {
		field := func(label messageID, value string) {
			fmt.Fprintln(stdout, "  "+alignedField(stdout, messages.text(label), width, value))
		}
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, sectionTitle(stdout, statusRepositoryLabel(messages, repository.Name)))
		branch, commit := statusBranchCommit(repository, messages)
		field("status.label.path", repository.Path)
		field("status.label.branch", branch+" "+styledText(stdout, commit, ansiDim))
		state := mark(stdout, symbol(repositorySeverity(repository.State))) + " " + messages.text(messageID("status.state."+repository.State))
		var counts []string
		for _, count := range []struct {
			label messageID
			value int
		}{
			{"status.label.modified", repository.ModifiedCount},
			{"status.label.staged", repository.StagedCount},
			{"status.label.untracked", repository.UntrackedCount},
		} {
			if count.value > 0 {
				counts = append(counts, strings.ToLower(messages.text(count.label))+": "+strconv.Itoa(count.value))
			}
		}
		if len(counts) > 0 {
			state += " (" + strings.Join(counts, ", ") + ")"
		}
		field("status.label.state", state)
	}
}

func statusBranchCommit(repository workspace.RepositoryReport, messages localizer) (branch, commit string) {
	branch = repository.Branch
	if branch == gitexec.DetachedHEAD {
		branch = messages.text("status.branch.detached-head")
	}
	commit = repository.Commit
	if commit == gitexec.NoCommits {
		commit = messages.text("status.commit.no-commits")
	}
	return branch, commit
}
