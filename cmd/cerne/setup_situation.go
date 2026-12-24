package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/WilliamSampaio/cerne-cli/internal/chathook"
	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/skillinstall"
	"github.com/WilliamSampaio/cerne-cli/internal/workflowexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

// setupSituation reads local state only. The lookup argument makes tool detection testable.
type setupSituation struct {
	Root, Home           string
	Manifest             []byte
	Context              workspace.ContextReport
	Settings             delegation.Settings
	Tools                map[string]bool
	Triage               map[string]bool
	Machine, Local       map[string]map[string]skillinstall.SkillState
	Pending, ManifestOld bool
	// Origins são os repositórios com origem ausente ou divergente no manifesto.
	Origins []workspace.OriginWarning
}

func readSetupSituation(current, home string, lookup func(string) (string, error)) (setupSituation, error) {
	state := setupSituation{Home: home, Tools: map[string]bool{}, Triage: map[string]bool{}, Machine: map[string]map[string]skillinstall.SkillState{}, Local: map[string]map[string]skillinstall.SkillState{}}
	if root, ok := workspace.FindRoot(current); ok {
		state.Root = root
		state.Context = workspace.Context(current, workflowexec.Resolve)
		if state.Context.Workspace != nil && state.Context.Workspace.Name == "" {
			state.Context.Workspace.Name = filepath.Base(root)
		}
		state.Manifest, _ = os.ReadFile(filepath.Join(state.Root, "knowledge", "cerne.json"))
		read, validate := originReaders()
		state.Origins = workspace.OriginWarnings(root, read, validate)
		state.Pending = state.Pending || len(state.Origins) > 0
	} else {
		state.Context = workspace.ContextReport{Problems: []workspace.ContextProblem{{Code: "workspace-not-found", Severity: "error", Component: "workspace"}}}
	}
	for _, problem := range state.Context.Problems {
		if problem.Code == "manifest-outdated" {
			state.ManifestOld, state.Pending = true, true
		}
	}
	settings, err := delegation.LoadSettings(home)
	if err != nil {
		return state, err
	}
	state.Settings = settings
	for name, executable := range map[string]string{"codex": "codex", "claude": "claude", "antigravity": "agy", "speckit": "specify", "openspec": "openspec", "cerne": "cerne"} {
		_, err := lookup(executable)
		state.Tools[name] = err == nil
	}
	for _, chat := range []string{"claude", "codex", "antigravity"} {
		installation, installed := state.Settings.Installations[chat]
		if installed && chat != "antigravity" {
			directory := installation.Directory
			if directory == "" {
				directory = chathook.Directory(chat, home, os.LookupEnv)
			}
			if executable, err := lookup("cerne"); err == nil {
				if plan, err := chathook.Install(chat, directory, executable, chathook.Added{Command: installation.Command, Permissions: installation.Permissions}); err == nil && len(plan.Files) == 0 {
					state.Triage[chat] = true
				}
			}
		}
		state.Machine[chat], state.Local[chat] = map[string]skillinstall.SkillState{}, map[string]skillinstall.SkillState{}
		for _, skill := range skillinstall.SupportedSkills(chat) {
			if !slices.Contains(officialSkills, skill) {
				continue
			}
			machine, err := skillinstall.InspectAt(home, "", chat, skill)
			if err != nil {
				return state, err
			}
			state.Machine[chat][skill] = machine
			if state.Root != "" {
				local, err := skillinstall.InspectAt(home, state.Root, chat, skill)
				if err != nil {
					return state, err
				}
				state.Local[chat][skill] = local
			}
		}
	}
	if state.Root != "" {
		if state.Context.Workflow != nil && state.Context.Workflow.State == workspace.ContextWorkflowPending && state.Tools[state.Context.Workflow.Provider] {
			state.Pending = true
		}
		if state.Settings.TriageEnabled(state.Root) {
			active := false
			for _, chat := range chathook.Chats {
				if !state.Triage[chat] {
					continue
				}
				active = true
				for _, skill := range officialSkills {
					state.Pending = state.Pending || state.skill(chat, skill) == skillinstall.SkillOutdated
				}
			}
			state.Pending = state.Pending || !active
		}
	}
	return state, nil
}

var setupLookPath = exec.LookPath

var officialSkills = []string{skillinstall.SkillName}

// skill is the state of the copy the chat loads: the machine one, when it exists.
func (state setupSituation) skill(chat, skill string) skillinstall.SkillState {
	if machine := state.Machine[chat][skill]; machine != "" && machine != skillinstall.SkillAbsent {
		return machine
	}
	if local := state.Local[chat][skill]; local != "" {
		return local
	}
	return skillinstall.SkillAbsent
}

func (state setupSituation) skillsMissing(chat string) bool {
	for _, skill := range officialSkills {
		if state.skill(chat, skill) != skillinstall.SkillAbsent {
			return false
		}
	}
	return true
}

func (state setupSituation) activeChats() []string {
	var chats []string
	for _, chat := range chathook.Chats {
		if state.Triage[chat] {
			chats = append(chats, chat)
		}
	}
	return chats
}

// activeChat is the chat to open: the first connected one, preferring those installed.
func (state setupSituation) activeChat() string {
	chats := state.activeChats()
	for _, chat := range chats {
		if state.Tools[chat] {
			return chat
		}
	}
	if len(chats) > 0 {
		return chats[0]
	}
	return ""
}

// complete reports that the assistant has nothing to propose or ask.
func (state setupSituation) complete() bool {
	if state.Pending || state.Context.Workflow == nil || !state.Context.Workflow.Declared {
		return false
	}
	chats := state.activeChats()
	for _, chat := range chats {
		if state.skillsMissing(chat) {
			return false
		}
	}
	return len(chats) > 0 || !state.Settings.TriageEnabled(state.Root)
}

func (state setupSituation) name() string {
	if state.Context.Workspace == nil {
		return ""
	}
	return state.Context.Workspace.Name
}
