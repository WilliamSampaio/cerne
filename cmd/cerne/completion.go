package main

import (
	"fmt"
	"io"
	"strings"
)

// completionItem is a single completion candidate: the literal word plus the message key for its
// localized one-line description (used only by the zsh script — bash has no description support).
type completionItem struct {
	name string
	desc messageID
}

var topLevelCompletionItems = []completionItem{
	{"setup", "completion.desc.setup"},
	{"init", "completion.desc.init"},
	{"restore", "completion.desc.restore"},
	{"doctor", "completion.desc.doctor"},
	{"status", "completion.desc.status"},
	{"link", "completion.desc.link"},
	{"unlink", "completion.desc.unlink"},
	{"origin", "completion.desc.origin"},
	{"migrate", "completion.desc.migrate"},
	{"workflow", "completion.desc.workflow"},
	{"context", "completion.desc.context"},
	{"skill", "completion.desc.skill"},
	{"git", "completion.desc.git"},
	{"config", "completion.desc.config"},
	{"triage", "completion.desc.triage"},
	{"pipeline", "completion.desc.pipeline"},
	{"runtime", "completion.desc.runtime"},
	{"delegate", "completion.desc.delegate"},
	{"completion", "completion.desc.completion"},
	{"uninstall", "completion.desc.uninstall"},
}

// Second-level completion is limited to subcommands with a fixed, closed vocabulary at that
// position. Free-form arguments (paths, project names, languages) remain out of scope, and so does
// "triage hook", which is internal.
var secondLevelCompletionItems = []struct {
	parent string
	items  []completionItem
}{
	{"setup", []completionItem{{"--plain", "completion.desc.setup.plain"}}},
	{"config", []completionItem{
		{"set", "completion.desc.config.set"},
		{"get", "completion.desc.config.get"},
		{"unset", "completion.desc.config.unset"},
	}},
	{"origin", []completionItem{
		{"set", "completion.desc.origin.set"},
		{"unset", "completion.desc.origin.unset"},
	}},
	{"skill", []completionItem{{"install", "completion.desc.skill.install"}}},
	{"workflow", []completionItem{{"setup", "completion.desc.workflow.setup"}}},
	{"git", []completionItem{{"inspect", "completion.desc.git.inspect"}}},
	{"triage", []completionItem{
		{"install", "completion.desc.triage.install"},
		{"uninstall", "completion.desc.triage.uninstall"},
		{"on", "completion.desc.triage.on"},
		{"off", "completion.desc.triage.off"},
		{"accept", "completion.desc.triage.accept"},
		{"status", "completion.desc.triage.status"},
	}},
	{"pipeline", []completionItem{
		{"list", "completion.desc.pipeline.list"},
		{"show", "completion.desc.pipeline.show"},
		{"role", "completion.desc.pipeline.role"},
		{"validate", "completion.desc.pipeline.validate"},
	}},
	{"runtime", []completionItem{
		{"list", "completion.desc.runtime.list"},
		{"models", "completion.desc.runtime.models"},
		{"set", "completion.desc.runtime.set"},
		{"unset", "completion.desc.runtime.unset"},
		{"add", "completion.desc.runtime.add"},
		{"remove", "completion.desc.runtime.remove"},
		{"block", "completion.desc.runtime.block"},
		{"unblock", "completion.desc.runtime.unblock"},
	}},
	{"delegate", []completionItem{
		{"read", "completion.desc.delegate.read"},
		{"write", "completion.desc.delegate.write"},
	}},
}

// Third level: the only closed-vocabulary word after "config set|get|unset" is the literal
// argument "language" (config manages no other key).
var configLanguageCompletionItems = []completionItem{{"language", "completion.desc.config.language"}}

// Only the main repository name is known without reading the manifest.
var originSourceCompletionItems = []completionItem{{"source", "completion.desc.origin.source"}}

// Third level after "skill install" and "runtime block|unblock", fourth after "runtime set <role>", and
// the value accepted by "--runtime" wherever it appears (workflow setup, git inspect).
var agentCompletionItems = []completionItem{
	{"codex", "completion.desc.agent.codex"},
	{"claude", "completion.desc.agent.claude"},
	{"antigravity", "completion.desc.agent.antigravity"},
}

