package workspace

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInitWithWorkflowConfiguresGenericLayoutAndAudit(t *testing.T) {
	for _, test := range []struct {
		name, specs, root, marker string
		wantTopSpecs              bool
	}{
		{"alpha", "specs", ".alpha", ".alpha/options.json", true},
		{"beta", "beta/specs", "beta", "beta/config.yaml", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := t.TempDir()
			definition := readyDefinition(test.name, test.specs, test.root, test.marker)
			base, workflow, err := InitWithWorkflow(parent, "example", definition, fakeInitRepository)
			if err != nil || workflow.State != WorkflowConfigured {
				t.Fatalf("base=%#v workflow=%#v erro=%v", base, workflow, err)
			}
			knowledge := base.KnowledgePath
			if _, err := os.Stat(filepath.Join(knowledge, filepath.FromSlash(test.marker))); err != nil {
				t.Fatal(err)
			}
			_, specsErr := os.Stat(filepath.Join(knowledge, "specs", ".gitkeep"))
			if test.wantTopSpecs != (specsErr == nil) {
				t.Fatalf("specs top-level inesperado: %v", specsErr)
			}
			manifest := readManifestJSON(t, filepath.Dir(knowledge))
			var workflowManifest struct {
				Provider string `json:"provider"`
			}
			if err := json.Unmarshal(manifest["workflow"], &workflowManifest); err != nil || workflowManifest.Provider != test.name {
				t.Fatalf("workflow no manifesto = %s, erro=%v", manifest["workflow"], err)
			}
			attempts := auditFiles(t, knowledge)
			if len(attempts) != 1 {
				t.Fatalf("auditorias = %v", attempts)
			}
			var attempt workflowAttempt
			if err := json.Unmarshal([]byte(readText(t, attempts[0])), &attempt); err != nil {
				t.Fatal(err)
			}
			if attempt.Status != "succeeded" || attempt.Operation != "init" || attempt.Context != "knowledge" {
				t.Fatalf("auditoria = %#v", attempt)
			}
			assertEntries(t, base.SourcePath, []string{".git"})
		})
	}
}

func TestInitWithWorkflowAcceptsEquivalentParentAlias(t *testing.T) {
	realParent := t.TempDir()
	alias := filepath.Join(t.TempDir(), "parent-alias")
	if err := os.Symlink(realParent, alias); err != nil {
		t.Skipf("symlink indisponível: %v", err)
	}
	definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
	base, workflow, err := InitWithWorkflow(alias, "example", definition, fakeInitRepository)
	if err != nil || workflow.State != WorkflowConfigured {
		t.Fatalf("base=%#v workflow=%#v erro=%v", base, workflow, err)
	}
	if _, err := os.Stat(filepath.Join(realParent, "example", "knowledge", ".alpha", "options.json")); err != nil {
		t.Fatal(err)
	}
}

func TestInitWithSourceAndWorkflowCombinesBothModes(t *testing.T) {
	for _, mode := range []SourceMode{SourceLocal, SourceClone} {
		t.Run(string(mode), func(t *testing.T) {
			parent := t.TempDir()
			input := filepath.Join(parent, "origin")
			if err := os.Mkdir(input, 0o755); err != nil {
				t.Fatal(err)
			}
			request := SourceInitRequest{Mode: mode, Input: input}
			var clone CloneSource
			if mode == SourceClone {
				request.OriginTransport, request.OriginFingerprint = "local", "fingerprint"
				clone = func(_ string, staging string) error { return os.Mkdir(filepath.Join(staging, ".git"), 0o755) }
			}
			definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
			base, workflow, err := InitWithSourceAndWorkflow(parent, "example", request, definition, fakeInitRepository, fakeLinkInspect(nil, nil), clone)
			if err != nil || workflow.State != WorkflowConfigured || base.SourceMode != mode {
				t.Fatalf("base=%#v workflow=%#v erro=%v", base, workflow, err)
			}
			if _, err := os.Stat(filepath.Join(base.KnowledgePath, ".alpha", "options.json")); err != nil {
				t.Fatal(err)
			}
			manifest := readManifestJSON(t, filepath.Dir(base.KnowledgePath))
			if !containsText(string(manifest["workflow"]), `"provider": "alpha"`) {
				t.Fatalf("workflow ausente do manifesto: %s", manifest["workflow"])
			}
		})
	}
}

