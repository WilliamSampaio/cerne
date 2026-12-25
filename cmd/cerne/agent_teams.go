package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

// loadAgentTeams finds the teams a session started at workRoot would see; team roles must exist in any origin.
func loadAgentTeams(workRoot, home string, roleSet roles.Set) teams.Set {
	exists := func(name string) bool { _, ok := roleSet.Find(name); return ok }
	return teams.Load(workRoot, filepath.Join(openai.NewStore(home).Root, "teams"), exists)
}

// runAgentTeams lists teams (spec 037, contracts/team.md).
func runAgentTeams(args []string, stdout, stderr io.Writer, home string) int {
	jsonOutput := false
	for _, arg := range args {
		if arg != "--json" {
			fmt.Fprintln(stderr, "error: unknown agent teams option", arg)
			return 2
		}
		jsonOutput = true
	}
	contextResult, err := agentContext(context.Background(), mustCWD(), "")
	if err != nil {
		contextResult = wsctx.Result{Mode: "generic", CWD: mustCWD()}
	}
	workRoot := agentWorkRoot(contextResult)
	set := loadAgentTeams(workRoot, home, roles.Load(workRoot, filepath.Join(openai.NewStore(home).Root, "roles")))
	if jsonOutput {
		list := make([]map[string]any, 0, len(set.Teams))
		for _, team := range set.Teams {
			var path any
			if team.Path != "" {
				path = team.Path
			}
			list = append(list, map[string]any{"name": team.Name, "origin": team.Origin, "path": path, "coordination": team.Coordination, "capabilities": team.Capabilities, "roles": team.Members(), "description": team.Description})
		}
		invalid := set.Invalid
		if invalid == nil {
			invalid = []teams.Invalid{}
		}
		if err := newCommandOutput(stdout, stderr, outputOptions{JSON: true}).Result(map[string]any{"schema_version": 1, "teams": list, "invalid": invalid}); err != nil {
			return 1
		}
		return 0
	}
	table := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, "NAME\tORIGIN\tMODE\tCAPABILITIES\tROLES\tDESCRIPTION")
	for _, team := range set.Teams {
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", team.Name, team.Origin, team.Coordination, strings.Join(team.Capabilities, ","), strings.Join(team.Members(), ","), team.Description)
	}
	table.Flush()
	for _, invalid := range set.Invalid {
		fmt.Fprintf(stderr, "invalid team %s: %s: %s\n", invalid.Path, invalid.Code, invalid.Message)
	}
	return 0
}
