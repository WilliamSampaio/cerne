package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workflowexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const restoreHelp = `Restaura um workspace Cerne a partir de um repositório knowledge.

Uso:
  cerne restore <origem-knowledge> [--use-declared-origins]
  cerne restore --help

Comportamento:
  Clona o knowledge e lê o nome do workspace em knowledge/cerne.json. Depois
  clona em <raiz>/<nome> cada repositório que tem origem e não tem path.

Confirmação:
  Mostra nome, origem e destino de cada repositório e pede confirmação antes de
  cloná-los. Responda s ou sim (y ou yes) para autorizar; qualquer outra
  resposta cancela e desfaz a restauração. --use-declared-origins autoriza
  previamente, sem pergunta, e é obrigatória quando a entrada não é um terminal.

Repositórios não obtidos:
  Os que não têm origem ou têm path para fora do workspace são listados ao
  final. Obtenha cada um e vincule-o com cerne link.

Segurança:
  O destino deve estar ausente e nunca é substituído. A restauração usa staging
  privado, valida repositórios independentes e não executa setup de workflow.
  Cada tentativa válida cria um registro redigido em ~/.cerne/audit antes do Git.

Saídas:
  Sucesso e ajuda usam stdout. Falhas, plano e pergunta usam stderr.
  Status 0: sucesso ou ajuda; 1: falha operacional, inclusive origem inválida no
  manifesto; 2: uso inválido ou origem inválida nos argumentos.

Efeitos:
  Não faz push, merge, fetch adicional, instalação, deploy ou execução de
  provider. Autenticação e redirects seguem a configuração externa do Git.

Exemplos:
  cerne restore git@host:org/knowledge.git
  cerne restore git@host:org/knowledge.git --use-declared-origins
`

type restoreArguments struct {
	KnowledgeOrigin    string
	UseDeclaredOrigins bool
	// RemovedFlag guarda --clone ou --source, que saíram na 0.23.0.
	RemovedFlag string
}

func parseRestoreArgs(args []string) (restoreArguments, bool) {
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "--") {
		return restoreArguments{}, false
	}
	parsed := restoreArguments{KnowledgeOrigin: args[0]}
	for _, arg := range args[1:] {
		switch arg {
		case "--clone", "--source":
			parsed.RemovedFlag = arg
		case "--use-declared-origins":
			if parsed.UseDeclaredOrigins {
				return restoreArguments{}, false
			}
			parsed.UseDeclaredOrigins = true
		default:
			if parsed.RemovedFlag == "" {
				return restoreArguments{}, false
			}
		}
	}
	return parsed, true
}

// Substituíveis em testes, que não dispõem de terminal nem de origens remotas.
var (
	restoreInput         io.Reader = os.Stdin
	restoreInputTerminal           = func() bool { return terminalInput(os.Stdin) }
	findRestoreClone               = gitexec.FindClone
)

func declaredOrigins(parsed restoreArguments, stderr io.Writer, messages localizer) *workspace.DeclaredOrigins {
	return &workspace.DeclaredOrigins{
		Preauthorized: parsed.UseDeclaredOrigins,
		Validate:      validateRemoteOrigin,
		Authorize: func(plan workspace.RestorePlan) bool {
			renderRestorePlan(stderr, plan, messages)
			return parsed.UseDeclaredOrigins || confirmRestore(restoreInput, stderr, messages)
		},
	}
}

func renderRestorePlan(stderr io.Writer, plan workspace.RestorePlan, messages localizer) {
	fmt.Fprint(stderr, messages.text("restore.plan", plan.WorkspaceName))
	table := tabwriter.NewWriter(stderr, 0, 0, 2, ' ', 0)
	for _, clone := range plan.Clones {
		fmt.Fprintf(table, "  %s\t%s\t-> %s\n", clone.Name, clone.Origin, path.Join(plan.WorkspaceName, clone.Destination))
	}
	table.Flush()
}

// confirmRestore trata resposta vazia, fim da entrada e interrupção como recusa. O sinal é capturado
// somente durante a pergunta, para que a restauração possa desfazer o que já preparou.
func confirmRestore(input io.Reader, stderr io.Writer, messages localizer) bool {
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupted)
	fmt.Fprint(stderr, messages.text("restore.confirm"))
	answer := make(chan string, 1)
	go func() {
		line, err := bufio.NewReader(input).ReadString('\n')
		if err != nil {
			line = ""
		}
		answer <- line
	}()
	select {
	case line := <-answer:
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "s", "sim", "y", "yes":
			return true
		}
		return false
	case <-interrupted:
		fmt.Fprintln(stderr)
		return false
	}
}

func runRestore(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageRestoreHelp))
		return 0
	}
	parsed, ok := parseRestoreArgs(args)
	if !ok {
		fmt.Fprint(stderr, messages.text("restore.invalid-argument"), messages.text("restore.usage"))
		return 2
	}
	if parsed.RemovedFlag != "" {
		fmt.Fprint(stderr, messages.text("restore.flag-removed", parsed.RemovedFlag))
		return 2
	}
	if !parsed.UseDeclaredOrigins && !restoreInputTerminal() {
		fmt.Fprint(stderr, messages.text("restore.authorization-required"), messages.text("restore.usage"))
		return 2
	}
	current, err := currentDirectory()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.cwd"))
		return 1
	}
	knowledgeOrigin, err := gitexec.ClassifyCloneOrigin(current, parsed.KnowledgeOrigin)
	if err != nil {
		return restoreUsageError(stderr, messages, "restore.invalid-knowledge-origin")
	}
	clone, err := findRestoreClone()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.git"))
		return 1
	}
	inspect, err := gitexec.FindLinkInspector()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.git"))
		return 1
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.home"))
		return 1
	}
	result, err := workspace.Restore(current, home, workspace.RestoreRequest{
		KnowledgeOrigin: knowledgeOrigin.Location, Declared: declaredOrigins(parsed, stderr, messages),
	}, adaptLink(inspect), clone, workflowexec.Resolve)
	if err != nil {
		var failure workspace.RestoreFailure
		if errors.As(err, &failure) {
			renderFailure(stderr, messages, "restore", failure.Code, failure.Cause, failure.Repository, failure.Correction)
		} else {
			fmt.Fprint(stderr, messages.text("restore.failure.default"))
		}
		return 1
	}
	fmt.Fprint(stdout, messages.text("restore.result", result.Name, result.KnowledgePath))
	for _, repository := range result.Repositories {
		fmt.Fprint(stdout, messages.text("restore.repository.cloned", repository.Name, repository.Path))
	}
	for _, repository := range result.Missing {
		fmt.Fprint(stdout, messages.text("restore.repository.missing", repository.Name))
	}
	suggestSetup(stdout, filepath.Dir(result.KnowledgePath), messages)
	return 0
}

func restoreUsageError(stderr io.Writer, messages localizer, cause messageID) int {
	fmt.Fprint(stderr, messages.text(cause), messages.text("restore.usage"))
	return 2
}