func TestWorkflowPendingResumeAndIdempotency(t *testing.T) {
	definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
	definition.Available = false
	definition.Setup = nil
	base, pending, err := InitWithWorkflow(t.TempDir(), "example", definition, fakeInitRepository)
	if err != nil || pending.State != WorkflowPending || len(auditFiles(t, base.KnowledgePath)) != 0 {
		t.Fatalf("pending=%#v erro=%v", pending, err)
	}

	calls := 0
	definition = readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
	originalSetup := definition.Setup
	definition.Setup = func(knowledge string) error { calls++; return originalSetup(knowledge) }
	resolve := func(string) (WorkflowDefinition, error) { return definition, nil }
	start := filepath.Join(base.KnowledgePath, "product")
	configured, err := SetupWorkflow(start, resolve)
	if err != nil || configured.State != WorkflowConfigured || calls != 1 {
		t.Fatalf("configured=%#v calls=%d erro=%v", configured, calls, err)
	}
	unchanged, err := SetupWorkflow(start, resolve)
	if err != nil || unchanged.State != WorkflowUnchanged || calls != 1 || len(auditFiles(t, base.KnowledgePath)) != 1 {
		t.Fatalf("unchanged=%#v calls=%d erro=%v", unchanged, calls, err)
	}
}

func TestWorkflowAgentBridgeCreationAuditAndManifestNeutrality(t *testing.T) {
	definition := readySpecKitDefinitionWithAgents()
	base, workflow, err := InitWithWorkflowAndRuntime(t.TempDir(), "example", definition, "codex", fakeInitRepository)
	if err != nil || workflow.State != WorkflowConfigured || workflow.Runtime != "codex" || workflow.Discovery != WorkflowDiscoveryReady {
		t.Fatalf("base=%#v workflow=%#v erro=%v", base, workflow, err)
	}
	assertAgentCommandSet(t, filepath.Join(base.KnowledgePath, ".agents", "skills"))
	assertAgentCommandSet(t, filepath.Join(filepath.Dir(base.KnowledgePath), ".agents", "skills"))
	content := readText(t, filepath.Join(filepath.Dir(base.KnowledgePath), ".agents", "skills", "speckit-analyze", "SKILL.md"))
	for _, forbidden := range []string{filepath.Dir(base.KnowledgePath), "SECRET", "origin", "TOKEN"} {
		if containsText(content, forbidden) {
			t.Fatalf("ponte contém conteúdo proibido %q: %s", forbidden, content)
		}
	}
	for _, required := range []string{`name: "speckit-analyze"`, "description:", "Antes de executar o workflow, leia e siga"} {
		if !containsText(content, required) {
			t.Fatalf("ponte sem metadado obrigatório %q: %s", required, content)
		}
	}
	if !containsText(content, "knowledge/.agents/skills/speckit-analyze/SKILL.md") {
		t.Fatalf("ponte não aponta para knowledge: %s", content)
	}
	manifest := string(readManifestJSON(t, filepath.Dir(base.KnowledgePath))["workflow"])
	if containsText(manifest, "agent") || !containsText(manifest, `"provider": "speckit"`) {
		t.Fatalf("manifesto de workflow inválido: %s", manifest)
	}
	if len(auditFiles(t, base.KnowledgePath)) != 2 {
		t.Fatalf("auditorias = %v", auditFiles(t, base.KnowledgePath))
	}
	assertEntries(t, base.SourcePath, []string{".git"})
}

func TestWorkflowAgentBridgeUsesCompatibleCodexIntegrationRoot(t *testing.T) {
	definition := readyDefinition("speckit", "specs", ".specify", ".specify/init-options.json")
	definition.Executor = "specify"
	definition.Agents = map[string]WorkflowRuntimeTarget{
		"codex": readyAgentTarget("codex", ".agents/skills", "skills"),
	}
	base, workflow, err := InitWithWorkflowAndRuntime(t.TempDir(), "example", definition, "codex", fakeInitRepository)
	if err != nil || workflow.State != WorkflowConfigured || workflow.Discovery != WorkflowDiscoveryReady {
		t.Fatalf("base=%#v workflow=%#v erro=%v", base, workflow, err)
	}
	assertAgentCommandSet(t, filepath.Join(base.KnowledgePath, "skills"))
	content := readText(t, filepath.Join(filepath.Dir(base.KnowledgePath), ".agents", "skills", "speckit-analyze", "SKILL.md"))
	if !containsText(content, "knowledge/skills/speckit-analyze/SKILL.md") {
		t.Fatalf("ponte não aponta para integração compatível: %s", content)
	}
}

