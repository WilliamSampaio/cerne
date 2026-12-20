package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/workflowexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

func runPipeline(args []string, stdout, stderr io.Writer, messages localizer, home string) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messagePipelineHelp))
		return 0
	}
	if len(args) == 1 && args[0] == "validate" {
		return runPipelineValidate(stdout, stderr, messages, home)
	}
	list := len(args) == 1 && args[0] == "list"
	if !list && (len(args) != 2 || args[0] != "show" && args[0] != "role" || args[1] == "" || strings.HasPrefix(args[1], "-")) {
		fmt.Fprint(stderr, messages.text("pipeline.usage"))
		return 2
	}
	settings := delegation.Settings{Version: 1}
	if home != "" {
		var err error
		if settings, err = delegation.LoadSettings(home); err != nil {
			return renderDelegationFailure(stderr, messages, err)
		}
	}
	definitions, err := loadDefinitions(home, settings)
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	renderPendingDefinitions(stderr, messages, definitions)
	if list {
		renderDefinitions(stdout, messages, definitions)
		return 0
	}
	if args[0] == "role" {
		agent, err := definitions.Agent(args[1])
		if err != nil {
			return renderDelegationFailure(stderr, messages, err)
		}
		if layoutEnabled(stdout) {
			fmt.Fprintln(stdout, heading(stdout, agent.ID, definitionOrigin(messages, agent.Origin))+"\n  "+roleDescription(messages, agent)+"\n")
		} else {
			fmt.Fprint(stdout, messages.text("pipeline.role", agent.ID, definitionOrigin(messages, agent.Origin), roleDescription(messages, agent)))
		}
		fmt.Fprintln(stdout, agent.Instructions)
		return 0
	}
	pipeline, err := definitions.Pipeline(args[1])
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	renderPipeline(stdout, messages, pipeline, settings, optionalWorkspaceRoot())
	return 0
}

// runPipelineValidate confere as definições globais e do workspace, aceitas ou não.
func runPipelineValidate(stdout, stderr io.Writer, messages localizer, home string) int {
	knowledge, err := workspaceKnowledge(optionalWorkspaceRoot())
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	if problems := delegation.Validate(home, knowledge); len(problems) > 0 {
		for _, problem := range problems {
			renderDelegationFailure(stderr, messages, problem)
		}
		return 1
	}
	own, err := delegation.LoadWorkspace(knowledge)
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	global, err := delegation.Load(home, "", false)
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	agents, pipelines := len(own.Agents), len(own.Pipelines)
	for _, agent := range global.Agents {
		if agent.Origin == delegation.OriginGlobal {
			agents++
		}
	}
	for _, pipeline := range global.Pipelines {
		if pipeline.Origin == delegation.OriginGlobal {
			pipelines++
		}
	}
	if agents+pipelines == 0 {
		fmt.Fprint(stdout, messages.text("pipeline.validate.none"))
		return 0
	}
	fmt.Fprint(stdout, messages.text("pipeline.validate.valid", agents, pipelines))
	return 0
}

func renderDefinitions(stdout io.Writer, messages localizer, definitions delegation.Definitions) {
	width := columnWidth(append(definitions.PipelineIDs(), definitions.AgentIDs()...))
	invalid := len(definitions.Invalid()) > 0
	listTitle(stdout, messages, "pipeline.list.title")
	fmt.Fprint(stdout, messages.text("pipeline.list.pipelines"))
	for _, id := range definitions.PipelineIDs() {
		pipeline, err := definitions.Pipeline(id)
		if err != nil {
			invalid = true
			fmt.Fprintf(stdout, "  %-*s  [%s]\n", width, id, messages.text("delegation.invalid"))
			continue
		}
		fmt.Fprintf(stdout, "  %-*s  %s %s\n", width, id, styledText(stdout, "["+definitionOrigin(messages, pipeline.Origin)+"]", ansiDim), pipelineDescription(messages, pipeline))
	}
	fmt.Fprint(stdout, messages.text("pipeline.list.agents"))
	for _, id := range definitions.AgentIDs() {
		agent, err := definitions.Agent(id)
		if err != nil {
			fmt.Fprintf(stdout, "  %-*s  [%s]\n", width, id, messages.text("delegation.invalid"))
			continue
		}
		fmt.Fprintf(stdout, "  %-*s  %s %s\n", width, id, styledText(stdout, "["+definitionOrigin(messages, agent.Origin)+"]", ansiDim), roleDescription(messages, agent))
	}
	if invalid {
		fmt.Fprint(stdout, messages.text("pipeline.list.invalid"))
	}
}

