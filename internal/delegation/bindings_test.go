package delegation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindingPrecedence(t *testing.T) {
	settings := Settings{Version: 1}
	root, other := t.TempDir(), t.TempDir()
	if _, ok := settings.Resolve(root, "analyst"); ok {
		t.Fatal("papel sem ligação foi resolvido")
	}
	if err := settings.Bind("", "analyst", Binding{Runtime: "codex", Model: "any/Model:1"}); err != nil {
		t.Fatal(err)
	}
	if err := settings.Bind(root, "analyst", Binding{Runtime: "claude"}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		root string
		want ResolvedBinding
	}{
		{root, ResolvedBinding{Binding{Runtime: "claude", Effort: DefaultEffort}, OriginWorkspace}},
		{other, ResolvedBinding{Binding{Runtime: "codex", Model: "any/Model:1", Effort: DefaultEffort}, OriginGlobal}},
		{"", ResolvedBinding{Binding{Runtime: "codex", Model: "any/Model:1", Effort: DefaultEffort}, OriginGlobal}},
	} {
		if got, ok := settings.Resolve(test.root, "analyst"); !ok || got != test.want {
			t.Errorf("%q: %#v", test.root, got)
		}
	}
	settings.Unbind(root, "analyst")
	if got, _ := settings.Resolve(root, "analyst"); got.Runtime != "codex" || len(settings.Workspaces) != 0 {
		t.Fatalf("após remover = %#v, %#v", got, settings.Workspaces)
	}
}

func TestResolveCodexDefaultModel(t *testing.T) {
	settings := Settings{Version: 1}
	root, other := t.TempDir(), t.TempDir()
	if err := settings.AddRuntime("mine", []string{"tool"}); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct {
		root, agent string
		binding     Binding
	}{
		{"", "analyst", Binding{Runtime: "codex"}},
		{root, "analyst", Binding{Runtime: "codex"}},
		{"", "implementer", Binding{Runtime: "codex", Model: "chosen"}},
		{root, "implementer", Binding{Runtime: "codex", Model: "workspace-model"}},
		{"", "reviewer", Binding{Runtime: "claude"}},
		{"", "advisor", Binding{Runtime: "antigravity"}},
		{"", "custom", Binding{Runtime: "mine"}},
	} {
		if err := settings.Bind(entry.root, entry.agent, entry.binding); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		root, agent string
		want        ResolvedBinding
		bound       bool
	}{
		{root, "analyst", ResolvedBinding{Binding{Runtime: "codex", Model: DefaultCodexModel, Effort: DefaultEffort}, OriginWorkspace}, true},
		{other, "analyst", ResolvedBinding{Binding{Runtime: "codex", Model: DefaultCodexModel, Effort: DefaultEffort}, OriginGlobal}, true},
		{"", "analyst", ResolvedBinding{Binding{Runtime: "codex", Model: DefaultCodexModel, Effort: DefaultEffort}, OriginGlobal}, true},
		{root, "implementer", ResolvedBinding{Binding{Runtime: "codex", Model: "workspace-model", Effort: DefaultEffort}, OriginWorkspace}, true},
		{other, "implementer", ResolvedBinding{Binding{Runtime: "codex", Model: "chosen", Effort: DefaultEffort}, OriginGlobal}, true},
		{root, "reviewer", ResolvedBinding{Binding{Runtime: "claude", Effort: DefaultEffort}, OriginGlobal}, true},
		{root, "advisor", ResolvedBinding{Binding{Runtime: "antigravity", Effort: DefaultEffort}, OriginGlobal}, true},
		{root, "custom", ResolvedBinding{Binding{Runtime: "mine"}, OriginGlobal}, true},
		{root, "unbound", ResolvedBinding{Origin: OriginGlobal}, false},
	} {
		if got, bound := settings.Resolve(test.root, test.agent); got != test.want || bound != test.bound {
			t.Errorf("%q em %q: Resolve = %#v, %v; esperado %#v, %v", test.agent, test.root, got, bound, test.want, test.bound)
		}
	}
	if settings.Bindings["analyst"].Model != "" || settings.Workspaces[CanonicalRoot(root)].Bindings["analyst"].Model != "" {
		t.Fatal("Resolve alterou a ligação armazenada")
	}
}

