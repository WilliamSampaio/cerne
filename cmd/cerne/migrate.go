package main

import (
	"fmt"
	"io"

	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const migrateHelp = `Converte o manifesto do workspace atual para o formato 2.

Uso:
  cerne migrate
  cerne migrate --help

Formato 2:
  Todos os repositórios de código ficam em repositories. O antigo campo source
  passa a ser a entrada chamada source, marcada com "primary": true.

Comportamento:
  Procura o workspace ancestral mais próximo por knowledge/cerne.json. Preserva
  caminhos, ordem e campos desconhecidos. Não exige que os repositórios de
  código existam no disco. Um manifesto já convertido não é alterado.

Efeitos:
  Altera somente knowledge/cerne.json, de forma atômica. Não usa Git nem rede e
  não cria commit. Revise e faça commit no repositório knowledge.

Compatibilidade:
  Versões do Cerne até 0.15.1 não leem o formato 2.

Saídas:
  Sucesso e ajuda usam stdout. Uso inválido e falhas usam stderr.
  Status 0: convertido, nenhuma alteração ou ajuda; 1: falha operacional;
  2: uso inválido.

Exemplo:
  cerne migrate
`

func runMigrate(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageMigrateHelp))
		return 0
	}
	if len(args) != 0 {
		fmt.Fprint(stderr, messages.text("migrate.usage"))
		return 2
	}
	current, err := currentDirectory()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.cwd"))
		return 1
	}
	result, err := workspace.Migrate(current)
	if err != nil {
		return renderManifestFailure(stderr, messages, "migrate", err)
	}
	fmt.Fprint(stdout, messages.text("link.project", result.ProjectName))
	if !result.Changed {
		fmt.Fprint(stdout, messages.text("link.unchanged"))
		return 0
	}
	fmt.Fprint(stdout, messages.text("migrate.converted"))
	return 0
}