// Fourth level: the skill name accepted by "skill install <agent>", which depends on the agent.
var skillNameCompletionItems = []completionItem{
	{"cerne-context", "completion.desc.skillname.cerne-context"},
	{"cerne-product-discovery", "completion.desc.skillname.cerne-product-discovery"},
	{"cerne-git-workflow", "completion.desc.skillname.cerne-git-workflow"},
	{"repo-polish", "completion.desc.skillname.repo-polish"},
	{"ponytail", "completion.desc.skillname.ponytail"},
}

var antigravitySkillNameCompletionItems = []completionItem{
	{"cerne-git-workflow", "completion.desc.skillname.cerne-git-workflow"},
	{"repo-polish", "completion.desc.skillname.repo-polish"},
	{"ponytail", "completion.desc.skillname.ponytail"},
}

// Third level after "triage install|uninstall": the chats that accept the hook.
var triageChatCompletionItems = []completionItem{
	{"codex", "completion.desc.agent.codex"},
	{"claude", "completion.desc.agent.claude"},
}

// Built-in flows and roles only: completion does not read the user's own definitions.
var flowCompletionItems = []completionItem{
	{"question", "completion.desc.flow.question"},
	{"fix", "completion.desc.flow.fix"},
	{"improvement", "completion.desc.flow.improvement"},
	{"idea", "completion.desc.flow.idea"},
}

var roleCompletionItems = []completionItem{
	{"advisor", "completion.desc.role.advisor"},
	{"analyst", "completion.desc.role.analyst"},
	{"implementer", "completion.desc.role.implementer"},
	{"reviewer", "completion.desc.role.reviewer"},
}

func completionNames(items []completionItem) string {
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.name
	}
	return strings.Join(names, " ")
}

var completionSubcommands = completionNames(topLevelCompletionItems)

const bashCompletionTemplate = `_cerne_completions() {
  if [ "$COMP_CWORD" -eq 1 ]; then
    COMPREPLY=( $(compgen -W "%s" -- "${COMP_WORDS[1]}") )
    return
  fi
  if [ "$COMP_CWORD" -eq 2 ]; then
    case "${COMP_WORDS[1]}" in
%s
    esac
    return
  fi
  if [ "$COMP_CWORD" -eq 3 ]; then
    case "${COMP_WORDS[1]} ${COMP_WORDS[2]}" in
      "workflow setup") COMPREPLY=( $(compgen -W "--provider --runtime" -- "${COMP_WORDS[3]}") ) ;;
      "config set"|"config get"|"config unset") COMPREPLY=( $(compgen -W "%s" -- "${COMP_WORDS[3]}") ) ;;
      "origin set"|"origin unset") COMPREPLY=( $(compgen -W "%s" -- "${COMP_WORDS[3]}") ) ;;
      "skill install") COMPREPLY=( $(compgen -W "%s --global" -- "${COMP_WORDS[3]}") ) ;;
      "triage install"|"triage uninstall") COMPREPLY=( $(compgen -W "%s" -- "${COMP_WORDS[3]}") ) ;;
      "pipeline show") COMPREPLY=( $(compgen -W "%s" -- "${COMP_WORDS[3]}") ) ;;
      "pipeline role"|"runtime set"|"runtime unset") COMPREPLY=( $(compgen -W "%s" -- "${COMP_WORDS[3]}") ) ;;
      "runtime block"|"runtime unblock"|"runtime models") COMPREPLY=( $(compgen -W "%s" -- "${COMP_WORDS[3]}") ) ;;
    esac
    return
  fi
  if [ "$COMP_CWORD" -eq 4 ]; then
    if [ "${COMP_WORDS[1]}" = "workflow" ] && [ "${COMP_WORDS[3]}" = "--provider" ]; then
      COMPREPLY=( $(compgen -W "speckit openspec" -- "${COMP_WORDS[4]}") )
    elif [ "${COMP_WORDS[1]}" = "workflow" ] && [ "${COMP_WORDS[3]}" = "--runtime" ]; then
      COMPREPLY=( $(compgen -W "codex claude" -- "${COMP_WORDS[4]}") )
    elif [ "${COMP_WORDS[1]}" = "git" ] && [ "${COMP_WORDS[3]}" = "--runtime" ]; then
      COMPREPLY=( $(compgen -W "%s" -- "${COMP_WORDS[4]}") )
    elif [ "${COMP_WORDS[1]}" = "skill" ] && [ "${COMP_WORDS[2]}" = "install" ]; then
      case "${COMP_WORDS[3]}" in
        antigravity) COMPREPLY=( $(compgen -W "%s --global" -- "${COMP_WORDS[4]}") ) ;;
        codex|claude) COMPREPLY=( $(compgen -W "%s --global" -- "${COMP_WORDS[4]}") ) ;;
      esac
    elif [ "${COMP_WORDS[1]}" = "runtime" ] && [ "${COMP_WORDS[2]}" = "set" ]; then
      COMPREPLY=( $(compgen -W "%s" -- "${COMP_WORDS[4]}") )
    fi
  fi
  if [ "$COMP_CWORD" -eq 5 ] && [ "${COMP_WORDS[1]}" = "workflow" ] && [ "${COMP_WORDS[2]}" = "setup" ]; then
    COMPREPLY=( $(compgen -W "--provider --runtime" -- "${COMP_WORDS[5]}") )
  fi
  if [ "$COMP_CWORD" -eq 5 ] && [ "${COMP_WORDS[1]}" = "skill" ] && [ "${COMP_WORDS[2]}" = "install" ]; then
    COMPREPLY=( $(compgen -W "--global" -- "${COMP_WORDS[5]}") )
  fi
  if [ "$COMP_CWORD" -eq 6 ] && [ "${COMP_WORDS[1]}" = "workflow" ] && [ "${COMP_WORDS[2]}" = "setup" ]; then
    if [ "${COMP_WORDS[5]}" = "--provider" ]; then
      COMPREPLY=( $(compgen -W "speckit openspec" -- "${COMP_WORDS[6]}") )
    elif [ "${COMP_WORDS[5]}" = "--runtime" ]; then
      COMPREPLY=( $(compgen -W "codex claude" -- "${COMP_WORDS[6]}") )
    fi
  fi
}
complete -F _cerne_completions cerne
`