func renderPipeline(stdout io.Writer, messages localizer, pipeline delegation.Pipeline, settings delegation.Settings, root string) {
	if layoutEnabled(stdout) {
		fmt.Fprintln(stdout, heading(stdout, pipeline.ID, definitionOrigin(messages, pipeline.Origin))+"\n  "+pipelineDescription(messages, pipeline)+"\n")
	} else {
		fmt.Fprint(stdout, messages.text("pipeline.title", pipeline.ID, definitionOrigin(messages, pipeline.Origin), pipelineDescription(messages, pipeline)))
	}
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
	renderPipelineKnowledge(stdout, messages, root)
	fmt.Fprint(stdout, "\n"+delegation.Conduct(pipeline, chatAgent()))
}

// chatAgent identifica o agente da conversa que rodou o comando, quando ele se anuncia no ambiente.
func chatAgent() string {
	if os.Getenv("CLAUDECODE") != "" {
		return "claude"
	}
	return ""
}

func renderPipelineKnowledge(stdout io.Writer, messages localizer, root string) {
	if root == "" {
		return
	}
	report := workspace.Context(root, workflowexec.Describe)
	if report.Knowledge == nil {
		return
	}
	knowledge := report.Knowledge
	var paths []string
	for _, dir := range []string{knowledge.ProductPath, knowledge.PoliciesPath, knowledge.DecisionsPath} {
		collectKnowledgeMarkdown(dir, root, &paths)
	}
	var specs []string
	if entries, err := os.ReadDir(knowledge.SpecsPath); err == nil {
		for _, entry := range entries {
			if safeKnowledgeName(entry.Name()) && entry.IsDir() {
				specs = append(specs, knowledgeReference(root, filepath.Join(knowledge.SpecsPath, entry.Name()))+"/")
			}
		}
	}
	sort.Slice(specs, func(i, j int) bool {
		a, b := specNumber(filepath.Base(strings.TrimSuffix(specs[i], "/"))), specNumber(filepath.Base(strings.TrimSuffix(specs[j], "/")))
		if a != b {
			return a > b
		}
		return specs[i] > specs[j]
	})
	paths = append(paths, specs...)
	if len(paths) == 0 {
		return
	}
	shown := min(len(paths), 39)
	if len(paths) > 39 {
		shown = 38
	}
	fmt.Fprint(stdout, "\n"+messages.text("pipeline.knowledge.heading"))
	for _, path := range paths[:shown] {
		fmt.Fprintln(stdout, "  "+shellKnowledgePath(path))
	}
	if len(paths) > shown {
		var collections []string
		for _, dir := range []string{knowledge.ProductPath, knowledge.PoliciesPath, knowledge.DecisionsPath, knowledge.SpecsPath} {
			if dir != "" {
				collections = append(collections, shellKnowledgePath(knowledgeReference(root, dir)+"/"))
			}
		}
		fmt.Fprint(stdout, messages.text("pipeline.knowledge.omitted", len(paths)-shown, strings.Join(collections, ", ")))
	}
}

func collectKnowledgeMarkdown(dir, root string, paths *[]string) {
	if dir == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !safeKnowledgeName(entry.Name()) || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			collectKnowledgeMarkdown(path, root, paths)
		} else if entry.Type().IsRegular() && strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			*paths = append(*paths, knowledgeReference(root, path))
		}
	}
}

func safeKnowledgeName(name string) bool {
	if strings.HasPrefix(name, ".") {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func knowledgeReference(root, path string) string {
	relative, _ := filepath.Rel(root, path)
	return filepath.ToSlash(relative)
}

func specNumber(name string) int {
	end := 0
	for end < len(name) && name[end] >= '0' && name[end] <= '9' {
		end++
	}
	number, _ := strconv.Atoi(name[:end])
	return number
}

func shellKnowledgePath(path string) string {
	for _, r := range path {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_./-", r) {
			return "'" + strings.ReplaceAll(path, "'", "'\"'\"'") + "'"
		}
	}
	return path
}

// Only the built-in descriptions are translated, and only for people. Agents keep the original text.
func pipelineDescription(messages localizer, pipeline delegation.Pipeline) string {
	if pipeline.Origin == delegation.OriginBuiltin {
		if text, ok := messages.find(messageID("definition.flow." + pipeline.ID)); ok {
			return text
		}
	}
	return pipeline.Description
}

func roleDescription(messages localizer, agent delegation.Agent) string {
	if agent.Origin == delegation.OriginBuiltin {
		if text, ok := messages.find(messageID("definition.role." + agent.ID)); ok {
			return text
		}
	}
	return agent.Description
}

// listTitle heads a list in a terminal. Redirected lists start at the first block, as always.
func listTitle(stdout io.Writer, messages localizer, id messageID) {
	if layoutEnabled(stdout) {
		fmt.Fprintln(stdout, heading(stdout, messages.text(id), ""))
	}
}

func definitionOrigin(messages localizer, origin delegation.Origin) string {
	return messages.text(messageID("delegation.origin." + string(origin)))
}

func sortedNames(names []string) []string {
	slices.Sort(names)
	return names
}