func TestWorkflowAgentBridgeBridgesOptionalSkillsOnlyWhenInstalled(t *testing.T) {
	// Skills installed by `specify integration install` in Spec Kit 1.4.5.
	specKit1x := []string{"speckit-analyze", "speckit-checklist", "speckit-clarify", "speckit-constitution", "speckit-converge", "speckit-implement", "speckit-plan", "speckit-specify", "speckit-tasks"}
	for _, test := range []struct {
		name      string
		installed []string
		bridged   bool
	}{
		{"spec kit 1.x without taskstoissues", specKit1x, false},
		{"spec kit 0.x with taskstoissues", append(append([]string{}, specKit1x...), "speckit-taskstoissues"), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := readyAgentTarget("claude", ".claude/skills")
			target.Setup = func(knowledge string) error {
				for _, command := range test.installed {
					path := filepath.Join(knowledge, ".claude", "skills", command, "SKILL.md")
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						return err
					}
					if err := os.WriteFile(path, []byte(fakeSkillContent(command)), 0o644); err != nil {
						return err
					}
				}
				return nil
			}
			definition := readySpecKitDefinitionWithAgents()
			definition.Agents["claude"] = target
			base, workflow, err := InitWithWorkflowAndRuntime(t.TempDir(), "example", definition, "claude", fakeInitRepository)
			if err != nil || workflow.State != WorkflowConfigured || workflow.Discovery != WorkflowDiscoveryReady {
				t.Fatalf("base=%#v workflow=%#v erro=%v", base, workflow, err)
			}
			bridge := filepath.Join(filepath.Dir(base.KnowledgePath), ".claude", "skills")
			assertAgentCommandSet(t, bridge)
			_, statErr := os.Stat(filepath.Join(bridge, "speckit-taskstoissues", "SKILL.md"))
			if bridged := statErr == nil; bridged != test.bridged {
				t.Fatalf("ponte speckit-taskstoissues = %v, esperado %v (erro=%v)", bridged, test.bridged, statErr)
			}
		})
	}
}

func TestWorkflowAgentBridgeRejectsSymlinkAncestor(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, ".agents")); err != nil {
		t.Skipf("symlink indisponível: %v", err)
	}
	err := createRuntimeBridge(root, readyAgentTarget("codex", ".agents/skills"), ".agents/skills", specKitBridgeCommands)
	if err == nil {
		t.Fatal("ponte aceitou ancestral symlink")
	}
	if entries, readErr := os.ReadDir(outside); readErr != nil || len(entries) != 0 {
		t.Fatalf("destino externo foi alterado: entries=%v err=%v", entries, readErr)
	}
}

func TestWorkflowAgentCanChangeAfterRestoreWithoutTouchingSource(t *testing.T) {
	definition := readySpecKitDefinitionWithAgents()
	base, _, err := InitWithWorkflowAndRuntime(t.TempDir(), "example", definition, "codex", fakeInitRepository)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base.SourcePath, "sentinel"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := readText(t, filepath.Join(base.SourcePath, "sentinel"))
	result, err := SetupWorkflowWithRuntime(filepath.Dir(base.KnowledgePath), func(string) (WorkflowDefinition, error) {
		return readySpecKitDefinitionWithAgents(), nil
	}, "claude")
	if err != nil || result.State != WorkflowUnchanged || result.Runtime != "claude" || result.Discovery != WorkflowDiscoveryReady {
		t.Fatalf("result=%#v erro=%v", result, err)
	}
	assertAgentCommandSet(t, filepath.Join(filepath.Dir(base.KnowledgePath), ".claude", "skills"))
	if readText(t, filepath.Join(base.SourcePath, "sentinel")) != before {
		t.Fatal("source alterado")
	}
	manifest := string(readManifestJSON(t, filepath.Dir(base.KnowledgePath))["workflow"])
	if containsText(manifest, "agent") {
		t.Fatalf("agente persistido no manifesto: %s", manifest)
	}
}

func TestWorkflowWithoutAgentDoesNotCreateBridgeAndMissingProviderCreatesNoFakeBridge(t *testing.T) {
	definition := readySpecKitDefinitionWithAgents()
	base, _, err := InitWithWorkflow(t.TempDir(), "example", definition, fakeInitRepository)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{".agents", ".claude"} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(base.KnowledgePath), path)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("ponte sem agente criada em %s: %v", path, err)
		}
	}
	unavailable := readySpecKitDefinitionWithAgents()
	unavailable.Available = false
	unavailable.Setup = nil
	for name, target := range unavailable.Agents {
		target.Setup = nil
		unavailable.Agents[name] = target
	}
	result, err := SetupWorkflowWithRuntime(filepath.Dir(base.KnowledgePath), func(string) (WorkflowDefinition, error) {
		return unavailable, nil
	}, "codex")
	if err != nil || result.State != WorkflowPending || result.Discovery != WorkflowDiscoveryNotCreated {
		t.Fatalf("result=%#v erro=%v", result, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(base.KnowledgePath), ".agents")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ponte falsa criada: %v", err)
	}
}

