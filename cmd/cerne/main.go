package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/WilliamSampaio/cerne-cli/internal/filecheck"
	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/localization"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

var version = "0.14.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

var currentDirectory = os.Getwd

func run(args []string, stdout, stderr io.Writer) int {
	if isTriageHook(args) {
		home, _ := os.UserHomeDir()
		return runTriageHook(args[2:], os.Stdin, stdout, home)
	}
	stderr = presentDiagnostics(stderr)
	languageValue, commandArgs, valid := parseGlobalLanguage(args)
	if !valid {
		fmt.Fprint(stderr, (localizer{language: localization.Default}).text(messageInvalidGlobalOption))
		return 2
	}
	home, _ := os.UserHomeDir()
	environment, environmentSet := os.LookupEnv("CERNE_LANG")
	language, err := localization.Resolve(languageValue, environment, environmentSet, home)
	if err != nil {
		selected := localization.Default
		if parsed, parseErr := localization.Parse(languageValue); parseErr == nil && languageValue != "" {
			selected = parsed
		} else if parsed, parseErr := localization.Parse(environment); parseErr == nil && environmentSet {
			selected = parsed
		}
		messages := localizer{language: selected}
		var invalid localization.InvalidLanguageError
		if errors.As(err, &invalid) {
			fmt.Fprint(stderr, messages.text(messageInvalidLanguage, invalid.Value))
			return 2
		}
		renderConfigFailure(stderr, messages, err)
		return 1
	}
	return runLocalized(commandArgs, stdout, stderr, localizer{language: language}, home)
}

func runLocalized(args []string, stdout, stderr io.Writer, messages localizer, home string) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageGlobalHelp))
		return 0
	}
	if len(args) == 1 && args[0] == "--version" {
		renderVersion(stdout)
		return 0
	}
	if len(args) == 0 {
		if setupIsTerminal(stdout) {
			return runHome(stdout, stderr, messages, home)
		}
		return commandUsageError(stderr, messages, "command.missing")
	}
	if args[0] == "self-destruct" { // Hidden alias: same confirmation, same steps.
		args = append([]string{"uninstall"}, args[1:]...)
	}
	stdout = presentResults(stdout, args, messages)
	switch args[0] {
	case "setup":
		return runSetup(args[1:], stdout, stderr, messages, home)
	case "init":
		status := runInit(args[1:], stdout, stderr, messages)
		if parsed, ok := parseInitArgs(args[1:]); ok && status == 0 {
			if current, err := currentDirectory(); err == nil {
				suggestSetup(stdout, filepath.Join(current, parsed.Name), messages)
			}
		}
		return status
	case "restore":
		return runRestore(args[1:], stdout, stderr, messages)
	case "doctor":
		return runDoctor(args[1:], stdout, stderr, messages)
	case "status":
		return runStatus(args[1:], stdout, stderr, messages)
	case "link":
		return runLink(args[1:], stdout, stderr, messages)
	case "unlink":
		return runUnlink(args[1:], stdout, stderr, messages)
	case "origin", "migrate":
		// Removidos na 0.23.0; a mensagem diz o que fazer no lugar.
		fmt.Fprint(stderr, messages.text(messageID("command.removed."+args[0])))
		return 2
	case "workflow":
		return runWorkflow(args[1:], stdout, stderr, messages)
	case "context":
		return runContext(args[1:], stdout, stderr, messages)
	case "skill":
		return runSkill(args[1:], stdout, stderr, messages)
	case "triage":
		return runTriage(args[1:], stdout, stderr, messages, home)
	case "pipeline":
		return runPipeline(args[1:], stdout, stderr, messages, home)
	case "runtime":
		return runRuntime(args[1:], stdout, stderr, messages, home)
	case "delegate":
		return runDelegate(args[1:], stdout, stderr, messages, home)
	case "config":
		return runConfig(args[1:], stdout, stderr, messages, home)
	case "agent":
		if len(args) == 1 && !setupInputIsTerminal() {
			return commandUsageError(stderr, messages, "command.unknown")
		}
		return runAgent(args[1:], stdout, stderr, messages, home)
	case "uninstall":
		return runUninstall(args[1:], stdout, stderr, messages, home)
	case "completion":
		return runCompletion(args[1:], stdout, stderr, messages)
	default:
		return commandUsageError(stderr, messages, "command.unknown")
	}
}

func parseGlobalLanguage(args []string) (string, []string, bool) {
	if len(args) == 0 || args[0] != "--lang" {
		return "", args, true
	}
	if len(args) < 2 || args[1] == "" {
		return "", nil, false
	}
	return args[1], args[2:], true
}

func adaptGit(inspect func(string) (gitexec.Repository, error)) workspace.GitInspect {
	if inspect == nil {
		return nil
	}
	return func(path string) (workspace.RepositoryFacts, error) {
		result, err := inspect(path)
		return workspace.RepositoryFacts{
			RequestedRoot: result.RequestedRoot,
			WorktreeRoot:  result.WorktreeRoot,
			CommonDir:     result.CommonDir,
		}, err
	}
}

func adaptStatus(collect func(string) (gitexec.RepositoryStatus, error)) workspace.GitStatus {
	return func(path string) (workspace.GitRepositoryStatus, error) {
		result, err := collect(path)
		return workspace.GitRepositoryStatus{
			Path:           result.Path,
			Branch:         result.Branch,
			Commit:         result.Commit,
			ModifiedCount:  result.ModifiedCount,
			StagedCount:    result.StagedCount,
			UntrackedCount: result.UntrackedCount,
		}, err
	}
}

func adaptLink(inspect func(string) (gitexec.LinkRepository, error)) workspace.LinkGitInspect {
	return func(path string) (workspace.LinkRepositoryFacts, error) {
		result, err := inspect(path)
		return workspace.LinkRepositoryFacts{
			RequestedPath: result.RequestedPath,
			WorktreeRoot:  result.WorktreeRoot,
			CommonDir:     result.CommonDir,
			IsBare:        result.IsBare,
			HasWorktree:   result.HasWorktree,
		}, err
	}
}

func adaptAccess(path string) workspace.AccessResult {
	result := filecheck.Access(path)
	return workspace.AccessResult{
		Path:   result.Path,
		Read:   workspace.AccessOutcome(result.Read),
		Write:  workspace.AccessOutcome(result.Write),
		Reason: result.Reason,
	}
}

func symbol(severity workspace.Severity) string {
	switch severity {
	case workspace.Error:
		return "✗"
	case workspace.Warning:
		return "!"
	default:
		return "✓"
	}
}

func commandUsageError(stderr io.Writer, messages localizer, id messageID) int {
	fmt.Fprint(stderr, messages.text(id))
	return 2
}
