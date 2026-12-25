package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

func agentBindingsPath(home string) string {
	return filepath.Join(openai.NewStore(home).Root, "bindings.json")
}

// agentCatalog loads the flows and teams a session started here would see.
func agentCatalog(home string) (flows.Set, teams.Set) {
	contextResult, err := agentContext(context.Background(), mustCWD(), "")
	if err != nil {
		contextResult = wsctx.Result{Mode: "generic", CWD: mustCWD()}
	}
	workRoot, root := agentWorkRoot(contextResult), openai.NewStore(home).Root
	return flows.Load(workRoot, filepath.Join(root, "flows")), loadAgentTeams(workRoot, home, roles.Load(workRoot, filepath.Join(root, "roles")))
}

// runAgentFlows lists flows (spec 038, contracts/cli.md).
func runAgentFlows(args []string, stdout, stderr io.Writer, home string) int {
	jsonOutput := false
	for _, arg := range args {
		if arg != "--json" {
			fmt.Fprintln(stderr, "error: unknown agent flows option", arg)
			return 2
		}
		jsonOutput = true
	}
	set, _ := agentCatalog(home)
	if jsonOutput {
		list := make([]map[string]any, 0, len(set.Flows))
		for _, flow := range set.Flows {
			var path any
			if flow.Path != "" {
				path = flow.Path
			}
			steps := make([]string, 0, len(flow.Steps))
			for _, step := range flow.Steps {
				steps = append(steps, step.ID)
			}
			list = append(list, map[string]any{"name": flow.Name, "origin": flow.Origin, "path": path, "version": flow.Version, "description": flow.Description, "when_to_use": flow.WhenToUse, "steps": steps, "capabilities": flowCapabilities(flow)})
		}
		invalid := set.Invalid
		if invalid == nil {
			invalid = []flows.Invalid{}
		}
		if newCommandOutput(stdout, stderr, outputOptions{JSON: true}).Result(map[string]any{"schema_version": 1, "flows": list, "invalid": invalid}) != nil {
			return 1
		}
		return 0
	}
	table := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, "NAME\tORIGIN\tVERSION\tCAPABILITIES\tDESCRIPTION")
	for _, flow := range set.Flows {
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", flow.Name, flow.Origin, flow.Version, strings.Join(flowCapabilities(flow), ","), flow.Description)
	}
	table.Flush()
	for _, invalid := range set.Invalid {
		fmt.Fprintf(stderr, "invalid flow %s: %s: %s\n", invalid.Path, invalid.Code, invalid.Message)
	}
	return 0
}

func flowCapabilities(flow flows.Flow) []string {
	var out []string
	for _, step := range flow.Steps {
		if !slices.Contains(out, step.Requires) {
			out = append(out, step.Requires)
		}
	}
	return out
}

// runAgentBind saves, removes or lists capability → team choices (FR-007).
func runAgentBind(args []string, stdout, stderr io.Writer, home string) int {
	path := agentBindingsPath(home)
	bindings, err := flows.ReadBindings(path)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	switch {
	case len(args) >= 1 && args[0] == "--list":
		jsonOutput := len(args) == 2 && args[1] == "--json"
		if len(args) > 2 || len(args) == 2 && !jsonOutput {
			fmt.Fprintln(stderr, "error: usage: cerne agent bind --list [--json]")
			return 2
		}
		if jsonOutput {
			if newCommandOutput(stdout, stderr, outputOptions{JSON: true}).Result(map[string]any{"schema_version": 1, "bindings": bindings}) != nil {
				return 1
			}
			return 0
		}
		capabilities := make([]string, 0, len(bindings))
		for capability := range bindings {
			capabilities = append(capabilities, capability)
		}
		sort.Strings(capabilities)
		for _, capability := range capabilities {
			fmt.Fprintf(stdout, "%s → %s\n", capability, bindings[capability])
		}
		return 0
	case len(args) == 2 && args[0] == "--unset":
		delete(bindings, args[1])
	case len(args) == 2 && !strings.HasPrefix(args[0], "-") && !strings.HasPrefix(args[1], "-"):
		_, set := agentCatalog(home)
		team, ok := set.Find(args[1])
		if !ok {
			fmt.Fprintf(stderr, "error: agent-team-not-found: team %s not found; see cerne agent teams\n", args[1])
			return 3
		}
		if !slices.Contains(team.Capabilities, args[0]) {
			fmt.Fprintf(stderr, "error: team %s does not declare capability %s\n", team.Name, args[0])
			return 2
		}
		bindings[args[0]] = team.Name
	default:
		fmt.Fprintln(stderr, "error: usage: cerne agent bind CAPABILITY TEAM | --unset CAPABILITY | --list [--json]")
		return 2
	}
	if err := flows.WriteBindings(path, bindings); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}