func TestWorkflowFailureCleanupPartialAndAuditFinalization(t *testing.T) {
	t.Run("provider failure", func(t *testing.T) {
		definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
		definition.Setup = func(knowledge string) error {
			if err := os.Mkdir(filepath.Join(knowledge, ".alpha"), 0o755); err != nil {
				return err
			}
			return errors.New("SECRET raw provider output")
		}
		base, _, err := InitWithWorkflow(t.TempDir(), "example", definition, fakeInitRepository)
		if err == nil || containsText(err.Error(), "SECRET") {
			t.Fatalf("erro inseguro = %v", err)
		}
		if _, statErr := os.Stat(filepath.Join(base.KnowledgePath, ".alpha")); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("raiz parcial permaneceu: %v", statErr)
		}
		attempts := auditFiles(t, base.KnowledgePath)
		if len(attempts) != 1 || !containsText(readText(t, attempts[0]), `"status": "failed"`) || containsText(readText(t, attempts[0]), "SECRET") {
			t.Fatalf("auditoria insegura: %v", attempts)
		}
	})

	for _, test := range []struct {
		name  string
		setup func(string) error
	}{
		{"missing marker", func(knowledge string) error { return os.Mkdir(filepath.Join(knowledge, ".alpha"), 0o755) }},
		{"nested git", func(knowledge string) error {
			definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
			if err := definition.Setup(knowledge); err != nil {
				return err
			}
			return os.MkdirAll(filepath.Join(knowledge, ".alpha", "nested", ".git"), 0o755)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
			definition.Setup = test.setup
			base, _, err := InitWithWorkflow(t.TempDir(), "example", definition, fakeInitRepository)
			if err == nil {
				t.Fatal("estrutura inválida aceita")
			}
			if _, statErr := os.Stat(filepath.Join(base.KnowledgePath, ".alpha")); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("raiz permaneceu: %v", statErr)
			}
		})
	}

	t.Run("partial is preserved and refused", func(t *testing.T) {
		definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
		definition.Available = false
		definition.Setup = nil
		base, _, err := InitWithWorkflow(t.TempDir(), "example", definition, fakeInitRepository)
		if err != nil {
			t.Fatal(err)
		}
		sentinel := filepath.Join(base.KnowledgePath, ".alpha", "sentinel")
		if err := os.Mkdir(filepath.Dir(sentinel), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sentinel, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		definition = readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
		_, err = SetupWorkflow(filepath.Dir(base.KnowledgePath), func(string) (WorkflowDefinition, error) { return definition, nil })
		if err == nil || readText(t, sentinel) != "keep" || len(auditFiles(t, base.KnowledgePath)) != 0 {
			t.Fatalf("parcial alterado: erro=%v", err)
		}
	})

	t.Run("audit finalization leaves started", func(t *testing.T) {
		original := replaceWorkflowAudit
		replaceWorkflowAudit = func(string, string) error { return errors.New("disk full") }
		t.Cleanup(func() { replaceWorkflowAudit = original })
		definition := readyDefinition("alpha", "specs", ".alpha", ".alpha/options.json")
		base, _, err := InitWithWorkflow(t.TempDir(), "example", definition, fakeInitRepository)
		if err == nil {
			t.Fatal("esperava falha")
		}
		attempts := auditFiles(t, base.KnowledgePath)
		if len(attempts) != 1 || !containsText(readText(t, attempts[0]), `"status": "started"`) {
			t.Fatalf("auditoria = %v", attempts)
		}
		if _, statErr := os.Stat(filepath.Join(base.KnowledgePath, ".alpha")); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("raiz permaneceu: %v", statErr)
		}
	})
}