func bashCompletionScriptText() string {
	var cases strings.Builder
	for _, entry := range secondLevelCompletionItems {
		fmt.Fprintf(&cases, "      %s) COMPREPLY=( $(compgen -W \"%s\" -- \"${COMP_WORDS[2]}\") ) ;;\n",
			entry.parent, completionNames(entry.items))
	}
	agentNames := completionNames(agentCompletionItems)
	runtimeNames := completionNames(agentCompletionItems)
	return fmt.Sprintf(bashCompletionTemplate,
		completionSubcommands,
		strings.TrimSuffix(cases.String(), "\n"),
		completionNames(configLanguageCompletionItems),
		completionNames(originSourceCompletionItems),
		agentNames,
		completionNames(triageChatCompletionItems),
		completionNames(flowCompletionItems),
		completionNames(roleCompletionItems),
		runtimeNames,
		agentNames,
		completionNames(antigravitySkillNameCompletionItems),
		completionNames(skillNameCompletionItems),
		runtimeNames,
	)
}

const zshCompletionTemplate = `#compdef cerne

if ! (( $+functions[compdef] )); then
  autoload -Uz compinit && compinit -u
fi

_cerne() {
  if (( CURRENT == 2 )); then
    local -a subcommands
    subcommands=(
%s
    )
    _describe 'command' subcommands
  elif (( CURRENT == 3 )); then
    local -a actions
    case ${words[2]} in
%s
    esac
    (( ${#actions} )) && _describe 'action' actions
  elif (( CURRENT == 4 )); then
    local -a values
    case "${words[2]} ${words[3]}" in
      "workflow setup") values=( '--provider:workflow provider' '--runtime:chat runtime' ) ;;
      "config set"|"config get"|"config unset") values=(
%s
      ) ;;
      "origin set"|"origin unset") values=(
%s
      ) ;;
      "skill install") values=(
%s
        '--global:install for all projects'
      ) ;;
      "triage install"|"triage uninstall") values=(
%s
      ) ;;
      "pipeline show") values=(
%s
      ) ;;
      "pipeline role"|"runtime set"|"runtime unset") values=(
%s
      ) ;;
      "runtime block"|"runtime unblock"|"runtime models") values=(
%s
      ) ;;
    esac
    (( ${#values} )) && _describe 'value' values
  elif (( CURRENT == 5 )); then
    local -a values
    if [[ ${words[2]} == workflow && ${words[4]} == --provider ]]; then
      values=( 'speckit:Spec Kit' 'openspec:OpenSpec' )
    elif [[ ${words[2]} == workflow && ${words[4]} == --runtime ]]; then
      values=( 'codex:Codex' 'claude:Claude Code' )
    elif [[ ${words[2]} == git && ${words[4]} == --runtime ]]; then
      values=(
%s
      )
    elif [[ ${words[2]} == skill && ${words[3]} == install ]]; then
      case ${words[4]} in
        antigravity) values=(
%s
          '--global:install for all projects'
        ) ;;
        codex|claude) values=(
%s
          '--global:install for all projects'
        ) ;;
      esac
    elif [[ ${words[2]} == runtime && ${words[3]} == set ]]; then
      values=(
%s
      )
    fi
    (( ${#values} )) && _describe 'value' values
  elif (( CURRENT == 6 )) && [[ ${words[2]} == workflow && ${words[3]} == setup ]]; then
    local -a values
    values=( '--provider:workflow provider' '--runtime:chat runtime' )
    _describe 'option' values
  elif (( CURRENT == 6 )) && [[ ${words[2]} == skill && ${words[3]} == install ]]; then
    local -a values
    values=( '--global:install for all projects' )
    _describe 'option' values
  elif (( CURRENT == 7 )) && [[ ${words[2]} == workflow && ${words[3]} == setup ]]; then
    local -a values
    if [[ ${words[6]} == --provider ]]; then
      values=( 'speckit:Spec Kit' 'openspec:OpenSpec' )
    elif [[ ${words[6]} == --runtime ]]; then
      values=( 'codex:Codex' 'claude:Claude Code' )
    fi
    (( ${#values} )) && _describe 'value' values
  fi
}

compdef _cerne cerne
`

