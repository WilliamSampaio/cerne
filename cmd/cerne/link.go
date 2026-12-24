package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const unlinkHelp = `Desvincula um repositório do workspace Cerne atual.

Uso:
  cerne unlink <nome>
  cerne unlink --help

Nome:
  Nome de um repositório registrado, como listado por cerne status, cerne doctor
  e cerne context.

Efeitos:
  Altera somente knowledge/cerne.json. Não apaga, move nem modifica o
  repositório no disco, e não acessa remotos. Funciona também sobre um vínculo
  quebrado, que é como se limpa um registro cujo diretório não existe mais.

Saídas:
  Sucesso e ajuda usam stdout. Uso inválido e falhas usam stderr.
  Status 0: removido ou ajuda; 1: falha operacional; 2: uso inválido.

Exemplo:
  cerne unlink frontend
`

const linkHelp = `Vincula um repositório Git local ao workspace Cerne atual.

Uso:
  cerne link <pasta>
  cerne link <pasta> --as <nome>
  cerne link <pasta> [--as <nome>] --replace
  cerne link --help

Pasta:
  Relativa ao diretório atual ou absoluta. Deve ser a raiz de um repositório Git
  local com árvore de trabalho; repositórios bare não são aceitos.

Nome:
  O nome da pasta, ou o valor de --as. Único no workspace, sem diferenciar
  maiúsculas, e diferente de knowledge. É usado por status, doctor, context,
  delegate --repo e cerne unlink.

Lugar:
  Dentro do workspace, a pasta precisa estar na raiz e ter o nome do
  repositório. Fora dele, o caminho é gravado em path, relativo à raiz do
  workspace quando possível.

Origem:
  Se o remoto origin for https ou ssh sem credenciais, ele é gravado no
  manifesto para cerne restore. A saída nunca mostra o endereço. Vincular de
  novo o mesmo repositório atualiza a origem.

Substituição:
  Se outro repositório já usa o nome, a troca exige --replace. O Cerne altera
  somente knowledge/cerne.json e não toca nenhuma das pastas.

Saídas:
  Sucesso e ajuda usam stdout. Uso inválido e falhas usam stderr.
  Status 0: atualizado, nenhuma alteração ou ajuda; 1: falha operacional;
  2: uso inválido.

Efeitos:
  Lê o workspace e metadados Git locais. Não copia, move, apaga, faz checkout,
  commit, fetch, pull, push nem acessa remotos ou credenciais.

Exemplos:
  cerne link app
  cerne link ../../clientes/api --as cliente-api
`

func runLink(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageLinkHelp))
		return 0
	}
	source, name, replace, ok := parseLinkArgs(args)
	if !ok {
		fmt.Fprint(stderr, messages.text("link.usage"))
		return 2
	}

	current, err := currentDirectory()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.cwd"))
		return 1
	}
	inspect, err := gitexec.FindLinkInspector()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.git"))
		return 1
	}
	read, validate := originReaders()
	result, err := workspace.Link(current, workspace.LinkRequest{
		PathInput: source, Name: name, Replace: replace, ReadOrigin: read, ValidateOrigin: validate,
	}, adaptLink(inspect))
	if err != nil {
		return renderLinkFailure(stderr, messages, err)
	}
	fmt.Fprint(stdout, messages.text("link.project", result.ProjectName))
	if result.PreviousFolder != "" {
		fmt.Fprint(stdout, messages.text("repository.previous", result.PreviousFolder))
	}
	fmt.Fprint(stdout, messages.text("repository.current", result.Name, result.Folder))
	renderOriginOutcome(stdout, stderr, messages, result.Name, result.Origin)
	if result.OriginRemoved {
		fmt.Fprint(stdout, messages.text("link.origin-removed"))
	}
	if result.Changed {
		fmt.Fprint(stdout, messages.text("link.updated"))
	} else {
		fmt.Fprint(stdout, messages.text("link.unchanged"))
	}
	return 0
}

func runUnlink(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageUnlinkHelp))
		return 0
	}
	if len(args) != 1 || args[0] == "" || strings.HasPrefix(args[0], "--") {
		fmt.Fprint(stderr, messages.text("unlink.usage"))
		return 2
	}
	current, err := currentDirectory()
	if err != nil {
		fmt.Fprint(stderr, messages.text("common.cwd"))
		return 1
	}
	result, err := workspace.RemoveRepository(current, args[0])
	if err != nil {
		var failure workspace.LinkFailure
		if errors.As(err, &failure) {
			renderFailure(stderr, messages, "unlink", failure.Code, failure.Cause, failure.Path, failure.Correction)
		} else {
			fmt.Fprint(stderr, messages.text("unlink.failure.default"))
		}
		return 1
	}
	fmt.Fprint(stdout, messages.text("link.project", result.ProjectName))
	fmt.Fprint(stdout, messages.text("unlink.removed", result.Name, result.RemovedPath))
	fmt.Fprint(stdout, messages.text("link.updated"))
	return 0
}

func renderLinkFailure(stderr io.Writer, messages localizer, err error) int {
	var failure workspace.LinkFailure
	if errors.As(err, &failure) {
		renderFailure(stderr, messages, "link", failure.Code, failure.Cause, failure.Path, failure.Correction)
	} else {
		fmt.Fprint(stderr, messages.text("link.failure.default"))
	}
	return 1
}

// parseLinkArgs aceita `cerne link <pasta> [--as <nome>] [--replace]`. As flags podem vir em
// qualquer ordem depois da pasta, mas nenhuma pode ser repetida nem vir sem a pasta.
func parseLinkArgs(args []string) (source string, name string, replace bool, ok bool) {
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--replace":
			if replace {
				return "", "", false, false
			}
			replace = true
		case "--as":
			if name != "" || index+1 >= len(args) || args[index+1] == "" || strings.HasPrefix(args[index+1], "--") {
				return "", "", false, false
			}
			index++
			name = args[index]
		default:
			if source != "" || strings.HasPrefix(args[index], "--") {
				return "", "", false, false
			}
			source = args[index]
		}
	}
	if source == "" {
		return "", "", false, false
	}
	return source, name, replace, true
}
