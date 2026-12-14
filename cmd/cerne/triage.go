package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/chathook"
	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

var errNoWorkspace = errors.New("fora de um workspace")

func runTriage(args []string, stdout, stderr io.Writer, messages localizer, home string) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageTriageHelp))
		return 0
	}
	withChat := len(args) == 2 && (args[0] == "install" || args[0] == "uninstall") && slices.Contains(chathook.Chats, args[1])
	alone := len(args) == 1 && (args[0] == "on" || args[0] == "off" || args[0] == "status")
	if !withChat && !alone {
		fmt.Fprint(stderr, messages.text("triage.usage"))
		return 2
	}
	if home == "" {
		fmt.Fprint(stderr, messages.text("common.home"))
		return 1
	}
	switch args[0] {
	case "install":
		return runTriageInstall(args[1], stdout, stderr, messages, home)
	case "uninstall":
		return runTriageUninstall(args[1], stdout, stderr, messages, home)
	case "status":
		return runTriageStatus(stdout, stderr, messages, home)
	default:
		return runTriageSwitch(args[0] == "on", stdout, stderr, messages, home)
	}
}

func runTriageInstall(chat string, stdout, stderr io.Writer, messages localizer, home string) int {
	executable, err := installedExecutable()
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	settings, err := delegation.LoadSettings(home)
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	previous := settings.Installations[chat]
	directory := chathook.Directory(chat, home, os.LookupEnv)
	plan, err := chathook.Install(chat, directory, executable, chathook.Added{Command: previous.Command, Permissions: previous.Permissions})
	if err != nil {
		return renderChatFailure(stderr, messages, err)
	}
	if len(plan.Files) > 0 {
		fmt.Fprint(stdout, messages.text("triage.install.files", chat))
		for _, file := range plan.Files {
			fmt.Fprintf(stdout, "  %s\n", file.Path)
		}
		fmt.Fprint(stdout, messages.text("triage.install.changes"))
		if err := plan.Apply(); err != nil {
			return renderChatFailure(stderr, messages, err)
		}
	}
	err = delegation.UpdateSettings(home, func(settings *delegation.Settings) error {
		if settings.Installations == nil {
			settings.Installations = map[string]delegation.Installation{}
		}
		settings.Installations[chat] = delegation.Installation{Version: 1, Command: plan.Added.Command, Permissions: plan.Added.Permissions}
		return nil
	})
	if err != nil {
		plan.Revert()
		return renderDelegationFailure(stderr, messages, err)
	}
	if len(plan.Files) == 0 {
		fmt.Fprint(stdout, messages.text("triage.install.unchanged", chat))
		return 0
	}
	fmt.Fprint(stdout, messages.text("triage.install.done", chat))
	if chat == "codex" {
		fmt.Fprint(stdout, messages.text("triage.install.codex-approval"))
	}
	fmt.Fprint(stdout, messages.text("triage.install.next"))
	return 0
}

func runTriageUninstall(chat string, stdout, stderr io.Writer, messages localizer, home string) int {
	settings, err := delegation.LoadSettings(home)
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	added, installed := settings.Installations[chat]
	plan, err := chathook.Uninstall(chat, chathook.Directory(chat, home, os.LookupEnv), chathook.Added{Command: added.Command, Permissions: added.Permissions})
	if err != nil {
		return renderChatFailure(stderr, messages, err)
	}
	if !installed && len(plan.Files) == 0 {
		fmt.Fprint(stdout, messages.text("triage.uninstall.absent", chat))
		return 0
	}
	if err := plan.Apply(); err != nil {
		return renderChatFailure(stderr, messages, err)
	}
	err = delegation.UpdateSettings(home, func(settings *delegation.Settings) error {
		delete(settings.Installations, chat)
		return nil
	})
	if err != nil {
		plan.Revert()
		return renderDelegationFailure(stderr, messages, err)
	}
	_ = os.Remove(triageSeenPath(home, chat))
	fmt.Fprint(stdout, messages.text("triage.uninstall.done", chat))
	return 0
}

func runTriageSwitch(enabled bool, stdout, stderr io.Writer, messages localizer, home string) int {
	root := optionalWorkspaceRoot()
	if root == "" {
		return renderDelegationFailure(stderr, messages, delegation.Failure{Code: "workspace-not-found"})
	}
	err := delegation.UpdateSettings(home, func(settings *delegation.Settings) error {
		settings.ChangeWorkspace(root, func(workspace *delegation.WorkspaceSettings) {
			workspace.Triage = nil
			if !enabled {
				workspace.Triage = &enabled
			}
		})
		return nil
	})
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	state := messageID("triage.off")
	if enabled {
		state = "triage.on"
	}
	fmt.Fprint(stdout, messages.text(state, root))
	return 0
}

func runTriageStatus(stdout, stderr io.Writer, messages localizer, home string) int {
	settings, err := delegation.LoadSettings(home)
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	definitions, err := delegation.Builtin()
	if err != nil {
		return renderDelegationFailure(stderr, messages, err)
	}
	fmt.Fprint(stdout, messages.text("triage.status.chats"))
	width := columnWidth(chathook.Chats)
	for _, chat := range chathook.Chats {
		fmt.Fprintf(stdout, "  %-*s  %s\n", width, chat, triageChatState(messages, settings, home, chat))
	}
	status := 0
	found, err := currentDelegationWorkspace()
	var failure delegation.Failure
	switch {
	case errors.As(err, &failure) && failure.Code == "workspace-not-found":
		fmt.Fprint(stdout, messages.text("triage.status.no-workspace"))
	case err != nil:
		status = renderDelegationFailure(stderr, messages, err)
	case settings.TriageEnabled(found.Root):
		fmt.Fprint(stdout, messages.text("triage.status.on", found.Name))
	default:
		fmt.Fprint(stdout, messages.text("triage.status.off", found.Name))
	}
	fmt.Fprint(stdout, messages.text("runtime.list.agents"))
	width = columnWidth(definitions.AgentIDs())
	for _, agent := range definitions.AgentIDs() {
		fmt.Fprintf(stdout, "  %-*s  %s\n", width, agent, executorLabel(messages, settings, found.Root, agent))
	}
	return status
}

