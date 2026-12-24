package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/localization"
	"github.com/WilliamSampaio/cerne-cli/internal/skillinstall"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

func TestSetupRefusesWithoutTerminalAndInvalidArguments(t *testing.T) {
	home := t.TempDir()
	var out, diagnostic bytes.Buffer
	if code := runSetup(nil, &out, &diagnostic, localizer{language: localization.Default}, home); code != 1 || !strings.Contains(diagnostic.String(), "cerne init") || out.Len() != 0 {
		t.Fatalf("nonterminal: %d %q %q", code, out.String(), diagnostic.String())
	}
	diagnostic.Reset()
	if code := runSetup([]string{"extra"}, &out, &diagnostic, localizer{language: localization.Default}, home); code != 2 {
		t.Fatalf("invalid argument: %d", code)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("home changed: %v %v", entries, err)
	}
}

func TestSetupHelpAndNonterminalMessageInBothLanguages(t *testing.T) {
	for _, test := range []struct {
		language      localization.Language
		help, refusal string
	}{
		{localization.Default, "Usage:", "needs a terminal"},
		{localization.PortugueseBrazil, "Uso:", "precisa de um terminal"},
	} {
		messages := localizer{language: test.language}
		var out, diagnostic bytes.Buffer
		if code := runSetup([]string{"--help"}, &out, &diagnostic, messages, t.TempDir()); code != 0 || !strings.Contains(out.String(), test.help) || diagnostic.Len() != 0 {
			t.Fatalf("help: %d %q %q", code, out.String(), diagnostic.String())
		}
		out.Reset()
		diagnostic.Reset()
		if code := runSetup(nil, &out, &diagnostic, messages, t.TempDir()); code != 1 || !strings.Contains(diagnostic.String(), test.refusal) {
			t.Fatalf("refusal: %d %q", code, diagnostic.String())
		}
	}
}

func TestSetupNewRepositoryRefusalAndAcceptance(t *testing.T) {
	base := canonicalCLIPath(t, t.TempDir())
	repo := filepath.Join(base, "app")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("git", "-C", repo, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, output)
	}
	home := filepath.Join(base, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	beforeRepo := snapshotTree(t, repo)
	previousDirectory, previousLookup, previousInput, previousInputTerminal, previousOutputTerminal := currentDirectory, setupLookPath, setupInput, setupInputIsTerminal, setupIsTerminal
	defer func() {
		currentDirectory, setupLookPath, setupInput, setupInputIsTerminal, setupIsTerminal = previousDirectory, previousLookup, previousInput, previousInputTerminal, previousOutputTerminal
	}()
	currentDirectory = func() (string, error) { return repo, nil }
	setupLookPath = func(string) (string, error) { return "", errors.New("missing") }
	setupInputIsTerminal = func() bool { return true }
	setupIsTerminal = func(io.Writer) bool { return true }
	for _, answer := range []struct {
		response      string
		wantWorkspace bool
	}{{"\n\n\n\n", false}, {"\n\n\n", false}, {"\n\n\n\x1b", false}, {"\n\n\n\x03", false}, {"\n\n\ny\n", true}} {
		beforeAttempt := snapshotTree(t, base)
		reader := strings.NewReader(answer.response)
		setupInput = func() io.Reader { return reader }
		var out, diagnostic bytes.Buffer
		code := runSetup([]string{"--plain"}, &out, &diagnostic, localizer{language: localization.Default}, home)
		if code != 0 {
			t.Fatalf("setup: %d %q %q", code, out.String(), diagnostic.String())
		}
		root := filepath.Join(base, "app-workspace")
		_, err := os.Lstat(root)
		if (err == nil) != answer.wantWorkspace {
			t.Fatalf("workspace = %v, want %v; %s", err, answer.wantWorkspace, out.String())
		}
		if !answer.wantWorkspace && !strings.Contains(out.String(), "Nothing changed") {
			t.Fatal(out.String())
		}
		if !answer.wantWorkspace && !reflect.DeepEqual(beforeAttempt, snapshotTree(t, base)) {
			t.Fatal("refusal changed files")
		}
		if answer.wantWorkspace {
			if found, ok := workspace.FindRoot(root); !ok || found != root {
				t.Fatalf("workspace not initialized: %q %v", found, ok)
			}
			if !strings.Contains(out.String(), "cerne init app-workspace") {
				t.Fatal(out.String())
			}
			if after := snapshotTree(t, repo); !reflect.DeepEqual(beforeRepo, after) {
				t.Fatal("source repository changed")
			}
			before := snapshotTree(t, base)
			currentDirectory = func() (string, error) { return root, nil }
			reader = strings.NewReader("\n")
			var again, againDiagnostic bytes.Buffer
			if code := runSetup([]string{"--plain"}, &again, &againDiagnostic, localizer{language: localization.Default}, home); code != 0 || againDiagnostic.Len() != 0 {
				t.Fatalf("second setup: %d %q %q", code, again.String(), againDiagnostic.String())
			}
			if after := snapshotTree(t, base); !reflect.DeepEqual(before, after) {
				t.Fatal("second setup changed files")
			}
		}
	}
}

