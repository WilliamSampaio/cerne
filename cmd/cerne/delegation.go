package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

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

func delegationRuntime() delegation.Runtime {
	return delegation.Runtime{
		Available: runtimeexec.Available,
		Limits:    runtimeexec.Limits,
		Run: func(ctx context.Context, name string, request delegation.RuntimeRequest) (delegation.RuntimeResponse, error) {
			result, err := runtimeexec.Run(ctx, name, runtimeexec.Request(request))
			return delegation.RuntimeResponse(result), err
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
			reason += ": " + failure.Detail
		}
		fmt.Fprint(stderr, messages.text("delegation.failure.detail", reason))
	} else if failure.Detail != "" {
		fmt.Fprint(stderr, messages.text("delegation.failure.detail", failure.Detail))
	}
	if failure.Path != "" {
		fmt.Fprint(stderr, messages.text("delegation.failure.path", failure.Path))
	}
	if translated.Correction != "" {
		fmt.Fprint(stderr, messages.text("failure.correction", translated.Correction))
	}
	return 1
}

// executorLabel diz quem cumpre um papel no workspace, ou globalmente quando root é vazio.
func executorLabel(messages localizer, settings delegation.Settings, root, agent string) string {
	binding, ok := settings.Resolve(root, agent)
	if !ok {
		return messages.text("delegation.executor.chat")
	}
	label := binding.Runtime
	if binding.Model != "" {
		label += " (" + binding.Model + ")"
	}
	if settings.Blocked(root, binding.Runtime) {
		return messages.text("delegation.executor.blocked", label)
	}
	return label + ", " + messages.text(messageID("delegation.origin."+string(binding.Origin)))
}