// triageChatState compara a configuração do chat com o que foi instalado. A última ação do hook é a
// única prova de que ele foi aprovado e está funcionando.
func triageChatState(messages localizer, settings delegation.Settings, home, chat string) string {
	added, installed := settings.Installations[chat]
	if !installed {
		return messages.text("triage.state.absent")
	}
	plan, err := chathook.Uninstall(chat, chathook.Directory(chat, home, os.LookupEnv), chathook.Added{Command: added.Command, Permissions: added.Permissions})
	if err != nil || len(plan.Files) == 0 {
		return messages.text("triage.state.modified", chat)
	}
	info, err := os.Stat(triageSeenPath(home, chat))
	if err == nil {
		return messages.text("triage.state.seen", info.ModTime().Local().Format(time.DateTime))
	}
	if chat == "codex" {
		return messages.text("triage.state.waiting-approval")
	}
	return messages.text("triage.state.waiting")
}

// isTriageHook reconhece a chamada feita pelo chat, atendida antes de qualquer validação do CLI: um
// status 2 faria o Claude Code bloquear a mensagem do usuário.
func isTriageHook(args []string) bool {
	return len(args) >= 2 && args[0] == "triage" && args[1] == "hook"
}

func runTriageHook(args []string, stdin io.Reader, stdout io.Writer, home string) (status int) {
	defer func() {
		if recover() != nil {
			status = 0
		}
	}()
	// O chat envia a mensagem do usuário por stdin. Ela é descartada sem ser lida.
	if stdin != nil {
		drained := make(chan struct{})
		go func() { _, _ = io.Copy(io.Discard, stdin); close(drained) }()
		defer func() {
			select {
			case <-drained:
			case <-time.After(200 * time.Millisecond):
			}
		}()
	}
	if nestedDelegation() || home == "" {
		return 0
	}
	text, err := triageText(home)
	if errors.Is(err, errNoWorkspace) {
		return 0
	}
	if err != nil {
		code := "unknown"
		var failure delegation.Failure
		if errors.As(err, &failure) {
			code = failure.Code
		}
		fmt.Fprintf(stdout, "Cerne triage is not working here (%s). Answer normally and mention once that `cerne triage status` shows the cause.\n", code)
		return 0
	}
	if text == "" {
		return 0
	}
	fmt.Fprint(stdout, text)
	if len(args) == 2 && args[0] == "--runtime" && slices.Contains(chathook.Chats, args[1]) {
		_ = privatefile.Write(triageSeenPath(home, args[1]), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"))
	}
	return 0
}

func triageText(home string) (string, error) {
	root := optionalWorkspaceRoot()
	if root == "" {
		return "", errNoWorkspace
	}
	settings, err := delegation.LoadSettings(home)
	if err != nil {
		return "", err
	}
	if !settings.TriageEnabled(root) {
		return "", nil
	}
	found, err := currentDelegationWorkspace()
	if err != nil {
		return "", err
	}
	definitions, err := delegation.Builtin()
	if err != nil {
		return "", err
	}
	return delegation.Rules(found.Name, definitions), nil
}

func triageSeenPath(home, chat string) string {
	return filepath.Join(home, ".cerne", "triage-seen-"+chat)
}

// installedExecutable devolve o cerne do PATH, que o chat usará para delegar. Ele precisa ser este
// mesmo programa: outra versão poderia não ter os comandos que as regras citam.
func installedExecutable() (string, error) {
	found, err := exec.LookPath("cerne")
	if err != nil {
		return "", delegation.Failure{Code: "cerne-not-on-path"}
	}
	if found, err = filepath.Abs(found); err != nil {
		return "", delegation.Failure{Code: "cerne-not-on-path", Err: err}
	}
	current, err := os.Executable()
	if err != nil {
		return "", delegation.Failure{Code: "cerne-not-on-path", Err: err}
	}
	foundInfo, foundErr := os.Stat(found)
	currentInfo, currentErr := os.Stat(current)
	if foundErr != nil || currentErr != nil || !os.SameFile(foundInfo, currentInfo) {
		return "", delegation.Failure{Code: "cerne-not-on-path", Path: found}
	}
	return found, nil
}

func renderChatFailure(stderr io.Writer, messages localizer, err error) int {
	code := "chat-config-write-failed"
	for kind, value := range map[error]string{
		chathook.ErrUnsafe: "chat-config-unsafe", chathook.ErrInvalid: "chat-config-invalid",
		chathook.ErrModified: "chat-config-modified", chathook.ErrCommand: "cerne-path-unsupported",
	} {
		if errors.Is(err, kind) {
			code = value
		}
	}
	failure := delegation.Failure{Code: code}
	var chat chathook.Error
	if errors.As(err, &chat) {
		failure.Path = chat.Path
	}
	return renderDelegationFailure(stderr, messages, failure)
}
