package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

const unlinkHelp = `Desvincula um repositório adicional do workspace Cerne atual.

Uso:
  cerne unlink <nome>
  cerne unlink --help

Nome:
  Nome de um repositório adicional registrado, como listado por cerne status,
  cerne doctor e cerne context. source e knowledge não são aceitos: são
  repositórios próprios do workspace.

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

const linkHelp = `Vincula o workspace Cerne atual a um repositório Git local existente como source.

Uso:
  cerne link <caminho>
  cerne link <caminho> --replace
  cerne link <caminho> --as <nome>
  cerne link <caminho> --as <nome> --replace
  cerne link --help

Caminho:
  Pode ser relativo ao diretório atual ou absoluto. Deve apontar para a raiz
  de um repositório Git local com árvore de trabalho. Worktrees válidos são
  aceitos desde que não compartilhem histórico com outro repositório do
  workspace; repositórios bare não são aceitos.

Repositórios adicionais:
  Com --as <nome>, o repositório é registrado como um repositório adicional do
  workspace, ao lado do source, e não substitui o source. O nome é único no
  workspace, não pode ser source nem knowledge, e é usado por status, doctor,
  context e cerne unlink.

Substituição:
  Se outro source já estiver configurado, a troca exige --replace. Mesmo com
  --replace, o Cerne atualiza somente knowledge/cerne.json e não altera o
  source anterior nem o novo. Trocar por outro repositório remove a origem
  declarada do anterior.

Validações:
  Workspace, manifesto, versão, caminho informado, Git local, repositório
  non-bare, nome do repositório, independência entre todos os repositórios do
  workspace e sobreposição perigosa.

Saídas:
  Sucesso e ajuda usam stdout. Uso inválido e falhas usam stderr.
  Status 0: atualizado, nenhuma alteração ou ajuda; 1: falha operacional;
  2: uso inválido.

Efeitos:
  Lê o workspace e metadados Git locais. Não copia, move, apaga, faz checkout,
  reset, add, commit, clean, fetch, pull, push, acessa remotos, credenciais ou
  agentes de IA.

Exemplos:
  cerne link ../aplicacao-existente --replace
  cerne link ../app-frontend --as frontend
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
	if name != "" {
		return runLinkRepository(current, name, source, replace, stdout, stderr, messages, adaptLink(inspect))
	}
	result, err := workspace.Link(current, workspace.LinkRequest{SourceInput: source, Replace: replace}, adaptLink(inspect))
	if err != nil {
		return renderLinkFailure(stderr, messages, err)
	}
	renderLink(stdout, result, messages)
	return 0
}

func runLinkRepository(current, name, source string, replace bool, stdout, stderr io.Writer, messages localizer, inspect workspace.LinkGitInspect) int {
	result, err := workspace.AddRepository(current, workspace.AddRepositoryRequest{
		Name: name, PathInput: source, Replace: replace,
	}, inspect)
	if err != nil {
		return renderLinkFailure(stderr, messages, err)
	}
	fmt.Fprint(stdout, messages.text("link.project", result.ProjectName))
	if !result.Changed {
		fmt.Fprint(stdout, messages.text("repository.current", result.Name, result.NewPath))
		fmt.Fprint(stdout, messages.text("link.unchanged"))
		return 0
	}
	if result.PreviousPath != "" {
		fmt.Fprint(stdout, messages.text("repository.previous", result.PreviousPath))
	}
	fmt.Fprint(stdout, messages.text("repository.new", result.Name, result.NewPath))
	if result.OriginRemoved {
		fmt.Fprint(stdout, messages.text("link.origin-removed"))
	}
	fmt.Fprint(stdout, messages.text("link.updated"))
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

// parseLinkArgs aceita `cerne link <caminho> [--as <nome>] [--replace]`. Sem `--as`, o comando
// mantém o contrato anterior de configurar o source. As flags podem vir em qualquer ordem depois
// do caminho, mas nenhuma pode ser repetida nem vir sem o caminho.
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

func renderLink(stdout io.Writer, result workspace.LinkResult, messages localizer) {
	fmt.Fprint(stdout, messages.text("link.project", result.ProjectName))
	if !result.Changed {
		fmt.Fprint(stdout, messages.text("link.current", result.NewSource))
		fmt.Fprint(stdout, messages.text("link.unchanged"))
		return
	}
	if result.PreviousSource != "" {
		fmt.Fprint(stdout, messages.text("link.previous", result.PreviousSource))
	}
	fmt.Fprint(stdout, messages.text("link.new", result.NewSource))
	if result.OriginRemoved {
		fmt.Fprint(stdout, messages.text("link.origin-removed"))
	}
	fmt.Fprint(stdout, messages.text("link.updated"))
}
