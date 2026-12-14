package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
)

func runPipeline(args []string, stdout, stderr io.Writer, messages localizer, home string) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messagePipelineHelp))
		return 0
	}
	list := len(args) == 1 && args[0] == "list"
	if !list && (len(args) != 2 || args[0] != "show" && args[0] != "role" || args[1] == "" || strings.HasPrefix(args[1], "-")) {
		fmt.Fprint(stderr, messages.text("pipeline.usage"))
		return 2
	}
	definitions, err := delegation.Builtin()
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	if list {
		renderDefinitions(stdout, messages, definitions)
		return 0
	}
	if args[0] == "role" {
		agent, err := definitions.Agent(args[1])
		if err != nil {
			return renderDelegationFailure(stderr, messages, err)
		}
		fmt.Fprint(stdout, messages.text("pipeline.role", agent.ID, definitionOrigin(messages, agent.Origin), agent.Description))
		fmt.Fprintln(stdout, agent.Instructions)
		return 0
	}
	pipeline, err := definitions.Pipeline(args[1])
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	settings, err := delegation.LoadSettings(home)
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	renderPipeline(stdout, messages, pipeline, settings, optionalWorkspaceRoot())
	return 0
}

func renderDefinitions(stdout io.Writer, messages localizer, definitions delegation.Definitions) {
	width := columnWidth(append(definitions.PipelineIDs(), definitions.AgentIDs()...))
	fmt.Fprint(stdout, messages.text("pipeline.list.pipelines"))
	for _, id := range definitions.PipelineIDs() {
		pipeline := definitions.Pipelines[id]
		fmt.Fprintf(stdout, "  %-*s  [%s] %s\n", width, id, definitionOrigin(messages, pipeline.Origin), pipeline.Description)
	}
	fmt.Fprint(stdout, messages.text("pipeline.list.agents"))
	for _, id := range definitions.AgentIDs() {
		agent := definitions.Agents[id]
		fmt.Fprintf(stdout, "  %-*s  [%s] %s\n", width, id, definitionOrigin(messages, agent.Origin), agent.Description)
	}
}

func renderPipeline(stdout io.Writer, messages localizer, pipeline delegation.Pipeline, settings delegation.Settings, root string) {
	fmt.Fprint(stdout, messages.text("pipeline.title", pipeline.ID, definitionOrigin(messages, pipeline.Origin), pipeline.Description))
	for index, stage := range pipeline.Stages {
		executor := executorLabel(messages, settings, root, stage.Agent)
		binding, bound := settings.Resolve(root, stage.Agent)
		delegated := bound && !settings.Blocked(root, binding.Runtime)
		fmt.Fprint(stdout, messages.text("pipeline.stage", index+1, stage.ID, stage.Agent, messages.text(messageID("pipeline.access."+stage.Access)), executor, stage.Goal))
		if delegated {
			authorized := ""
			if stage.Access == delegation.Write {
				authorized = " --authorized " + delegation.AuthorizationRequested
			}
			fmt.Fprintf(stdout, "   cerne delegate %s --pipeline %s --stage %s%s --task '…'\n", stage.Access, pipeline.ID, stage.ID, authorized)
		}
	}
	if len(pipeline.Next) > 0 {
		fmt.Fprint(stdout, messages.text("pipeline.next", strings.Join(pipeline.Next, ", ")))
	}
	fmt.Fprint(stdout, "\n"+delegation.Conduct)
}

func definitionOrigin(messages localizer, origin delegation.Origin) string {
	return messages.text(messageID("delegation.origin." + string(origin)))
}

func sortedNames(names []string) []string {
	slices.Sort(names)
	return names
}
