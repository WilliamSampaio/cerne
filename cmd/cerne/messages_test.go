package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/localization"
)

func TestCommandListsCoverDispatcherInHelpOrder(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var commands []string
	ast.Inspect(file, func(node ast.Node) bool {
		function, ok := node.(*ast.FuncDecl)
		if !ok || function.Name.Name != "runLocalized" {
			return true
		}
		ast.Inspect(function.Body, func(node ast.Node) bool {
			statement, ok := node.(*ast.CaseClause)
			if !ok || len(statement.List) != 1 {
				return true
			}
			if literal, ok := statement.List[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
				commands = append(commands, strings.Trim(literal.Value, `"`))
			}
			return true
		})
		return false
	})
	if len(commands) != len(topLevelCompletionItems) {
		t.Fatalf("dispatcher=%v completion=%v", commands, topLevelCompletionItems)
	}
	for _, language := range []localization.Language{localization.English, localization.PortugueseBrazil} {
		catalog := messageCatalogs[language]
		help := catalog[messageGlobalHelp]
		previous := -1
		for _, command := range commands {
			position := strings.Index(help, "  "+command+" ")
			if position <= previous {
				t.Errorf("%s help lacks %s in order", language, command)
			}
			previous = position
			for _, key := range []messageID{"command.missing", "command.unknown"} {
				if !strings.Contains(catalog[key], "|"+command+"|") && !strings.Contains(catalog[key], "<"+command+"|") && !strings.Contains(catalog[key], "|"+command+">") {
					t.Errorf("%s %s lacks %s", language, key, command)
				}
			}
			found := false
			for _, item := range topLevelCompletionItems {
				found = found || item.name == command
			}
			if !found {
				t.Errorf("completion lacks %s", command)
			}
		}
	}
}

func TestMessageCatalogsHaveIdenticalKeys(t *testing.T) {
	english := messageCatalogs[localization.English]
	portuguese := messageCatalogs[localization.PortugueseBrazil]
	if len(english) != len(portuguese) {
		t.Fatalf("catálogos têm tamanhos diferentes: en=%d pt-BR=%d", len(english), len(portuguese))
	}
	for id := range english {
		if _, ok := portuguese[id]; !ok {
			t.Errorf("pt-BR sem %q", id)
		}
	}
	for id := range portuguese {
		if _, ok := english[id]; !ok {
			t.Errorf("en sem %q", id)
		}
	}
}

func TestMessageCatalogFormatsMatch(t *testing.T) {
	for id, english := range englishMessages {
		portuguese := portugueseBrazilMessages[id]
		if !reflect.DeepEqual(formatVerbs(english), formatVerbs(portuguese)) {
			t.Errorf("formatos de %q diferem: en=%v pt-BR=%v", id, formatVerbs(english), formatVerbs(portuguese))
		}
	}
}

func TestFailureCatalogsHaveIdenticalKeys(t *testing.T) {
	if len(englishFailureMessages) != len(portugueseFailureMessages) {
		t.Fatalf("falhas têm tamanhos diferentes: en=%d pt-BR=%d", len(englishFailureMessages), len(portugueseFailureMessages))
	}
	for id := range englishFailureMessages {
		if _, ok := portugueseFailureMessages[id]; !ok {
			t.Errorf("pt-BR sem falha %q", id)
		}
	}
}

func formatVerbs(value string) []byte {
	var verbs []byte
	for index := 0; index < len(value); index++ {
		if value[index] != '%' || index+1 >= len(value) {
			continue
		}
		if value[index+1] == '%' {
			index++
			continue
		}
		for index++; index < len(value); index++ {
			if (value[index] >= 'a' && value[index] <= 'z') || (value[index] >= 'A' && value[index] <= 'Z') {
				verbs = append(verbs, value[index])
				break
			}
		}
	}
	return verbs
}

