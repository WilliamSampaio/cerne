package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"text/tabwriter"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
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

// runAgentTeam runs --team and reports the delivery (spec 037, contracts/cli.md).
func runAgentTeam(ctx context.Context, run *agentRun, options agentOptions, stdout, stderr io.Writer) int {
	task := teams.Task{Goal: options.prompt, AcceptanceCriteria: nonEmpty(options.criteria), Inputs: nonEmpty(options.inputs)}
	result, err := run.runtime.RunTeam(ctx, run.team, task, rolemodels.Binding{Model: options.model, Effort: options.effort})
	if err != nil && ctx.Err() == nil {
		errorCode, code, hint := harnessagent.ErrorCode(err), 1, ""
		if errors.Is(err, harnessagent.ErrTeamRoleUnknown) {
			errorCode, code = "team-role-unknown", 2
		} else {
			code, hint = agentFailureExit(errorCode, err)
		}
		newCommandOutput(stdout, stderr, outputOptions{JSON: options.json}).Error(errorCode, "error: "+safeAgentError(err), hint)
		return code
	}
	status := result.Delivery.Status
	if ctx.Err() != nil {
		status = "interrupted"
	}
	return reportTeam(stdout, stderr, options.json, run.session.Log.ID, status, result, run.runtime, nil)
}

func reportTeam(stdout, stderr io.Writer, jsonOutput bool, sessionID, status string, result harnessagent.TeamResult, runtime *harnessagent.Runtime, extra map[string]any) int {
	code := map[string]int{"completed": 0, "returned": 0, "blocked": 0, "interrupted": 130}[status]
	if status == "failed" {
		code = 1
	}
	if jsonOutput {
		value := map[string]any{"schema_version": 1, "status": status, "session_id": sessionID, "team": result.Team, "task": result.Task, "delivery": result.Delivery, "attempts": result.Attempts}
		for k, v := range extra {
			value[k] = v
		}
		if runtime != nil {
			total, failed, usage := runtime.Subagents()
			usage.Add(result.Usage)
			value["subagents"], value["usage"] = map[string]int{"total": total, "failed": failed}, usage
		}
		if newCommandOutput(stdout, stderr, outputOptions{JSON: true}).Result(value) != nil {
			return 1
		}
		return code
	}
	delivery := result.Delivery
	fmt.Fprintf(stdout, "\nTeam %s: %s\n%s\n", result.Team, status, delivery.Summary)
	if len(delivery.Artifacts) > 0 {
		fmt.Fprintln(stdout, "\nArtifacts:")
		for _, artifact := range delivery.Artifacts {
			fmt.Fprintln(stdout, "- "+artifact)
		}
	}
	if len(delivery.Evidence) > 0 {
		fmt.Fprintln(stdout, "\nEvidence:")
		for i, evidence := range delivery.Evidence {
			if i < len(result.Task.AcceptanceCriteria) {
				fmt.Fprintf(stdout, "%d. %s\n   %s\n", i+1, result.Task.AcceptanceCriteria[i], evidence)
			} else {
				fmt.Fprintln(stdout, "- "+evidence)
			}
		}
	}
	if len(delivery.OpenItems) > 0 {
		fmt.Fprintln(stdout, "\nOpen items:")
		for _, item := range delivery.OpenItems {
			fmt.Fprintln(stdout, "- "+item)
		}
	}
	return code
}

// resumeAgentTeam shows the recorded delivery of a team session instead of going on (FR-019). handled is false for
// other sessions.
func resumeAgentTeam(home string, options agentOptions, stdout, stderr io.Writer) (code int, handled bool) {
	path := filepath.Join(openai.NewStore(home).Root, "sessions", options.resumeID+".jsonl")
	events, _, err := session.Read(path)
	if err != nil || len(events) == 0 {
		return 0, false
	}
	var started struct {
		Team string `json:"team"`
	}
	if json.Unmarshal(events[0].Data, &started) != nil || started.Team == "" {
		return 0, false
	}
	log, _, err := session.Resume(path) // marks a cut-off team run
	if errors.Is(err, session.ErrBusy) {
		fmt.Fprintln(stderr, "error: agent-session-busy: the session is open in another process")
		return 6, true
	}
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1, true
	}
	log.Close()
	events, _, _ = session.Read(path)
	result := harnessagent.TeamResult{Team: started.Team, Delivery: teams.Delivery{Status: "failed", Summary: "The team was interrupted before it delivered.", Artifacts: []string{}, Evidence: []string{}, OpenItems: []string{}}}
	for _, event := range events {
		var data struct {
			Run      string          `json:"run"`
			Task     teams.Task      `json:"task"`
			Delivery *teams.Delivery `json:"delivery"`
			Attempts int             `json:"attempts"`
		}
		if json.Unmarshal(event.Data, &data) != nil || data.Run != "main" {
			continue
		}
		switch event.Type {
		case "team_started":
			result.Task = data.Task
		case "team_delivered":
			result.Delivery, result.Attempts = *data.Delivery, data.Attempts
		}
	}
	return reportTeam(stdout, stderr, options.json, log.ID, result.Delivery.Status, result, nil, nil), true
}

func nonEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
