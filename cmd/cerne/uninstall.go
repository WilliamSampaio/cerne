package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/chathook"
	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/prompt"
	"github.com/WilliamSampaio/cerne-cli/internal/skillinstall"
)

// uninstallPlan is everything the command would do. Building it only reads local state.
type uninstallPlan struct {
	chats                    []string
	skills, unsure, changed  []skillinstall.Installed
	folder                   string
	entries, own, unknown    []string
	agentFolder              string
	agentSessions            int
	binary, manual, otherCLI string
}

func runUninstall(args []string, stdout, stderr io.Writer, messages localizer, home string) int {
	pt := string(messages.language) == "pt-BR"
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, setupText(pt, uninstallHelpEN, uninstallHelpPT))
		return 0
	}
	if len(args) > 1 || len(args) == 1 && args[0] != "--dry-run" && args[0] != "--yes" {
		fmt.Fprint(stderr, setupText(pt, "error: invalid argument\nusage: cerne uninstall [--dry-run|--yes]\n", "erro: argumento inválido\nuso: cerne uninstall [--dry-run|--yes]\n"))
		return 2
	}
	dryRun, yes := slices.Contains(args, "--dry-run"), slices.Contains(args, "--yes")
	if nestedDelegation() {
		fmt.Fprint(stderr, setupText(pt, "error: a delegated stage cannot uninstall Cerne\ncorrection: run cerne uninstall yourself in a terminal\n", "erro: um passo delegado não pode desinstalar o Cerne\ncorreção: execute cerne uninstall você mesmo em um terminal\n"))
		return 1
	}
	interactive := setupInputIsTerminal() && setupIsTerminal(stdout)
	if !dryRun && !yes && !interactive {
		fmt.Fprint(stderr, setupText(pt, "error: cerne uninstall needs a terminal to confirm\ncorrection: review the list with cerne uninstall --dry-run and then use --yes\n", "erro: cerne uninstall precisa de um terminal para confirmar\ncorreção: confira a lista com cerne uninstall --dry-run e depois use --yes\n"))
		return 1
	}
	plan, status := planUninstall(stderr, messages, home)
	if status != 0 {
		return status
	}
	fmt.Fprintln(stdout, heading(stdout, setupText(pt, "Uninstall Cerne", "Desinstalar o Cerne"), version))
	renderUninstall(stdout, plan, pt)
	if dryRun {
		setupUnchanged(stdout, pt)
		return 0
	}
	if !yes {
		ask := func(question string) bool {
			accepted, err := prompt.New(setupInput(), stdout, true).Confirm(question)
			return err == nil && accepted
		}
		fmt.Fprintln(stdout)
		removeUnsure, removeOwn := false, false
		if len(plan.unsure) > 0 {
			removeUnsure = ask(setupText(pt, "Also remove the skills from another version? [y/N]", "Remover também as skills de outra versão? [s/N]"))
		}
		if len(plan.own) > 0 {
			removeOwn = ask(setupText(pt, "Also delete your own flows and roles? [y/N]", "Apagar também seus próprios fluxos e papéis? [s/N]"))
		}
		if !ask(setupText(pt, "Uninstall Cerne? [y/N]", "Desinstalar o Cerne? [s/N]")) {
			setupUnchanged(stdout, pt)
			return 0
		}
		if removeUnsure {
			plan.skills, plan.unsure = append(plan.skills, plan.unsure...), nil
		}
		if removeOwn {
			plan.entries, plan.own = append(plan.entries, plan.own...), nil
		}
	}
	fmt.Fprintln(stdout)
	return applyUninstall(plan, stdout, stderr, messages, home)
}

