package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"text/tabwriter"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

// runAgentRoles lists the roles a session started here would find (spec 036, contracts/role.md).
func runAgentRoles(args []string, stdout, stderr io.Writer, home string) int {
	jsonOutput := false
	for _, arg := range args {
		if arg != "--json" {
			fmt.Fprintln(stderr, "error: unknown agent roles option", arg)
			return 2
		}
		jsonOutput = true
	}
	contextResult, err := agentContext(context.Background(), mustCWD(), "")
	if err != nil {
		contextResult = wsctx.Result{Mode: "generic", CWD: mustCWD()}
	}
	set := roles.Load(agentWorkRoot(contextResult), filepath.Join(openai.NewStore(home).Root, "roles"))
	if jsonOutput {
		list := make([]map[string]any, 0, len(set.Roles))
		for _, role := range set.Roles {
			var path any
			if role.Path != "" {
				path = role.Path
			}
			list = append(list, map[string]any{"name": role.Name, "origin": role.Origin, "path": path, "access": role.Access, "model": role.Model, "description": role.Description, "skills": role.Skills})
		}
		invalid := set.Invalid
		if invalid == nil {
			invalid = []roles.Invalid{}
		}
		if err := newCommandOutput(stdout, stderr, outputOptions{JSON: true}).Result(map[string]any{"schema_version": 1, "roles": list, "invalid": invalid}); err != nil {
			return 1
		}
		return 0
	}
	table := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, "NAME\tORIGIN\tACCESS\tMODEL\tDESCRIPTION")
	for _, role := range set.Roles {
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", role.Name, role.Origin, role.Access, role.Model, role.Description)
	}
	table.Flush()
	for _, invalid := range set.Invalid {
		fmt.Fprintf(stderr, "invalid role %s: %s: %s\n", invalid.Path, invalid.Code, invalid.Message)
	}
	return 0
}
