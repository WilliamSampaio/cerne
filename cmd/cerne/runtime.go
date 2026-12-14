package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/runtimeexec"
)

func runRuntime(args []string, stdout, stderr io.Writer, messages localizer, home string) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageRuntimeHelp))
		return 0
	}
	request, ok := parseRuntimeArgs(args)
	if !ok {
		fmt.Fprint(stderr, messages.text("runtime.usage"))
		return 2
	}
	if home == "" {
		fmt.Fprint(stderr, messages.text("common.home"))
		return 1
	}
	root := ""
	if request.workspace {
		if root = optionalWorkspaceRoot(); root == "" {
			return renderDelegationFailure(stderr, messages, delegation.Failure{Code: "workspace-not-found"})
		}
	}
	definitions, err := delegation.Builtin()
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	if request.action == "list" {
		return renderRuntimes(stdout, stderr, messages, home, definitions)
	}
	if request.action == "set" {
		if _, err := definitions.Agent(request.name); err != nil {
			return renderDelegationFailure(stderr, messages, err)
		}
	}
	err = delegation.UpdateSettings(home, func(settings *delegation.Settings) error {
		switch request.action {
		case "set":
			return settings.Bind(root, request.name, request.binding)
		case "unset":
			settings.Unbind(root, request.name)
			return nil
		case "add":
			return settings.AddRuntime(request.name, request.command)
		case "remove":
			return settings.RemoveRuntime(request.name)
		default:
			return settings.Block(root, request.name, request.action == "block")
		}
	})
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	switch request.action {
	case "set":
		fmt.Fprint(stdout, messages.text("runtime.set", request.name, request.binding.Runtime))
		fmt.Fprint(stdout, messages.text("runtime.sends-content", request.binding.Runtime))
		renderRuntimeLimits(stdout, messages, request.binding.Runtime)
		if !runtimeexec.Available(request.binding.Runtime) {
			fmt.Fprint(stderr, messages.text("runtime.not-available", request.binding.Runtime))
		}
	case "add":
		fmt.Fprint(stdout, messages.text("runtime.add", request.name))
		fmt.Fprint(stdout, messages.text("runtime.limits.unknown", request.name))
	default:
		fmt.Fprint(stdout, messages.text(messageID("runtime."+request.action), request.name))
	}
	return 0
}

type runtimeRequest struct {
	action    string
	name      string
	binding   delegation.Binding
	command   []string
	workspace bool
}

func parseRuntimeArgs(args []string) (runtimeRequest, bool) {
	if len(args) == 0 {
		return runtimeRequest{}, false
	}
	request := runtimeRequest{action: args[0]}
	args = args[1:]
	if request.action == "add" {
		if len(args) < 3 || args[1] != "--" {
			return request, false
		}
		request.name, request.command = args[0], args[2:]
		return request, !strings.HasPrefix(request.name, "-")
	}
	var names []string
	modelSet, workspaceSet := false, false
	for index := 0; index < len(args); index++ {
		switch {
		case args[index] == "--workspace" && !workspaceSet && (request.action == "set" || request.action == "unset"):
			workspaceSet = true
		case args[index] == "--model" && !modelSet && request.action == "set" && index+1 < len(args) && args[index+1] != "" && !strings.HasPrefix(args[index+1], "-"):
			index++
			request.binding.Model, modelSet = args[index], true
		case args[index] == "" || strings.HasPrefix(args[index], "-"):
			return request, false
		default:
			names = append(names, args[index])
		}
	}
	request.workspace = workspaceSet
	expected := 1
	switch request.action {
	case "list":
		expected = 0
	case "set":
		expected = 2
	case "block", "unblock":
		request.workspace = true
	case "unset", "remove":
	default:
		return request, false
	}
	if len(names) != expected {
		return request, false
	}
	if expected > 0 {
		request.name = names[0]
	}
	if expected > 1 {
		request.binding.Runtime = names[1]
	}
	return request, true
}

func renderRuntimes(stdout, stderr io.Writer, messages localizer, home string, definitions delegation.Definitions) int {
	settings, err := delegation.LoadSettings(home)
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	root := optionalWorkspaceRoot()
	fmt.Fprint(stdout, messages.text("runtime.list.runtimes"))
	names := append([]string{}, delegation.BuiltinRuntimes...)
	for name := range settings.Runtimes {
		names = append(names, name)
	}
	width := columnWidth(names)
	for _, name := range sortedNames(names) {
		state := "runtime.state.unavailable"
		if runtimeexec.Available(name) {
			state = "runtime.state.available"
		}
		if settings.Blocked(root, name) {
			state = "runtime.state.blocked"
		}
		fmt.Fprintf(stdout, "  %-*s  %s\n", width, name, messages.text(messageID(state)))
	}
	fmt.Fprint(stdout, messages.text("runtime.list.agents"))
	width = columnWidth(definitions.AgentIDs())
	for _, agent := range definitions.AgentIDs() {
		fmt.Fprintf(stdout, "  %-*s  %s\n", width, agent, executorLabel(messages, settings, root, agent))
	}
	return 0
}

func renderRuntimeLimits(stdout io.Writer, messages localizer, name string) {
	for _, limit := range runtimeexec.Limits(name, true) {
		fmt.Fprint(stdout, messages.text(messageID("runtime.limit."+limit), name))
	}
}