func planUninstall(stderr io.Writer, messages localizer, home string) (uninstallPlan, int) {
	var plan uninstallPlan
	if !filepath.IsAbs(home) {
		return plan, renderDelegationFailure(stderr, messages, delegation.Failure{Code: "settings-unsafe", Path: home})
	}
	settings, err := delegation.LoadSettings(home)
	if err != nil {
		return plan, renderDelegationFailure(stderr, messages, err)
	}
	for _, chat := range chathook.Chats {
		added, installed := settings.Installations[chat]
		changes, err := chathook.Uninstall(chat, installedDirectory(added, chat, home), chathook.Added{Command: added.Command, Permissions: added.Permissions})
		if err != nil {
			return plan, renderChatFailure(stderr, messages, err)
		}
		if installed || len(changes.Files) > 0 {
			plan.chats = append(plan.chats, chat)
		}
	}
	for _, item := range skillinstall.MachineInstalled(home) {
		switch item.State {
		case skillinstall.InstalledIntact:
			plan.skills = append(plan.skills, item)
		case skillinstall.InstalledOther:
			plan.unsure = append(plan.unsure, item)
		default:
			plan.changed = append(plan.changed, item)
		}
	}
	folder := filepath.Join(home, ".cerne")
	if info, err := os.Lstat(folder); err == nil {
		entries, err := os.ReadDir(folder)
		if !info.IsDir() || err != nil {
			return plan, renderDelegationFailure(stderr, messages, delegation.Failure{Code: "settings-unsafe", Path: folder, Err: err})
		}
		plan.folder = folder
		for _, entry := range entries {
			name, path := entry.Name(), filepath.Join(folder, entry.Name())
			switch {
			case name == "agents" || name == "pipelines":
				if content, err := os.ReadDir(path); err == nil && entry.IsDir() && len(content) == 0 {
					plan.entries = append(plan.entries, path)
				} else {
					plan.own = append(plan.own, path)
				}
			case name == "audit" || name == "locks" || name == "config.json" || name == "delegation.json" ||
				strings.HasPrefix(name, "triage-seen-") || strings.HasPrefix(name, ".cerne-") && strings.HasSuffix(name, ".tmp"):
				plan.entries = append(plan.entries, path)
			case name == "agent" && entry.IsDir():
				if err := planAgentFolder(&plan, path); err != nil {
					return plan, renderDelegationFailure(stderr, messages, delegation.Failure{Code: "settings-unsafe", Path: path, Err: err})
				}
			default:
				plan.unknown = append(plan.unknown, path)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return plan, renderDelegationFailure(stderr, messages, delegation.Failure{Code: "settings-unsafe", Path: folder, Err: err})
	}
	plan.binary, plan.manual, plan.otherCLI = uninstallBinary(runtime.GOOS)
	return plan, 0
}

// planAgentFolder removes what the agent keeps for itself and keeps the person's roles, teams, flows and bindings.
func planAgentFolder(plan *uninstallPlan, folder string) error {
	listed, err := session.List(filepath.Join(folder, "sessions"))
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	plan.agentFolder, plan.agentSessions = folder, len(listed)
	for _, entry := range entries {
		name, path := entry.Name(), filepath.Join(folder, entry.Name())
		switch {
		case name == "roles" || name == "teams" || name == "flows":
			if content, err := os.ReadDir(path); err == nil && entry.IsDir() && len(content) == 0 {
				plan.entries = append(plan.entries, path)
			} else {
				plan.own = append(plan.own, path)
			}
		case name == "bindings.json":
			plan.own = append(plan.own, path)
		default:
			plan.entries = append(plan.entries, path)
		}
	}
	return nil
}

var uninstallExecutable = os.Executable

// uninstallBinary finds the running program. A link in PATH means another tool installed it, and
// Windows does not let a running program delete itself: both are left for the person.
func uninstallBinary(system string) (binary, manual, other string) {
	executable, err := uninstallExecutable()
	if err != nil {
		return "", "", ""
	}
	current, err := os.Lstat(executable)
	if err != nil {
		return "", "", ""
	}
	if !current.Mode().IsRegular() {
		return "", executable, ""
	}
	if found, err := exec.LookPath("cerne"); err == nil {
		if found, err = filepath.Abs(found); err == nil {
			link, linkErr := os.Lstat(found)
			target, targetErr := os.Stat(found)
			switch {
			case linkErr != nil || targetErr != nil:
			case !os.SameFile(target, current):
				other = found
			case link.Mode()&os.ModeSymlink != 0:
				return "", found, ""
			}
		}
	}
	if system == "windows" {
		return "", executable, other
	}
	return executable, "", other
}

func renderUninstall(out io.Writer, plan uninstallPlan, pt bool) {
	section := func(title, icon string, lines []string) {
		if len(lines) == 0 {
			return
		}
		fmt.Fprintln(out)
		fmt.Fprintln(out, sectionTitle(out, title))
		for _, line := range lines {
			fmt.Fprintln(out, "  "+mark(out, icon)+" "+line)
		}
	}
	var remove, keep []string
	for _, chat := range plan.chats {
		remove = append(remove, fmt.Sprintf(setupText(pt, "%s: Cerne hook and permissions", "%s: hook e permissões do Cerne"), agentName(chat)))
	}
	for _, item := range plan.skills {
		remove = append(remove, item.Path)
	}
	remove = append(remove, plan.entries...)
	if plan.agentSessions > 0 {
		remove = append(remove, fmt.Sprintf(setupText(pt, "Agent sessions: %d", "Sessões do agente: %d"), plan.agentSessions))
	}
	if plan.binary != "" {
		remove = append(remove, plan.binary)
	}
	for _, item := range plan.unsure {
		keep = append(keep, item.Path+setupText(pt, "  (from another version; changes cannot be checked)", "  (de outra versão; não dá para conferir se mudou)"))
	}
	for _, item := range plan.changed {
		keep = append(keep, item.Path+setupText(pt, "  (you changed it)", "  (alterada por você)"))
	}
	for _, path := range plan.own {
		keep = append(keep, path+setupText(pt, "  (your own flows and roles)", "  (seus próprios fluxos e papéis)"))
	}
	for _, path := range plan.unknown {
		keep = append(keep, path+setupText(pt, "  (not created by Cerne)", "  (não foi criado pelo Cerne)"))
	}
	if plan.otherCLI != "" {
		keep = append(keep, plan.otherCLI+setupText(pt, "  (another copy of cerne)", "  (outra cópia do cerne)"))
	}
	keep = append(keep, setupText(pt, "Projects: knowledge, code, and workspace skills", "Projetos: knowledge, código e skills dos workspaces"))
	section(setupText(pt, "Will be removed", "Será removido"), "✗", remove)
	section(setupText(pt, "Will be kept", "Será mantido"), "✓", keep)
	if plan.manual != "" {
		section(setupText(pt, "Left for you to remove", "Fica para você remover"), "!", []string{plan.manual})
	}
}

// applyUninstall stops at the first failure, always before the program, so it can be run again.
func applyUninstall(plan uninstallPlan, stdout, stderr io.Writer, messages localizer, home string) int {
	pt := string(messages.language) == "pt-BR"
	failed := func(path string, err error) int {
		fmt.Fprintf(stderr, setupText(pt, "error: could not remove %s: %v\ncorrection: fix the cause and run cerne uninstall again\n", "erro: não foi possível remover %s: %v\ncorreção: resolva a causa e execute cerne uninstall novamente\n"), path, err)
		return 1
	}
	for _, chat := range plan.chats {
		var ignored bytes.Buffer
		if status := runTriageUninstall(chat, &ignored, stderr, messages, home); status != 0 {
			return status
		}
		setupLine(stdout, "✓", fmt.Sprintf(setupText(pt, "%s disconnected", "%s desconectado"), agentName(chat)))
	}
	for _, item := range plan.skills {
		if err := skillinstall.RemoveInstalled(item); err != nil {
			return failed(item.Path, err)
		}
	}
	if len(plan.skills) > 0 {
		setupLine(stdout, "✓", fmt.Sprintf(setupText(pt, "Skills removed: %d", "Skills removidas: %d"), len(plan.skills)))
	}
	if plan.folder != "" {
		if plan.agentFolder != "" {
			store := openai.NewStore(home)
			credentials, err := store.List()
			if err != nil {
				// An unreadable credential must not block removal, which deletes it anyway.
				fmt.Fprintln(stderr, "warning: agent token revocation was not confirmed")
			}
			if len(credentials) > 0 {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				discovery, discoverErr := agentDiscover(ctx, "https://auth.openai.com", nil)
				for _, credential := range credentials {
					if discoverErr == nil {
						if err := store.Logout(ctx, openai.OAuthConfig{Discovery: discovery, ClientID: credential.ClientID}, credential.ClientID); err != nil {
							fmt.Fprintln(stderr, "warning: agent token revocation was not confirmed")
						}
					} else {
						fmt.Fprintln(stderr, "warning: agent token revocation was not confirmed")
					}
				}
				cancel()
			}
		}
		// Disconnecting the chats may have created the settings and lock files.
		for _, name := range []string{"delegation.json", "locks"} {
			if path := filepath.Join(plan.folder, name); !slices.Contains(plan.entries, path) {
				plan.entries = append(plan.entries, path)
			}
		}
		for _, path := range plan.entries {
			if err := os.RemoveAll(path); err != nil {
				return failed(path, err)
			}
		}
		if plan.agentFolder != "" {
			_ = os.Remove(plan.agentFolder) // Only succeeds once nothing of the person's is left in it.
		}
		if len(plan.own)+len(plan.unknown) == 0 {
			if err := os.Remove(plan.folder); err != nil && !errors.Is(err, os.ErrNotExist) {
				return failed(plan.folder, err)
			}
		}
		setupLine(stdout, "✓", setupText(pt, "Settings and history removed", "Configuração e histórico removidos"))
	}
	if plan.binary != "" {
		if err := os.Remove(plan.binary); err != nil {
			return failed(plan.binary, err)
		}
		setupLine(stdout, "✓", setupText(pt, "Program removed", "Programa removido"))
	}
	if plan.manual != "" {
		fmt.Fprintln(stdout)
		setupLine(stdout, "!", setupText(pt, "To finish, remove the program the way you installed it, or delete:", "Para concluir, remova o programa como você o instalou ou apague:"))
		fmt.Fprintln(stdout, "  "+plan.manual)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, setupText(pt,
		"If you added shell completion to your shell profile, remove it there.\nYour projects were not changed. Thank you for using Cerne!",
		"Se você acrescentou o autocompletar ao perfil do shell, remova-o de lá.\nSeus projetos não foram alterados. Obrigado por usar o Cerne!"))
	return 0
}

const uninstallHelpEN = `Uninstalls Cerne from this computer.

Usage:
  cerne uninstall
  cerne uninstall --dry-run
  cerne uninstall --yes
  cerne uninstall --help

Shows what will be removed and kept, and asks before changing anything: the Cerne hook
and permissions in the chats, the skills installed for all projects, ~/.cerne, and
the program itself, in this order. Projects are never changed.

--dry-run only shows the list. --yes does not ask, and keeps your own flows and roles
and the skills that cannot be checked. Skills you changed are always kept.
Agent connections are revoked when possible; agent sessions and credentials are removed.
On Windows, the program is left for you to delete.

Refusal exits with status 0. Failures exit with status 1 and keep the program, so you
can run it again. Invalid arguments exit with status 2.
`

const uninstallHelpPT = `Desinstala o Cerne deste computador.

Uso:
  cerne uninstall
  cerne uninstall --dry-run
  cerne uninstall --yes
  cerne uninstall --help

Mostra o que será removido e mantido e pergunta antes de mudar qualquer coisa: o hook e
as permissões do Cerne nos chats, as skills instaladas para todos os projetos, ~/.cerne
e o próprio programa, nesta ordem. Os projetos nunca são alterados.

--dry-run só mostra a lista. --yes não pergunta e mantém seus próprios fluxos e papéis
e as skills que não podem ser conferidas. Skills alteradas por você são sempre mantidas.
As conexões do agente são revogadas quando possível; sessões e credenciais são removidas.
No Windows, o programa fica para você apagar.

Recusar termina com status 0. Falhas terminam com status 1 e mantêm o programa, para você
poder repetir. Argumentos inválidos terminam com status 2.
`
