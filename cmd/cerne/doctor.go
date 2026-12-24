package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workflowexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const doctorHelp = `Analisa o workspace Cerne atual sem modificar arquivos ou repositórios.

Uso:
  cerne doctor
  cerne doctor --help

Raiz:
  O diretório atual é tratado como raiz do workspace.

Verificações:
  Manifesto; repositório de conhecimento; cada repositório registrado;
  independência Git; isolamento de versionamento; caminhos do manifesto;
  diretórios obrigatórios; Git; permissões; versão do manifesto.
  Quando declarado: provider, materialização e disponibilidade do workflow.

Símbolos e resumos:
  ✓ aprovado
  ✗ erro bloqueante
  ! aviso não bloqueante

  Workspace saudável
  Workspace com avisos
  Workspace inválido

Saídas:
  Relatórios, resumos e ajuda usam stdout. Uso inválido ou falha antes do
  relatório usa stderr. Status 0: saudável, avisos ou ajuda; 1: erro
  bloqueante ou falha operacional; 2: uso inválido.

Efeitos:
  Leitura exclusiva. Não cria, corrige, altera, remove, usa rede, Git remoto,
  credenciais ou agentes de IA. Permissões inconclusivas aparecem como aviso.

Manifesto:
  Somente o formato 3 é aceito. Um manifesto sem version ou com version 1 ou 2
  usa um formato anterior: reescreva-o no formato 3 (veja o guia de solução de
  problemas). Campos desconhecidos e primary são recusados pelo nome. name
  válido diferente da raiz gera aviso, assim como um path absoluto.

Exemplo:
  cerne doctor
`

func runDoctor(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageDoctorHelp))
		return 0
	}
	if len(args) != 0 {
		fmt.Fprint(stderr, messages.text("doctor.usage"))
		return 2
	}

	current, err := currentDirectory()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.cwd"))
		return 1
	}
	inspect, err := gitexec.FindInspector()
	if err != nil {
		inspect = nil
	}
	diagnosis := workspace.DoctorWithWorkflow(current, adaptGit(inspect), adaptAccess, workflowexec.Resolve)
	renderDiagnosis(stdout, diagnosis, messages)
	if diagnosis.Status == workspace.Invalid {
		return 1
	}
	return 0
}

func renderDiagnosis(stdout io.Writer, diagnosis workspace.Diagnosis, messages localizer) {
	if !layoutEnabled(stdout) {
		renderDiagnosisPlain(stdout, diagnosis, messages)
		return
	}
	renderDiagnosisStyled(stdout, diagnosis, messages)
}

func renderDiagnosisPlain(stdout io.Writer, diagnosis workspace.Diagnosis, messages localizer) {
	for _, check := range diagnosis.Checks {
		label, detail, correction := localizedCheck(messages, check)
		icon := colorizeIcon(stdout, symbol(check.Severity), severityColor(check.Severity))
		fmt.Fprint(stdout, messages.text("diagnosis.line", icon, label, detail))
		if check.Correction != "" {
			fmt.Fprint(stdout, messages.text("diagnosis.correction", correction))
		}
		fmt.Fprintln(stdout)
	}
	fmt.Fprint(stdout, diagnosisSummary(diagnosis.Status, messages))
}

func renderDiagnosisStyled(stdout io.Writer, diagnosis workspace.Diagnosis, messages localizer) {
	fmt.Fprintln(stdout, heading(stdout, messages.text("doctor.title"), ""))
	fmt.Fprintln(stdout)

	labels := make([]string, len(diagnosis.Checks))
	for i, check := range diagnosis.Checks {
		labels[i], _, _ = localizedCheck(messages, check)
	}
	width := columnWidth(labels)

	for _, check := range diagnosis.Checks {
		label, detail, correction := localizedCheck(messages, check)
		icon := colorizeIcon(stdout, symbol(check.Severity), severityColor(check.Severity))
		fmt.Fprintln(stdout, "  "+icon+" "+alignedField(stdout, label, width, detail))
		if check.Correction != "" {
			fmt.Fprintln(stdout, "    "+mark(stdout, "›")+" "+correction)
		}
	}

	fmt.Fprintln(stdout)
	summary := strings.TrimSuffix(diagnosisSummary(diagnosis.Status, messages), "\n")
	severity := map[workspace.Status]workspace.Severity{workspace.Invalid: workspace.Error, workspace.Warnings: workspace.Warning}[diagnosis.Status]
	fmt.Fprintln(stdout, mark(stdout, symbol(severity))+" "+styledText(stdout, summary, ansiBold))
}

func diagnosisSummary(status workspace.Status, messages localizer) string {
	switch status {
	case workspace.Invalid:
		return messages.text("diagnosis.invalid")
	case workspace.Warnings:
		return messages.text("diagnosis.warning")
	default:
		return messages.text("diagnosis.healthy")
	}
}