func TestAdoptWorkflowPreservesManifestAndDocuments(t *testing.T) {
	parent := t.TempDir()
	base, err := Init(parent, "example", fakeInitRepository)
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(base.KnowledgePath, "cerne.json")
	initial, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(initial, &raw); err != nil {
		t.Fatal(err)
	}
	raw["extra"] = json.RawMessage(`{"owner":"user"}`)
	initial, err = json.MarshalIndent(raw, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, initial, 0o644); err != nil {
		t.Fatal(err)
	}
	document := filepath.Join(base.KnowledgePath, "specs", "existing.md")
	if err := os.WriteFile(document, []byte("keep this"), 0o644); err != nil {
		t.Fatal(err)
	}
	definition := readyDefinition("speckit", "specs", ".specify", ".specify/options.json")
	resolver := func(string) (WorkflowDefinition, error) { return definition, nil }
	result, err := SetupWorkflowWithProvider(filepath.Join(base.KnowledgePath, "specs"), resolver, "speckit", "")
	if err != nil || result.State != WorkflowConfigured {
		t.Fatalf("result=%#v error=%v", result, err)
	}
	manifest := readManifestJSON(t, filepath.Dir(base.KnowledgePath))
	var extra map[string]string
	var workflow map[string]string
	if json.Unmarshal(manifest["extra"], &extra) != nil || extra["owner"] != "user" || json.Unmarshal(manifest["workflow"], &workflow) != nil || workflow["provider"] != "speckit" {
		t.Fatalf("manifest=%v", manifest)
	}
	if readText(t, document) != "keep this" {
		t.Fatal("document changed")
	}
	before := readText(t, manifestPath)
	result, err = SetupWorkflowWithProvider(base.KnowledgePath, resolver, "speckit", "")
	if err != nil || result.State != WorkflowUnchanged || readText(t, manifestPath) != before {
		t.Fatalf("repetition: result=%#v error=%v", result, err)
	}
}