func TestSetupSituationIsReadOnlyAndPendingHonorsTriageOff(t *testing.T) {
	base := canonicalCLIPath(t, t.TempDir())
	root := initWorkspaceWithCLI(t, buildCLI(t), base, "example")
	home := filepath.Join(base, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	before := snapshotTree(t, base)
	state, err := readSetupSituation(root, home, func(string) (string, error) { return "", errors.New("missing") })
	if err != nil || state.Root != root || !state.Pending {
		t.Fatalf("situation = %+v, %v", state, err)
	}
	if after := snapshotTree(t, base); !reflect.DeepEqual(before, after) {
		t.Fatal("inspection changed files")
	}
	settings := delegation.Settings{Version: 1, Workspaces: map[string]delegation.WorkspaceSettings{root: {Triage: ptrFalse()}}}
	data, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(home, ".cerne"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(delegation.SettingsPath(home), data, 0o600); err != nil {
		t.Fatal(err)
	}
	state, err = readSetupSituation(root, home, func(string) (string, error) { return "", errors.New("missing") })
	if err != nil || state.Pending {
		t.Fatalf("triage off situation = %+v, %v", state, err)
	}
}

func TestSetupDoesNotTreatUnrelatedKnowledgeDirectoryAsWorkspace(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "knowledge"), 0o755); err != nil {
		t.Fatal(err)
	}
	state, err := readSetupSituation(root, t.TempDir(), func(string) (string, error) { return "", errors.New("missing") })
	if err != nil || state.Root != "" {
		t.Fatalf("situation = %+v, %v", state, err)
	}
}

func ptrFalse() *bool { value := false; return &value }