func TestNoCatalogPresentsAgentAsCanonicalOption(t *testing.T) {
	deprecationKeys := map[messageID]bool{
		"init.agent-deprecated":        true,
		"workflow.agent-deprecated":    true,
		"git.inspect.agent-deprecated": true,
	}
	for _, catalog := range messageCatalogs {
		for id, value := range catalog {
			if deprecationKeys[id] {
				continue
			}
			if strings.Contains(value, "--agent") {
				t.Errorf("mensagem %q apresenta --agent como forma canônica: %q", id, value)
			}
		}
	}
	for _, catalog := range failureCatalogs {
		for id, message := range catalog {
			if strings.Contains(message.Cause, "--agent") || strings.Contains(message.Correction, "--agent") {
				t.Errorf("falha %q apresenta --agent como correção: %#v", id, message)
			}
		}
	}
}

func TestLocalizerUsesSelectedCatalog(t *testing.T) {
	if got := (localizer{language: localization.English}).text(messageConfigSet, "en"); got != "Saved language: en\n" {
		t.Fatalf("en = %q", got)
	}
	if got := (localizer{language: localization.PortugueseBrazil}).text(messageConfigSet, "pt-BR"); got != "Idioma salvo: pt-BR\n" {
		t.Fatalf("pt-BR = %q", got)
	}
}

// TestFailureCodesAreTranslatedInBothLanguages garante que todo código de falha emitido pelo
// domínio tenha texto nos dois idiomas: sem isso, a falha cai no texto genérico e o usuário perde
// a causa e a correção específicas (FR-036).
func TestFailureCodesAreTranslatedInBothLanguages(t *testing.T) {
	domainCodes := map[string][]string{
		"link": {
			"repository-name-invalid", "repository-name-reserved", "repository-name-duplicate",
			"repository-already-registered", "repositories-not-independent", "repositories-overlap",
			"manifest-invalid", "manifest-version-unsupported", "manifest-update-failed",
			"manifest-update-unsafe", "workspace-not-found", "manifest-missing", "knowledge-missing",
			"knowledge-invalid", "git-unavailable", "source-path-missing", "source-path-invalid",
			"source-path-not-found", "source-path-inaccessible", "source-not-directory",
			"source-not-git", "source-bare", "source-no-worktree", "source-not-git-root",
			"source-already-configured", "manifest-outdated",
		},
		"status":   {"manifest-invalid", "manifest-version-unsupported", "manifest-outdated"},
		"workflow": {"manifest-outdated"},
		"migrate": {
			"workspace-not-found", "manifest-missing", "manifest-invalid", "manifest-version-unsupported",
			"manifest-mixed", "migration-origin-present", "manifest-update-failed", "manifest-update-unsafe",
		},
		"origin": {
			"workspace-not-found", "manifest-missing", "manifest-invalid", "manifest-version-unsupported",
			"manifest-outdated", "manifest-update-failed", "manifest-update-unsafe", "git-unavailable",
			"repository-not-registered", "repository-invalid", "origin-not-found", "origin-ambiguous",
			"origin-unreadable", "origin-not-allowed",
		},
		"delegation": {
			"workspace-not-found", "workspace-invalid", "git-unavailable",
			"pipeline-not-found", "stage-not-found", "agent-not-found",
			"definition-invalid", "definition-not-neutral", "settings-unsafe",
			"settings-invalid", "settings-write-failed", "runtime-not-found",
			"runtime-invalid", "runtime-exists", "runtime-in-use",
			"runtime-model-required", "runtime-model-unsupported", "runtime-effort-unsupported", "runtime-effort-conflict",
			"runtime-unavailable", "runtime-blocked", "role-unbound",
			"access-mismatch", "nested-delegation", "repository-not-registered",
			"repository-unreadable", "reference-invalid", "task-invalid",
			"demand-invalid", "workspace-busy", "audit-unavailable",
			"audit-finalization-failed", "cerne-not-on-path", "cerne-path-unsupported",
			"chat-config-unsafe", "chat-config-invalid", "chat-config-modified",
			"chat-config-write-failed", "chat-installed-elsewhere", "authorization-missing", "retry-limit",
		},
		"restore": {
			"manifest-outdated", "origin-not-declared", "declared-origin-invalid",
			"restore-destinations-conflict", "restore-declined", "repository-clone-failed", "repository-invalid",
		},
		"unlink": {
			"repository-not-registered", "repository-not-removable", "manifest-invalid",
			"manifest-version-unsupported", "manifest-update-failed", "manifest-update-unsafe",
			"workspace-not-found", "manifest-missing", "manifest-outdated",
		},
	}
	for language, catalog := range failureCatalogs {
		for domain, codes := range domainCodes {
			for _, code := range codes {
				entry, ok := catalog[domain+"."+code]
				if !ok {
					t.Errorf("%s: %s.%s sem tradução", language, domain, code)
					continue
				}
				if entry.Cause == "" || entry.Correction == "" {
					t.Errorf("%s: %s.%s incompleto: %#v", language, domain, code, entry)
				}
			}
		}
	}
}

