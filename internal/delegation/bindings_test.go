package delegation

import "testing"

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
