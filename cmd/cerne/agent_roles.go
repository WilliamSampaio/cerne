package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"text/tabwriter"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

// agentRoleSet are the roles a session started here would find.
func agentRoleSet(home string) roles.Set {
	contextResult, err := agentContext(context.Background(), mustCWD(), "")
	if err != nil {
		contextResult = wsctx.Result{Mode: "generic", CWD: mustCWD()}
	}
	return roles.Load(agentWorkRoot(contextResult), filepath.Join(openai.NewStore(home).Root, "roles"))
}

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
	set := agentRoleSet(home)
	saved, err := rolemodels.Load(rolemodels.Path(home))
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	if jsonOutput {
		list := make([]map[string]any, 0, len(set.Roles))
		for _, role := range set.Roles {
			var path, model, effort any
			if binding, ok := saved[role.Name]; ok {
				model, effort = binding.Model, binding.Effort
			}
			if role.Path != "" {
				path = role.Path
			}
			list = append(list, map[string]any{"name": role.Name, "origin": role.Origin, "path": path, "access": role.Access, "model": model, "effort": effort, "description": role.Description, "skills": role.Skills})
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
	fmt.Fprintln(table, "NAME\tORIGIN\tACCESS\tMODEL\tEFFORT\tDESCRIPTION")
	for _, role := range set.Roles {
		binding, ok := saved[role.Name]
		if !ok {
			binding = rolemodels.Binding{Model: "no model", Effort: "-"}
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", role.Name, role.Origin, role.Access, binding.Model, binding.Effort, role.Description)
	}
	table.Flush()
	for _, invalid := range set.Invalid {
		fmt.Fprintf(stderr, "invalid role %s: %s: %s\n", invalid.Path, invalid.Code, invalid.Message)
	}
	return 0
}