func TestSetupRefusesChangedManifestBeforeExecution(t *testing.T) {
	root := initWorkspaceWithCLI(t, buildCLI(t), t.TempDir(), "example")
	manifest := filepath.Join(root, "knowledge", "cerne.json")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	plan := setupPlan{root: root, manifest: before, steps: []setupStep{{dir: root, args: []string{"link", filepath.Join(root, "app")}}}}
	if err := os.WriteFile(manifest, append(before, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if code := executeSetupPlan(plan, &output, localizer{language: localization.Default}, t.TempDir(), root, false); code != 1 || !strings.Contains(output.String(), "manifest changed") {
		t.Fatalf("execution = %d %q", code, output.String())
	}
	if data, _ := os.ReadFile(manifest); !bytes.Equal(data, append(before, '\n')) {
		t.Fatal("manifest overwritten")
	}
}

const previousFormatManifest = `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true}]}` + "\n"

func TestSetupOldManifestIsReportedWithoutConversion(t *testing.T) {
	root := initWorkspaceWithCLI(t, buildCLI(t), t.TempDir(), "example")
	manifest := filepath.Join(root, "knowledge", "cerne.json")
	if err := os.WriteFile(manifest, []byte(previousFormatManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	state, err := readSetupSituation(root, t.TempDir(), func(string) (string, error) { return "", errors.New("missing") })
	if err != nil || !state.ManifestOld {
		t.Fatalf("situation = %+v, %v", state, err)
	}
	before := snapshotTree(t, root)
	var out bytes.Buffer
	plan, err := setupQuestions(strings.NewReader("\n\n\n"), &out, true, state, root, false)
	if err != nil || !plan.manifestOutdated || !strings.Contains(out.String(), "knowledge/cerne.json") {
		t.Fatalf("plan = %+v, %v; %s", plan, err, out.String())
	}
	for _, step := range plan.steps {
		if step.args[0] == "workflow" || step.args[0] == "link" {
			t.Fatalf("passo com manifesto antigo: %+v", step)
		}
	}
	if after := snapshotTree(t, root); !reflect.DeepEqual(before, after) {
		t.Fatal("questions changed workspace")
	}
	var next bytes.Buffer
	if !setupPendingNext(&next, plan, true) || !strings.Contains(next.String(), "cerne doctor") {
		t.Fatalf("próximo passo = %q", next.String())
	}
}

func TestSetupContinuesIndependentStepAfterFailure(t *testing.T) {
	root := initWorkspaceWithCLI(t, buildCLI(t), t.TempDir(), "example")
	previous := currentDirectory
	defer func() { currentDirectory = previous }()
	app := filepath.Join(filepath.Dir(root), "app")
	if err := os.Rename(createRestoreGitRepository(t, map[string]string{"README.md": "app\n"}), app); err != nil {
		t.Fatal(err)
	}
	plan := setupPlan{root: root, steps: []setupStep{
		{dir: root, args: []string{"workflow", "setup", "--provider", "invalid"}},
		{dir: root, args: []string{"link", app}},
	}}
	var output bytes.Buffer
	code := executeSetupPlan(plan, &output, localizer{language: localization.Default}, t.TempDir(), root, false)
	if code != 1 || !strings.Contains(output.String(), "✗ Prepare invalid") || !strings.Contains(output.String(), "✓ Record the origin of app") || !strings.Contains(output.String(), "continue from what is missing") {
		t.Fatalf("result = %d %q", code, output.String())
	}
}

func TestSetupPlansLinkForEveryOriginDifference(t *testing.T) {
	binary := buildCLI(t)
	parent := t.TempDir()
	root := initWorkspaceWithCLI(t, binary, parent, "example")
	outside := filepath.Join(parent, "api-code")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, outside, "init", "--quiet")
	if status, _, stderr := executeCLI(t, binary, root, nil, "link", "../api-code", "--as", "api"); status != 0 {
		t.Fatalf("link: %d %q", status, stderr)
	}
	gitOutput(t, outside, "remote", "add", "origin", "https://example.invalid/org/api.git")
	state, err := readSetupSituation(root, t.TempDir(), func(string) (string, error) { return "", errors.New("missing") })
	if err != nil || len(state.Origins) != 1 || state.Origins[0].Name != "api" {
		t.Fatalf("situation = %+v, %v", state.Origins, err)
	}
	before := snapshotTree(t, root)
	var out bytes.Buffer
	plan, err := setupQuestions(strings.NewReader("\n\n\n"), &out, true, state, root, false)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, step := range plan.steps {
		if step.args[0] == "link" {
			found = len(step.args) == 4 && samePath(step.args[1], outside) && step.args[2] == "--as" && step.args[3] == "api"
		}
	}
	if !found || setupStepDescription(plan.steps[len(plan.steps)-1].args, false) != "Record the origin of api" {
		t.Fatalf("plan = %+v\n%s", plan.steps, out.String())
	}
	if !reflect.DeepEqual(before, snapshotTree(t, root)) {
		t.Fatal("o plano alterou o workspace")
	}
}

func TestSetupMissingWorkflowToolAddsNoStep(t *testing.T) {
	root := initWorkspaceWithCLI(t, buildCLI(t), t.TempDir(), "example")
	state, err := readSetupSituation(root, t.TempDir(), func(string) (string, error) { return "", errors.New("missing") })
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "knowledge", "cerne.json")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	plan, err := setupQuestions(strings.NewReader("2\n"), &output, true, state, root, false)
	if err != nil || len(plan.steps) != 0 || plan.workflowMissing != "speckit" || !strings.Contains(output.String(), "specify") || !strings.Contains(output.String(), "github.com/github/spec-kit") {
		t.Fatalf("plan = %+v, error = %v, output = %q", plan, err, output.String())
	}
	if after, _ := os.ReadFile(manifest); !bytes.Equal(before, after) {
		t.Fatal("manifest changed")
	}
}

func TestSetupReadyWorkspaceWithoutWorkflowChangesNothing(t *testing.T) {
	base := canonicalCLIPath(t, t.TempDir())
	root := initWorkspaceWithCLI(t, buildCLI(t), base, "example")
	home := filepath.Join(base, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	environment := replaceEnvironment(skillHomeEnvironment(home), "PATH", filepath.Dir(cliBinary)+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, args := range [][]string{{"triage", "install", "codex"}, {"skill", "install", "codex", "cerne-context"}, {"runtime", "set", "implementer", "codex", "--workspace"}} {
		code, out, diagnostic := executeCLI(t, cliBinary, root, environment, args...)
		if code != 0 {
			t.Fatalf("%v: %d %q %q", args, code, out, diagnostic)
		}
	}
	previousDirectory, previousLookup, previousInput, previousInputTerminal, previousOutputTerminal := currentDirectory, setupLookPath, setupInput, setupInputIsTerminal, setupIsTerminal
	defer func() {
		currentDirectory, setupLookPath, setupInput, setupInputIsTerminal, setupIsTerminal = previousDirectory, previousLookup, previousInput, previousInputTerminal, previousOutputTerminal
	}()
	currentDirectory = func() (string, error) { return root, nil }
	setupLookPath = func(name string) (string, error) {
		switch name {
		case "cerne":
			return cliBinary, nil
		case "codex":
			return fakeAgentBinary, nil
		default:
			return "", errors.New("missing")
		}
	}
	setupInputIsTerminal = func() bool { return true }
	setupIsTerminal = func(io.Writer) bool { return true }
	before := snapshotTree(t, base)
	reader := strings.NewReader("\n")
	setupInput = func() io.Reader { return reader }
	var output, diagnostic bytes.Buffer
	code := runSetup([]string{"--plain"}, &output, &diagnostic, localizer{language: localization.Default}, home)
	if code != 0 || diagnostic.Len() != 0 || !strings.Contains(output.String(), "Everything is ready") {
		t.Fatalf("setup: %d %q %q", code, output.String(), diagnostic.String())
	}
	if after := snapshotTree(t, base); !reflect.DeepEqual(before, after) {
		t.Fatal("ready setup changed files")
	}
}

func TestSetupPlansOutdatedSkillsAtTheirEffectiveDestination(t *testing.T) {
	root, home := canonicalCLIPath(t, t.TempDir()), t.TempDir()
	state := setupSituation{
		Root: root, Home: home,
		Context:  workspace.ContextReport{Workflow: &workspace.WorkflowContext{Declared: true, State: workspace.ContextWorkflowReady}},
		Settings: delegation.Settings{Version: 1, Bindings: map[string]delegation.Binding{"implementer": {Runtime: "codex"}}},
		Tools:    map[string]bool{"cerne": true, "codex": true}, Triage: map[string]bool{"codex": true},
		Machine: map[string]map[string]skillinstall.SkillState{"codex": {skillinstall.SkillName: skillinstall.SkillAbsent}},
		Local:   map[string]map[string]skillinstall.SkillState{"codex": {skillinstall.SkillName: skillinstall.SkillOutdated}},
	}
	var output bytes.Buffer
	plan, err := setupQuestions(strings.NewReader(""), &output, true, state, root, false)
	if err != nil || len(plan.steps) != 1 || strings.Join(plan.steps[0].args, " ") != "skill install codex cerne-context" {
		t.Fatalf("local: %+v %v %q", plan.steps, err, output.String())
	}
	state.Machine["codex"][skillinstall.SkillName] = skillinstall.SkillOutdated
	output.Reset()
	plan, err = setupQuestions(strings.NewReader(""), &output, true, state, root, false)
	if err != nil || len(plan.steps) == 0 || strings.Join(plan.steps[0].args, " ") != "skill install codex cerne-context --global" {
		t.Fatalf("machine: %+v %v %q", plan.steps, err, output.String())
	}
	for _, step := range plan.steps {
		if strings.Join(step.args, " ") == "skill install codex cerne-context" {
			t.Fatal("local outdated copy cannot be updated while machine copy takes priority")
		}
	}
}

func TestSetupDoesNotOfferBlockedImplementer(t *testing.T) {
	root, home := canonicalCLIPath(t, t.TempDir()), t.TempDir()
	state := setupSituation{
		Root: root, Home: home,
		Context:  workspace.ContextReport{Workflow: &workspace.WorkflowContext{Declared: true, State: workspace.ContextWorkflowReady}},
		Settings: delegation.Settings{Version: 1, Workspaces: map[string]delegation.WorkspaceSettings{root: {Blocked: []string{"claude"}}}},
		Tools:    map[string]bool{"cerne": true, "codex": true}, Triage: map[string]bool{"codex": true},
		Machine: map[string]map[string]skillinstall.SkillState{"codex": {skillinstall.SkillName: skillinstall.SkillCurrent}},
		Local:   map[string]map[string]skillinstall.SkillState{"codex": {}},
	}
	previous := setupRuntimeAvailable
	defer func() { setupRuntimeAvailable = previous }()
	setupRuntimeAvailable = func(string, []string) bool { return true }
	var output bytes.Buffer
	plan, err := setupQuestions(strings.NewReader("\n"), &output, true, state, root, false)
	if err != nil || len(plan.steps) != 0 || strings.Contains(output.String(), "Claude Code") || !strings.Contains(output.String(), "Antigravity") {
		t.Fatalf("plan = %+v, %v, %q", plan.steps, err, output.String())
	}
}

func TestSetupAdoptsInstalledWorkflowWithoutChangingExistingSpecs(t *testing.T) {
	root := initWorkspaceWithCLI(t, buildCLI(t), t.TempDir(), "example")
	tools := buildWorkflowTools(t, "speckit", false)
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := t.TempDir()
	document := filepath.Join(root, "knowledge", "specs", "existing.md")
	if err := os.WriteFile(document, []byte("keep this\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	state, err := readSetupSituation(root, home, setupLookPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, chat := range []string{"codex", "claude"} {
		state.Tools[chat] = false
	}
	var output bytes.Buffer
	plan, err := setupQuestions(strings.NewReader("2\n"), &output, true, state, root, false)
	if err != nil || len(plan.steps) != 1 || strings.Join(plan.steps[0].args, " ") != "workflow setup --provider speckit" {
		t.Fatalf("plan = %+v, %v, %q", plan.steps, err, output.String())
	}
	previous := currentDirectory
	defer func() { currentDirectory = previous }()
	output.Reset()
	if code := executeSetupPlan(plan, &output, localizer{language: localization.Default}, home, root, false); code != 0 {
		t.Fatalf("execution = %d %q", code, output.String())
	}
	if data, _ := os.ReadFile(document); string(data) != "keep this\n" {
		t.Fatalf("document changed: %q", data)
	}
	manifest, err := os.ReadFile(filepath.Join(root, "knowledge", "cerne.json"))
	if err != nil || !strings.Contains(string(manifest), `"provider": "speckit"`) {
		t.Fatalf("manifest = %s, %v", manifest, err)
	}
}

func TestSetupResumesFailedWorkflowWithoutRepeatingCompletedWork(t *testing.T) {
	root := initWorkspaceWithCLI(t, buildCLI(t), t.TempDir(), "example")
	tools := buildWorkflowTools(t, "speckit", true)
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := t.TempDir()
	previous := currentDirectory
	defer func() { currentDirectory = previous }()
	for attempt := 0; attempt < 2; attempt++ {
		state, err := readSetupSituation(root, home, setupLookPath)
		if err != nil {
			t.Fatal(err)
		}
		for _, chat := range []string{"codex", "claude"} {
			state.Tools[chat] = false
		}
		var output bytes.Buffer
		plan, err := setupQuestions(strings.NewReader("2\n"), &output, true, state, root, false)
		if err != nil || len(plan.steps) != 1 {
			t.Fatalf("plan = %+v, %v", plan.steps, err)
		}
		output.Reset()
		code := executeSetupPlan(plan, &output, localizer{language: localization.Default}, home, root, false)
		if attempt == 0 {
			if code != 1 || !strings.Contains(output.String(), "continue from what is missing") {
				t.Fatalf("failed attempt = %d %q", code, output.String())
			}
			if err := os.Remove(filepath.Join(tools, "fail")); err != nil {
				t.Fatal(err)
			}
		} else if code != 0 {
			t.Fatalf("resume = %d %q", code, output.String())
		}
	}
	state, err := readSetupSituation(root, home, setupLookPath)
	if err != nil || state.Context.Workflow == nil || state.Context.Workflow.State != workspace.ContextWorkflowReady {
		t.Fatalf("final situation = %+v, %v", state.Context.Workflow, err)
	}
}

func TestSetupNewWorkspaceUsesInitWorkflowOption(t *testing.T) {
	current, home := t.TempDir(), t.TempDir()
	state := setupSituation{Home: home, Tools: map[string]bool{"speckit": true}, Triage: map[string]bool{}, Machine: map[string]map[string]skillinstall.SkillState{}, Local: map[string]map[string]skillinstall.SkillState{}}
	var output bytes.Buffer
	plan, err := setupQuestions(strings.NewReader("4\n\n2\n"), &output, true, state, current, false)
	if err != nil || len(plan.steps) != 1 || strings.Join(plan.steps[0].args, " ") != "init project-workspace --workflow speckit" {
		t.Fatalf("plan = %+v, %v, %q", plan.steps, err, output.String())
	}
}

func TestSetupSuggestsNextFreeWorkspaceDestination(t *testing.T) {
	base := canonicalCLIPath(t, t.TempDir())
	repo := filepath.Join(base, "app")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("git", "-C", repo, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, output)
	}
	if err := os.Mkdir(filepath.Join(base, "app-workspace"), 0o755); err != nil {
		t.Fatal(err)
	}
	state := setupSituation{Home: t.TempDir(), Tools: map[string]bool{}, Triage: map[string]bool{}, Machine: map[string]map[string]skillinstall.SkillState{}, Local: map[string]map[string]skillinstall.SkillState{}}
	var output bytes.Buffer
	plan, err := setupQuestions(strings.NewReader("\n\n\n"), &output, true, state, repo, false)
	if err != nil || plan.root != filepath.Join(base, "app-workspace-2") || !strings.Contains(output.String(), "app-workspace-2") {
		t.Fatalf("plan = %+v, %v, %q", plan, err, output.String())
	}
}

func TestSetupUpdatesEveryConnectedChat(t *testing.T) {
	root, home := canonicalCLIPath(t, t.TempDir()), t.TempDir()
	skills := func(state skillinstall.SkillState) map[string]skillinstall.SkillState {
		return map[string]skillinstall.SkillState{skillinstall.SkillName: state}
	}
	state := setupSituation{
		Root: root, Home: home,
		Context:  workspace.ContextReport{Workflow: &workspace.WorkflowContext{Declared: true, State: workspace.ContextWorkflowReady}},
		Settings: delegation.Settings{Version: 1, Bindings: map[string]delegation.Binding{"implementer": {Runtime: "codex"}}},
		Tools:    map[string]bool{"cerne": true, "claude": true, "codex": true}, Triage: map[string]bool{"codex": true, "claude": true},
		Machine: map[string]map[string]skillinstall.SkillState{"claude": skills(skillinstall.SkillCurrent), "codex": skills(skillinstall.SkillOutdated)},
		Local:   map[string]map[string]skillinstall.SkillState{},
	}
	plan, err := setupQuestions(strings.NewReader(""), io.Discard, true, state, root, false)
	if err != nil || plan.chat != "claude" || len(plan.steps) != 1 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	for _, step := range plan.steps {
		if step.args[2] != "codex" || step.args[4] != "--global" {
			t.Fatalf("step = %v", step.args)
		}
	}
	if !func() bool { state.Machine["codex"] = skills(skillinstall.SkillCurrent); return state.complete() }() {
		t.Fatal("current skills must be complete")
	}
	state.Machine["codex"] = nil
	if state.complete() {
		t.Fatal("a connected chat without skills is not complete")
	}
}

func TestShownCommandsCanBePasted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX quoting")
	}
	if got := openChatCommand("/tmp/my app", "/tmp", "claude"); got != "cd '/tmp/my app' && claude" {
		t.Fatal(got)
	}
	if got := openChatCommand("/tmp/app", "/tmp/app", "codex"); got != "codex" {
		t.Fatal(got)
	}
	if got := shellCommand("init", "app", "--source", "/tmp/my app"); got != "init app --source '/tmp/my app'" {
		t.Fatal(got)
	}
}

func TestDiagnosticsGainSymbolsOnlyInTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, terminal := range []bool{true, false} {
		file := withTerminal(t, terminal)
		text := "erro: causa\ncorreção: ajuste\nuso: cerne x\n"
		if n, err := io.WriteString(presentDiagnostics(file), text); err != nil || n != len(text) {
			t.Fatal(n, err)
		}
		want := text
		if terminal {
			want = "✗ causa\n› ajuste\nuso: cerne x\n"
		}
		if data, _ := os.ReadFile(file.Name()); string(data) != want {
			t.Fatalf("terminal=%v: %q", terminal, data)
		}
	}
}
