package delegation

import (
	"os"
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
		{root, ResolvedBinding{Binding{Runtime: "claude"}, OriginWorkspace}},
		{other, ResolvedBinding{Binding{Runtime: "codex", Model: "any/Model:1"}, OriginGlobal}},
		{"", ResolvedBinding{Binding{Runtime: "codex", Model: "any/Model:1"}, OriginGlobal}},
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
		{"", "advisor", Binding{Runtime: "gemini"}},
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
		{root, "analyst", ResolvedBinding{Binding{Runtime: "codex", Model: DefaultCodexModel}, OriginWorkspace}, true},
		{other, "analyst", ResolvedBinding{Binding{Runtime: "codex", Model: DefaultCodexModel}, OriginGlobal}, true},
		{"", "analyst", ResolvedBinding{Binding{Runtime: "codex", Model: DefaultCodexModel}, OriginGlobal}, true},
		{root, "implementer", ResolvedBinding{Binding{Runtime: "codex", Model: "workspace-model"}, OriginWorkspace}, true},
		{other, "implementer", ResolvedBinding{Binding{Runtime: "codex", Model: "chosen"}, OriginGlobal}, true},
		{root, "reviewer", ResolvedBinding{Binding{Runtime: "claude"}, OriginGlobal}, true},
		{root, "advisor", ResolvedBinding{Binding{Runtime: "gemini"}, OriginGlobal}, true},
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

func TestCodexDefaultModelIsNotPersisted(t *testing.T) {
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
	settings, err := LoadSettings(home)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Bindings["analyst"].Model != "" || settings.Workspaces[CanonicalRoot(root)].Bindings["implementer"].Model != "" {
		t.Fatal("modelo padrão apareceu nos mapas de Settings")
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
