package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const originHelp = `Declara ou remove a origem Git de um repositório no manifesto.

Uso:
  cerne origin set <nome>
  cerne origin unset <nome>
  cerne origin --help

Nome:
  source, para o repositório principal, ou o nome de um repositório adicional
  listado por cerne status.

Origem:
  set lê a URL do remoto origin na configuração Git local do repositório e a
  grava em knowledge/cerne.json, para uso por cerne restore. Aceita https e ssh
  sem credenciais, query ou fragmento. Caminhos locais são recusados.

Privacidade:
  A origem fica visível a quem tiver acesso ao repositório knowledge e, depois
  de um commit, permanece no histórico Git mesmo após unset. A saída do comando
  nunca mostra a URL.

Efeitos:
  Altera somente knowledge/cerne.json. Não acessa a rede, não altera o
  repositório e não cria commit.

Saídas:
  Sucesso e ajuda usam stdout. Uso inválido e falhas usam stderr.
  Status 0: atualizado, nenhuma alteração ou ajuda; 1: falha operacional;
  2: uso inválido.

Exemplos:
  cerne origin set source
  cerne origin unset frontend
`

func runOrigin(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageOriginHelp))
		return 0
	}
	if len(args) != 2 || args[0] != "set" && args[0] != "unset" || args[1] == "" || strings.HasPrefix(args[1], "-") {
		fmt.Fprint(stderr, messages.text("origin.usage"))
		return 2
	}
	current, err := currentDirectory()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.cwd"))
		return 1
	}
	var result workspace.OriginResult
	if args[0] == "set" {
		result, err = setOrigin(current, args[1])
	} else {
		result, err = workspace.UnsetOrigin(current, args[1])
	}
	if err != nil {
		return renderManifestFailure(stderr, messages, "origin", err)
	}
	fmt.Fprint(stdout, messages.text("link.project", result.ProjectName))
	switch {
	case !result.Changed:
		fmt.Fprint(stdout, messages.text("link.unchanged"))
	case args[0] == "set":
		fmt.Fprint(stdout, messages.text("origin.set", result.Name))
	default:
		fmt.Fprint(stdout, messages.text("origin.unset", result.Name))
	}
	return 0
}

// setOrigin deixa inspect nulo quando não há Git; o domínio informa a falha depois de validar o
// manifesto e o nome.
func setOrigin(current, name string) (workspace.OriginResult, error) {
	inspect, inspectErr := gitexec.FindLinkInspector()
	read, readErr := gitexec.FindRemoteReader()
	if inspectErr != nil || readErr != nil {
		return workspace.SetOrigin(current, name, nil, nil, nil)
	}
	return workspace.SetOrigin(current, name, adaptLink(inspect), func(path string) (string, error) {
		origin, err := read(path)
		switch {
		case errors.Is(err, gitexec.ErrRemoteNotFound):
			return "", workspace.ErrOriginNotFound
		case errors.Is(err, gitexec.ErrRemoteAmbiguous):
			return "", workspace.ErrOriginAmbiguous
		}
		return origin, err
	}, validateRemoteOrigin)
}

func validateRemoteOrigin(origin string) error {
	_, err := gitexec.ClassifyRemoteOrigin(origin)
	return err
}

func renderManifestFailure(stderr io.Writer, messages localizer, domain string, err error) int {
	var failure workspace.LinkFailure
	if errors.As(err, &failure) {
		renderFailure(stderr, messages, domain, failure.Code, failure.Cause, failure.Path, failure.Correction)
	} else {
		fmt.Fprint(stderr, messages.text("manifest.failure.default"))
	}
	return 1
}
