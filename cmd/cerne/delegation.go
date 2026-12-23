package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/runtimeexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workflowexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

// currentDelegationWorkspace reúne os caminhos comprovados do workspace que contém o diretório atual.
func currentDelegationWorkspace() (delegation.Workspace, error) {
	current, err := currentDirectory()
	if err != nil {
		return delegation.Workspace{}, delegation.Failure{Code: "workspace-not-found", Err: err}
	}
	root, ok := workspace.FindRoot(current)
	if !ok {
		return delegation.Workspace{}, delegation.Failure{Code: "workspace-not-found"}
	}
	report := workspace.ContextWithRepositories(root, nil, workflowexec.Describe)
	if report.Status == workspace.Invalid {
		return delegation.Workspace{}, delegation.Failure{Code: "workspace-invalid", Path: root}
	}
	found := delegation.Workspace{
		Name: report.Workspace.Name, Root: report.Workspace.Root, Knowledge: report.Knowledge.Path,
		Repositories: map[string]string{"source": report.Source.Path},
	}
	for _, repository := range report.Repositories {
		found.Repositories[repository.Name] = repository.Path
	}
	return found, nil
}

// optionalWorkspaceRoot devolve vazio fora de um workspace.
func optionalWorkspaceRoot() string {
	current, err := currentDirectory()
	if err != nil {
		return ""
	}
	root, _ := workspace.FindRoot(current)
	return root
}

// workspaceKnowledge devolve vazio quando root é vazio. Um knowledge que não é um diretório real é
// recusado, para que suas definições não sejam ignoradas em silêncio nem lidas de outro lugar.
func workspaceKnowledge(root string) (string, error) {
	if root == "" {
		return "", nil
	}
	knowledge := filepath.Join(root, "knowledge")
	if info, err := os.Lstat(knowledge); err != nil || !info.IsDir() {
		return "", delegation.Failure{Code: "workspace-invalid", Path: root}
	}
	return knowledge, nil
}

func workspaceAccepted(settings delegation.Settings, root string) bool {
	return settings.Workspaces[delegation.CanonicalRoot(root)].Accepted
}

// loadDefinitions reúne as definições que valem no diretório atual: iniciais, globais e, se aceitas
// nesta máquina, as do workspace.
func loadDefinitions(home string, settings delegation.Settings) (delegation.Definitions, error) {
	root := optionalWorkspaceRoot()
	knowledge, err := workspaceKnowledge(root)
	if err != nil {
		return delegation.Definitions{}, err
	}
	return delegation.Load(home, knowledge, knowledge != "" && workspaceAccepted(settings, root))
}

// renderPendingDefinitions avisa, sem citar nada do conteúdo, que o workspace tem definições ignoradas.
func renderPendingDefinitions(stderr io.Writer, messages localizer, definitions delegation.Definitions) {
	if definitions.Pending {
		fmt.Fprint(stderr, messages.text("delegation.pending"))
	}
}

func delegationRuntime(settings delegation.Settings) delegation.Runtime {
	return delegation.Runtime{
		Available: func(name string) bool { return runtimeexec.Available(name, settings.Command(name)) },
		Limits: func(name string, write bool) []string {
			return runtimeexec.Limits(name, settings.Command(name), write)
		},
		Run: func(ctx context.Context, name string, request delegation.RuntimeRequest) (delegation.RuntimeResponse, error) {
			result, err := runtimeexec.Run(ctx, name, settings.Command(name), runtimeexec.Request(request))
			response := delegation.RuntimeResponse{Output: result.Output, Diagnostic: result.Diagnostic}
			if result.Usage != nil {
				response.Usage = &delegation.Usage{InputTokens: result.Usage.InputTokens, CachedInputTokens: result.Usage.CachedInputTokens, OutputTokens: result.Usage.OutputTokens}
			}
			for _, step := range result.Steps {
				response.Steps = append(response.Steps, delegation.Step(step))
			}
			return response, err
		},
	}
}

func delegationInspector() (func(string) (delegation.RepositoryState, error), error) {
	read, err := gitexec.FindSnapshotReader()
	if err != nil {
		return nil, delegation.Failure{Code: "git-unavailable", Err: err}
	}
	return func(path string) (delegation.RepositoryState, error) {
		snapshot, err := read(path)
		return delegation.RepositoryState(snapshot), err
	}, nil
}

func nestedDelegation() bool { return os.Getenv(runtimeexec.DelegationVariable) != "" }

// renderDelegationFailure mostra também o código, para o agente do chat decidir o que fazer.
func renderDelegationFailure(stderr io.Writer, messages localizer, err error) int {
	var failure delegation.Failure
	if !errors.As(err, &failure) {
		fmt.Fprint(stderr, messages.text("delegation.failure.default"))
		return 1
	}
	translated := localizedFailure(messages, "delegation", failure.Code, failure.Code, "")
	fmt.Fprint(stderr, messages.text("delegation.failure", failure.Code, translated.Cause))
	if failure.Reason != "" {
		reason := messages.text(messageID("delegation.reason." + failure.Reason))
		if failure.Detail != "" {
			reason += ": " + printable(failure.Detail)
		}
		fmt.Fprint(stderr, messages.text("delegation.failure.detail", reason))
	} else if failure.Detail != "" {
		fmt.Fprint(stderr, messages.text("delegation.failure.detail", printable(failure.Detail)))
	}
	if failure.Path != "" {
		fmt.Fprint(stderr, messages.text("delegation.failure.path", printable(failure.Path)))
	}
	if translated.Correction != "" {
		fmt.Fprint(stderr, messages.text("failure.correction", translated.Correction))
	}
	return 1
}

// printable protege o terminal de textos que podem vir de nomes de arquivo do repositório. Os demais
// valores não mudam.
func printable(value string) string {
	if strings.ContainsFunc(value, unicode.IsControl) || !utf8.ValidString(value) {
		return strconv.Quote(value)
	}
	return value
}

// executorLabel diz quem cumpre um papel no workspace, ou globalmente quando root é vazio.
func executorLabel(messages localizer, settings delegation.Settings, root, agent string) string {
	binding, ok := settings.Resolve(root, agent)
	if !ok {
		return messages.text("delegation.executor.chat")
	}
	label := binding.Runtime
	options := slices.DeleteFunc([]string{binding.Model, binding.Effort}, func(value string) bool { return value == "" })
	if binding.Runtime == "antigravity" && binding.Model != "" && binding.Effort != "" &&
		strings.HasSuffix(binding.Model, "-"+binding.Effort) {
		options = options[:1]
	}
	if len(options) > 0 {
		label += " (" + strings.Join(options, ", ") + ")"
	}
	if settings.Blocked(root, binding.Runtime) {
		return messages.text("delegation.executor.blocked", label)
	}
	return label + ", " + messages.text(messageID("delegation.origin."+string(binding.Origin)))
}