func TestAdoptWorkflowRefusalsPreserveManifest(t *testing.T) {
	for _, variant := range []string{"missing", "provider", "partial", "changed"} {
		t.Run(variant, func(t *testing.T) {
			base, err := Init(t.TempDir(), "example", fakeInitRepository)
			if err != nil {
				t.Fatal(err)
			}
			manifestPath := filepath.Join(base.KnowledgePath, "cerne.json")
			before := readText(t, manifestPath)
			definition := readyDefinition("speckit", "specs", ".specify", ".specify/options.json")
			if variant == "missing" {
				definition.Available = false
			}
			if variant == "provider" {
				definition.Setup = func(knowledge string) error { return errors.New("failed") }
			}
			if variant == "partial" {
				if err := os.Mkdir(filepath.Join(base.KnowledgePath, ".specify"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if variant == "changed" {
				definition.Setup = func(knowledge string) error {
					if err := readyDefinition("speckit", "specs", ".specify", ".specify/options.json").Setup(knowledge); err != nil {
						return err
					}
					return os.WriteFile(manifestPath, []byte(before+" "), 0o644)
				}
			}
			result, err := SetupWorkflowWithProvider(base.KnowledgePath, func(string) (WorkflowDefinition, error) { return definition, nil }, "speckit", "")
			var failure WorkflowFailure
			if !errors.As(err, &failure) {
				t.Fatalf("expected workflow failure: %v", err)
			}
			knowledge, err := filepath.EvalSymlinks(base.KnowledgePath)
			if err != nil {
				t.Fatal(err)
			}
			if variant == "changed" && result.LayoutPath != filepath.Join(knowledge, ".specify") {
				t.Fatalf("created folder = %q", result.LayoutPath)
			}
			want := before
			if variant == "changed" {
				want += " "
			}
			if got := readText(t, manifestPath); got != want {
				t.Fatalf("manifest changed: %q", got)
			}
		})
	}
}

func TestAdoptWorkflowDeclaresBeforeRuntimeFailureAndRefusesSwitch(t *testing.T) {
	base, err := Init(t.TempDir(), "example", fakeInitRepository)
	if err != nil {
		t.Fatal(err)
	}
	definition := readySpecKitDefinitionWithAgents()
	target := definition.Agents["codex"]
	target.Setup = func(string) error { return errors.New("runtime failed") }
	definition.Agents["codex"] = target
	resolver := func(string) (WorkflowDefinition, error) { return definition, nil }
	result, err := SetupWorkflowWithProvider(base.KnowledgePath, resolver, "speckit", "codex")
	var failure WorkflowFailure
	if !errors.As(err, &failure) || failure.Code != "agent-integration-failed" || result.State != WorkflowConfigured {
		t.Fatalf("result=%#v error=%v", result, err)
	}
	manifest := readManifestJSON(t, filepath.Dir(base.KnowledgePath))
	if string(manifest["workflow"]) == "" {
		t.Fatal("valid workflow was not declared")
	}
	before := readText(t, filepath.Join(base.KnowledgePath, "cerne.json"))
	_, err = SetupWorkflowWithProvider(base.KnowledgePath, resolver, "openspec", "")
	if !errors.As(err, &failure) || failure.Code != "workflow-switch-unsupported" || readText(t, filepath.Join(base.KnowledgePath, "cerne.json")) != before {
		t.Fatalf("switch refusal: %v", err)
	}
}

func TestAdoptOpenSpecReusesValidLayout(t *testing.T) {
	base, err := Init(t.TempDir(), "example", fakeInitRepository)
	if err != nil {
		t.Fatal(err)
	}
	definition := readyDefinition("openspec", "openspec/specs", "openspec", "openspec/config.yaml")
	if err := definition.Setup(base.KnowledgePath); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(base.KnowledgePath, "openspec", "config.yaml")
	before := readText(t, marker)
	definition.Setup = func(string) error { t.Fatal("valid layout was run again"); return nil }
	result, err := SetupWorkflowWithProvider(base.KnowledgePath, func(string) (WorkflowDefinition, error) { return definition, nil }, "openspec", "")
	if err != nil || result.State != WorkflowUnchanged || readText(t, marker) != before {
		t.Fatalf("result=%#v error=%v", result, err)
	}
	manifest := readManifestJSON(t, filepath.Dir(base.KnowledgePath))
	var workflow map[string]string
	if json.Unmarshal(manifest["workflow"], &workflow) != nil || workflow["provider"] != "openspec" {
		t.Fatalf("manifest=%v", manifest)
	}
}

func readyDefinition(provider, specs, root, marker string) WorkflowDefinition {
	return WorkflowDefinition{
		Provider: provider, Executor: "provider", CanonicalSpecs: specs,
		OwnedRoot: root, Marker: marker, Available: true,
		Setup: func(knowledge string) error {
			path := filepath.Join(knowledge, filepath.FromSlash(marker))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			return os.WriteFile(path, []byte("configured"), 0o644)
		},
	}
}

func readySpecKitDefinitionWithAgents() WorkflowDefinition {
	definition := readyDefinition("speckit", "specs", ".specify", ".specify/init-options.json")
	definition.Executor = "specify"
	definition.Agents = map[string]WorkflowRuntimeTarget{
		"codex":  readyAgentTarget("codex", ".agents/skills"),
		"claude": readyAgentTarget("claude", ".claude/skills"),
	}
	return definition
}

func readyAgentTarget(name, root string, integrationRoots ...string) WorkflowRuntimeTarget {
	roots := integrationRoots
	if len(roots) == 0 {
		roots = []string{root}
	}
	return WorkflowRuntimeTarget{
		Name:             name,
		DiscoveryRoot:    root,
		IntegrationRoots: roots,
		Setup: func(knowledge string) error {
			for _, command := range specKitBridgeCommands {
				path := filepath.Join(knowledge, filepath.FromSlash(roots[0]), command, "SKILL.md")
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(path, []byte(fakeSkillContent(command)), 0o644); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func assertAgentCommandSet(t *testing.T, root string) {
	t.Helper()
	for _, command := range specKitBridgeCommands {
		path := filepath.Join(root, command, "SKILL.md")
		info, err := os.Stat(path)
		if err != nil || info.Size() == 0 {
			t.Fatalf("skill %s ausente em %s: %v", command, root, err)
		}
		if !skillHasRequiredMetadata(readText(t, path), command) {
			t.Fatalf("skill %s sem metadados obrigatórios em %s", command, root)
		}
	}
}

func fakeSkillContent(command string) string {
	return "---\n" +
		"name: \"" + command + "\"\n" +
		"description: \"Run the " + command + " workflow.\"\n" +
		"---\n\n" +
		"# " + command + "\n"
}

func fakeInitRepository(path string) error { return os.Mkdir(filepath.Join(path, ".git"), 0o755) }

func auditFiles(t *testing.T, knowledge string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(knowledge, "runs"))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, entry := range entries {
		if entry.Name() != ".gitkeep" {
			paths = append(paths, filepath.Join(knowledge, "runs", entry.Name()))
		}
	}
	return paths
}

func containsText(text, fragment string) bool {
	for index := 0; index+len(fragment) <= len(text); index++ {
		if text[index:index+len(fragment)] == fragment {
			return true
		}
	}
	return false
}