func TestDefaultsAreNotPersisted(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	if err := UpdateSettings(home, func(settings *Settings) error {
		if err := settings.Bind("", "analyst", Binding{Runtime: "codex"}); err != nil {
			return err
		}
		if err := settings.Bind(root, "implementer", Binding{Runtime: "codex"}); err != nil {
			return err
		}
		settings.Resolve("", "analyst")
		settings.Resolve(root, "implementer")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(SettingsPath(home))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"model"`) || strings.Contains(string(data), DefaultCodexModel) {
		t.Fatalf("modelo padrão gravado em delegation.json: %s", data)
	}
	if strings.Contains(string(data), `"effort"`) || strings.Contains(string(data), DefaultEffort) {
		t.Fatalf("esforço padrão gravado em delegation.json: %s", data)
	}
	settings, err := LoadSettings(home)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Bindings["analyst"].Model != "" || settings.Workspaces[CanonicalRoot(root)].Bindings["implementer"].Model != "" {
		t.Fatal("modelo padrão apareceu nos mapas de Settings")
	}
}

func TestEffortByRuntimeAndScope(t *testing.T) {
	settings := Settings{Version: 1}
	root, other := t.TempDir(), t.TempDir()
	for name, command := range map[string][]string{"with": {"tool", "--e={effort}"}, "without": {"tool"}, "first": {"{effort}"}} {
		if err := settings.AddRuntime(name, command); err != nil {
			t.Fatal(err)
		}
	}
	for _, runtime := range []string{"without", "first"} {
		// O executável nunca é substituído, então {effort} nele não conta.
		expectFailure(t, settings.Bind("", "analyst", Binding{Runtime: runtime, Effort: "high"}), "runtime-effort-unsupported", "", runtime)
		expectFailure(t, settings.Bind(root, "analyst", Binding{Runtime: runtime, Effort: DefaultEffort}), "runtime-effort-unsupported", "", runtime)
	}
	if len(settings.Bindings) != 0 || len(settings.Workspaces) != 0 {
		t.Fatalf("recusa alterou as ligações: %#v", settings)
	}
	for runtime, want := range map[string]string{"codex": "medium", "claude": "medium", "with": "medium", "antigravity": "medium", "without": "", "first": ""} {
		if err := settings.Bind("", "analyst", Binding{Runtime: runtime}); err != nil {
			t.Fatal(err)
		}
		if got, _ := settings.Resolve(root, "analyst"); got.Effort != want || settings.Bindings["analyst"].Effort != "" {
			t.Errorf("%s: esforço = %q, armazenado = %q", runtime, got.Effort, settings.Bindings["analyst"].Effort)
		}
	}
	for _, runtime := range []string{"codex", "claude", "antigravity", "with"} {
		for _, level := range EffortLevels {
			if err := settings.Bind("", "analyst", Binding{Runtime: runtime, Effort: level}); err != nil {
				t.Fatal(err)
			}
			if err := settings.Bind(root, "analyst", Binding{Runtime: runtime}); err != nil {
				t.Fatal(err)
			}
			global, _ := settings.Resolve(other, "analyst")
			// A ligação do workspace substitui a global inteira, inclusive o esforço.
			workspace, _ := settings.Resolve(root, "analyst")
			if global.Effort != level || global.Origin != OriginGlobal || workspace.Effort != DefaultEffort || workspace.Origin != OriginWorkspace {
				t.Errorf("%s %s: %#v, %#v", runtime, level, global, workspace)
			}
			if err := settings.Bind(root, "analyst", Binding{Runtime: runtime, Effort: level}); err != nil {
				t.Fatal(err)
			}
			if got, _ := settings.Resolve(root, "analyst"); got.Effort != level {
				t.Errorf("%s %s no workspace: %#v", runtime, level, got)
			}
		}
	}
	if problem := settings.problem(); problem != "" {
		t.Errorf("níveis aceitos são inválidos em %s", problem)
	}
}

func TestAntigravityReplacesGemini(t *testing.T) {
	settings := Settings{Version: 1}
	if !settings.KnownRuntime("antigravity") || settings.KnownRuntime("gemini") {
		t.Fatalf("known runtimes: %v", BuiltinRuntimes)
	}
	if err := settings.Bind("", "analyst", Binding{Runtime: "antigravity", Effort: "high"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := settings.Resolve("", "analyst"); got.Effort != "high" {
		t.Fatalf("effort = %q", got.Effort)
	}
}

func TestAntigravityModelEffortSuffix(t *testing.T) {
	settings := Settings{Version: 1}
	for _, level := range EffortLevels {
		model := "gemini-4-hydrogen-" + level
		if err := settings.Bind("", "analyst", Binding{Runtime: "antigravity", Model: model}); err != nil {
			t.Fatal(err)
		}
		if got, _ := settings.Resolve("", "analyst"); got.Effort != level || settings.Bindings["analyst"].Effort != "" {
			t.Errorf("%s: resolved = %q, stored = %q", model, got.Effort, settings.Bindings["analyst"].Effort)
		}
		if err := settings.Bind("", "analyst", Binding{Runtime: "antigravity", Model: model, Effort: level}); err != nil {
			t.Errorf("same level %s: %v", level, err)
		}
		other := "high"
		if level == other {
			other = "xhigh"
		}
		expectFailure(t, settings.Bind("", "analyst", Binding{Runtime: "antigravity", Model: model, Effort: other}), "runtime-effort-conflict", "", model)
	}
	if err := settings.Bind("", "analyst", Binding{Runtime: "antigravity", Model: "gemini-4-hydrogen", Effort: "high"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := settings.Resolve("", "analyst"); got.Effort != "high" {
		t.Errorf("base model effort = %q", got.Effort)
	}
}

func TestRuntimeDeclarationAndBlock(t *testing.T) {
	settings := Settings{Version: 1}
	root := t.TempDir()
	expectFailure(t, settings.Bind("", "analyst", Binding{Runtime: "mine"}), "runtime-not-found", "", "mine")
	expectFailure(t, settings.AddRuntime("codex", []string{"x"}), "runtime-exists", "", "codex")
	expectFailure(t, settings.AddRuntime("Bad Name", []string{"x"}), "runtime-invalid", "", "")
	expectFailure(t, settings.AddRuntime("mine", nil), "runtime-invalid", "", "mine")
	if err := settings.AddRuntime("mine", []string{"tool", "{task_file}"}); err != nil {
		t.Fatal(err)
	}
	if err := settings.Bind(root, "analyst", Binding{Runtime: "mine"}); err != nil {
		t.Fatal(err)
	}
	expectFailure(t, settings.RemoveRuntime("mine"), "runtime-in-use", "", "mine")
	settings.Unbind(root, "analyst")
	if err := settings.RemoveRuntime("mine"); err != nil {
		t.Fatal(err)
	}
	expectFailure(t, settings.RemoveRuntime("mine"), "runtime-not-found", "", "mine")

	for range 2 {
		if err := settings.Block(root, "claude", true); err != nil {
			t.Fatal(err)
		}
	}
	if !settings.Blocked(root, "claude") || settings.Blocked(t.TempDir(), "claude") || len(settings.Workspaces[CanonicalRoot(root)].Blocked) != 1 {
		t.Fatalf("bloqueio = %#v", settings.Workspaces)
	}
	if err := settings.Block(root, "claude", false); err != nil || settings.Blocked(root, "claude") {
		t.Fatalf("desbloqueio = %v", err)
	}
}

func TestDeclaredRuntimeExecutable(t *testing.T) {
	absolute := filepath.Join(t.TempDir(), "tool")
	for _, executable := range []string{"tool", absolute} {
		settings := Settings{Version: 1}
		if err := settings.AddRuntime("mine", []string{executable}); err != nil {
			t.Errorf("%q: %v", executable, err)
		}
	}
	for _, executable := range []string{"", "./tool", "../tool", "bin/tool", filepath.Join("bin", "tool")} {
		settings := Settings{Version: 1}
		expectFailure(t, settings.AddRuntime("mine", []string{executable}), "runtime-invalid", "", "mine")
	}
}

func TestDeclaredRuntimeModelRules(t *testing.T) {
	settings := Settings{Version: 1}
	for name, command := range map[string][]string{"with": {"tool", "--m={model}"}, "without": {"tool"}, "first": {"{model}"}} {
		if err := settings.AddRuntime(name, command); err != nil {
			t.Fatal(err)
		}
	}
	expectFailure(t, settings.Bind("", "analyst", Binding{Runtime: "with"}), "runtime-model-required", "", "with")
	expectFailure(t, settings.Bind("", "analyst", Binding{Runtime: "without", Model: "m"}), "runtime-model-unsupported", "", "without")
	// O executável nunca é substituído, então {model} nele não conta.
	expectFailure(t, settings.Bind(t.TempDir(), "analyst", Binding{Runtime: "first", Model: "m"}), "runtime-model-unsupported", "", "first")
	if len(settings.Bindings) != 0 || len(settings.Workspaces) != 0 {
		t.Fatalf("recusa alterou as ligações: %#v", settings)
	}
	// Um nome pronto declarado à mão continua sendo o runtime pronto.
	settings.Runtimes["claude"] = CustomRuntime{Command: []string{"other", "{model}"}}
	for _, binding := range []Binding{{Runtime: "with", Model: "m"}, {Runtime: "without"}, {Runtime: "claude"}, {Runtime: "antigravity", Model: "m"}} {
		if err := settings.Bind("", "analyst", binding); err != nil {
			t.Errorf("%#v: %v", binding, err)
		}
	}
	if settings.Command("claude") != nil || settings.Command("absent") != nil || len(settings.Command("with")) != 2 {
		t.Error("comando declarado inesperado")
	}
}