// zshDescribeEntry renders a single _describe candidate as 'word:description', the format zsh
// uses to show the description of the item currently selected/highlighted in the completion menu.
func zshDescribeEntry(item completionItem, messages localizer) string {
	description := strings.ReplaceAll(messages.text(item.desc), "'", `'\''`)
	return "      '" + item.name + ":" + description + "'"
}

// zshDescribeBlock renders each item on its own line, for embedding inside a "name=( ... )" array.
func zshDescribeBlock(items []completionItem, messages localizer) string {
	lines := make([]string, len(items))
	for i, item := range items {
		lines[i] = zshDescribeEntry(item, messages)
	}
	return strings.Join(lines, "\n")
}

func zshCompletionScriptText(messages localizer) string {
	var subcommands strings.Builder
	for i, item := range topLevelCompletionItems {
		if i > 0 {
			subcommands.WriteString("\n")
		}
		subcommands.WriteString(zshDescribeEntry(item, messages))
	}

	var cases strings.Builder
	for _, entry := range secondLevelCompletionItems {
		fmt.Fprintf(&cases, "      %s) actions=(\n", entry.parent)
		for _, item := range entry.items {
			cases.WriteString(zshDescribeEntry(item, messages))
			cases.WriteString("\n")
		}
		cases.WriteString("      ) ;;\n")
	}

	agentBlock := zshDescribeBlock(agentCompletionItems, messages)
	runtimeBlock := zshDescribeBlock(agentCompletionItems, messages)
	return fmt.Sprintf(zshCompletionTemplate,
		subcommands.String(),
		strings.TrimSuffix(cases.String(), "\n"),
		zshDescribeBlock(configLanguageCompletionItems, messages),
		zshDescribeBlock(originSourceCompletionItems, messages),
		agentBlock,
		zshDescribeBlock(triageChatCompletionItems, messages),
		zshDescribeBlock(flowCompletionItems, messages),
		zshDescribeBlock(roleCompletionItems, messages),
		runtimeBlock,
		agentBlock,
		zshDescribeBlock(antigravitySkillNameCompletionItems, messages),
		zshDescribeBlock(skillNameCompletionItems, messages),
		runtimeBlock,
	)
}

func runCompletion(args []string, stdout, stderr io.Writer, messages localizer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageCompletionHelp))
		return 0
	}
	if len(args) != 1 {
		fmt.Fprint(stderr, messages.text("completion.usage"))
		return 2
	}
	switch args[0] {
	case "bash":
		fmt.Fprint(stdout, bashCompletionScriptText())
		return 0
	case "zsh":
		fmt.Fprint(stdout, zshCompletionScriptText(messages))
		return 0
	default:
		fmt.Fprint(stderr, messages.text("completion.usage"))
		return 2
	}
}