func TestRepositoryMessageKeysExistInBothLanguages(t *testing.T) {
	keys := []messageID{
		"repository.current", "repository.previous", "repository.new",
		"unlink.usage", "unlink.removed", "unlink.failure.default",
		"status.state.invalid", "completion.desc.unlink",
		messageUnlinkHelp,
	}
	for language := range messageCatalogs {
		messages := localizer{language: language}
		for _, key := range keys {
			if value, ok := messages.find(key); !ok || value == "" {
				t.Errorf("%s: mensagem %q ausente", language, key)
			}
		}
	}
}

func TestRuntimeHelpExplainsTheEffort(t *testing.T) {
	levels := strings.Join(delegation.EffortLevels, "|")
	for language, required := range map[localization.Language][]string{
		localization.English:          {"[--effort <" + levels + ">]", "Without --effort, the reasoning effort is medium", "gemini-4-hydrogen-high", "only when the command uses {effort}", "Declared commands without {effort}"},
		localization.PortugueseBrazil: {"[--effort <" + levels + ">]", "Sem --effort, o esforço é medium", "gemini-4-hydrogen-high", "quando o comando usa {effort}", "Comandos declarados sem {effort}"},
	} {
		help := strings.Join(strings.Fields(localizer{language: language}.text(messageRuntimeHelp)), " ")
		for _, text := range required {
			if !strings.Contains(help, text) {
				t.Errorf("%s: ajuda sem %q", language, text)
			}
		}
	}
}

// Nem todo runtime impede o que é proibido ao agente; a ajuda não pode prometer isso.
func TestDelegateHelpDoesNotPromiseToBlock(t *testing.T) {
	for language, texts := range map[localization.Language]struct{ heading, refused, required []string }{
		localization.English: {
			heading: []string{"\nEffects:\n", "\nAudit:\n"}, refused: []string{"cannot", "can never"},
			required: []string{"forbidden", "depends on the runtime", "afterwards", "at most two writes", "without being reverted", "not checked"},
		},
		localization.PortugueseBrazil: {
			heading: []string{"\nEfeitos:\n", "\nAuditoria:\n"}, refused: []string{"não pode", "nunca pode"},
			required: []string{"proibido", "depende do runtime", "ao final", "no máximo duas escritas", "sem ser revertida", "não são verificados"},
		},
	} {
		_, effects, _ := strings.Cut(localizer{language: language}.text(messageDelegateHelp), texts.heading[0])
		effects, _, found := strings.Cut(effects, texts.heading[1])
		if !found {
			t.Fatalf("%s: seção não encontrada", language)
		}
		effects = strings.Join(strings.Fields(effects), " ")
		for _, text := range texts.refused {
			if strings.Contains(effects, text) {
				t.Errorf("%s: promete um bloqueio com %q: %s", language, text, effects)
			}
		}
		for _, text := range texts.required {
			if !strings.Contains(effects, text) {
				t.Errorf("%s: sem %q: %s", language, text, effects)
			}
		}
	}
}
