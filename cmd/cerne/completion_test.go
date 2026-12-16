package main

import (
	"os"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/localization"
)

func TestCLICompletionHelp(t *testing.T) {
	binary := buildCLI(t)
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "completion", "--help")
	if status != 0 || stderr != "" ||
		!strings.Contains(stdout, "cerne completion <bash|zsh>") ||
		!strings.Contains(stdout, `eval "$(cerne completion bash)"`) ||
		!strings.Contains(stdout, `eval "$(cerne completion zsh)"`) {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
}

func TestCLIGlobalHelpListsCompletion(t *testing.T) {
	binary := buildCLI(t)
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "--help")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "completion") {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
}

func runBashCompletion(t *testing.T, compWords string) []string {
	t.Helper()
	return runBashCompletionAt(t, compWords, 1)
}

func runBashCompletionAt(t *testing.T, compWords string, cword int) []string {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash não está disponível")
	}
	script := bashCompletionScriptText() + "\n" +
		"COMP_WORDS=(" + compWords + ")\n" +
		"COMP_CWORD=" + strconv.Itoa(cword) + "\n" +
		"_cerne_completions\n" +
		`printf '%s\n' "${COMPREPLY[@]}"` + "\n"
	out, err := exec.Command("bash", "-c", script).Output()
	if err != nil {
		t.Fatalf("bash -c: %v", err)
	}
	var result []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line != "" {
			result = append(result, line)
		}
	}
	sort.Strings(result)
	return result
}

func TestBashCompletionSuggestsSubcommands(t *testing.T) {
	want := strings.Fields(completionSubcommands)
	sort.Strings(want)

	got := runBashCompletion(t, `cerne ""`)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("cerne <TAB> = %v, want %v", got, want)
	}
	for _, global := range []string{"--help", "--version", "--lang"} {
		for _, suggestion := range got {
			if suggestion == global {
				t.Fatalf("cerne <TAB> suggested global flag %q, want only subcommands (FR-007)", global)
			}
		}
	}

	gotPrefix := runBashCompletion(t, "cerne do")
	if len(gotPrefix) != 1 || gotPrefix[0] != "doctor" {
		t.Fatalf("cerne do<TAB> = %v, want [doctor]", gotPrefix)
	}
	for _, name := range []string{"triage", "pipeline", "runtime", "delegate"} {
		if !slices.Contains(got, name) {
			t.Errorf("cerne <TAB> = %v, want %q", got, name)
		}
	}
}

func TestBashCompletionSuggestsSetupOptions(t *testing.T) {
	got := runBashCompletionAt(t, `cerne setup --`, 2)
	if !slices.Contains(got, "--plain") || !slices.Contains(got, "--help") {
		t.Fatalf("setup options = %v", got)
	}
}

func TestBashCompletionSuggestsWorkflowProviderAndRuntime(t *testing.T) {
	for _, test := range []struct {
		words string
		index int
		want  []string
	}{
		{`cerne workflow setup --p`, 3, []string{"--provider"}},
		{`cerne workflow setup --provider ""`, 4, []string{"openspec", "speckit"}},
		{`cerne workflow setup --runtime ""`, 4, []string{"claude", "codex"}},
		{`cerne workflow setup --provider speckit --runtime ""`, 6, []string{"claude", "codex"}},
	} {
		got := runBashCompletionAt(t, test.words, test.index)
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: got %v, want %v", test.words, got, test.want)
		}
	}
}

func TestBashCompletionSuggestsSecondLevelActions(t *testing.T) {
	cases := map[string][]string{
		"cerne config":   {"get", "set", "unset"},
		"cerne skill":    {"install"},
		"cerne workflow": {"setup"},
		"cerne git":      {"inspect"},
		"cerne origin":   {"set", "unset"},
		"cerne triage":   {"install", "uninstall", "on", "off", "accept", "status"},
		"cerne pipeline": {"list", "show", "role", "validate"},
		"cerne runtime":  {"list", "models", "set", "unset", "add", "remove", "block", "unblock"},
		"cerne delegate": {"read", "write"},
	}
	for compWords, want := range cases {
		sort.Strings(want)
		t.Run(compWords, func(t *testing.T) {
			got := runBashCompletionAt(t, compWords, 2)
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Fatalf("%s <TAB> = %v, want %v", compWords, got, want)
			}
		})
	}

	// Commands without a fixed second-level vocabulary (free-form arguments) suggest nothing.
	for _, compWords := range []string{"cerne doctor", "cerne status", "cerne init", "cerne link", "cerne migrate"} {
		t.Run(compWords+" (no action)", func(t *testing.T) {
			got := runBashCompletionAt(t, compWords, 2)
			if len(got) != 0 {
				t.Fatalf("%s <TAB> = %v, want no suggestions", compWords, got)
			}
		})
	}
}

func TestBashCompletionSuggestsThirdAndFourthLevelValues(t *testing.T) {
	cases := []struct {
		compWords string
		cword     int
		want      []string
	}{
		{"cerne config set", 3, []string{"language"}},
		{"cerne config get", 3, []string{"language"}},
		{"cerne config unset", 3, []string{"language"}},
		{"cerne origin set", 3, []string{"source"}},
		{"cerne origin unset", 3, []string{"source"}},
		{"cerne skill install", 3, []string{"claude", "codex", "antigravity", "--global"}},
		{"cerne skill install codex", 4, []string{"cerne-context", "cerne-git-workflow", "cerne-product-discovery", "repo-polish", "ponytail", "--global"}},
		{"cerne skill install claude", 4, []string{"cerne-context", "cerne-git-workflow", "cerne-product-discovery", "repo-polish", "ponytail", "--global"}},
		{"cerne skill install antigravity", 4, []string{"cerne-git-workflow", "repo-polish", "ponytail", "--global"}},
		{"cerne workflow setup --runtime", 4, []string{"claude", "codex"}},
		{"cerne git inspect --runtime", 4, []string{"claude", "codex", "antigravity"}},
		{"cerne triage install", 3, []string{"claude", "codex"}},
		{"cerne triage uninstall", 3, []string{"claude", "codex"}},
		{"cerne pipeline show", 3, []string{"question", "fix", "improvement", "idea"}},
		{"cerne pipeline role", 3, []string{"advisor", "analyst", "implementer", "reviewer"}},
		{"cerne runtime set", 3, []string{"advisor", "analyst", "implementer", "reviewer"}},
		{"cerne runtime unset", 3, []string{"advisor", "analyst", "implementer", "reviewer"}},
		{"cerne runtime block", 3, []string{"claude", "codex", "antigravity"}},
		{"cerne runtime models", 3, []string{"claude", "codex", "antigravity"}},
		{"cerne runtime unblock", 3, []string{"claude", "codex", "antigravity"}},
		{"cerne runtime set analyst", 4, []string{"claude", "codex", "antigravity"}},
		{"cerne runtime set my-role", 4, []string{"claude", "codex", "antigravity"}},
	}
	for _, c := range cases {
		want := append([]string(nil), c.want...)
		sort.Strings(want)
		t.Run(c.compWords, func(t *testing.T) {
			got := runBashCompletionAt(t, c.compWords, c.cword)
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Fatalf("%s <TAB> (cword=%d) = %v, want %v", c.compWords, c.cword, got, want)
			}
		})
	}

	// Commands without a fixed third/fourth-level vocabulary suggest nothing at that position.
	for _, c := range []struct {
		compWords string
		cword     int
	}{
		{"cerne doctor", 2},
		{"cerne skill install unknown-agent", 4},
		{"cerne triage on", 3},
		{"cerne triage hook", 3},
		{"cerne pipeline list", 3},
		{"cerne runtime add", 3},
		{"cerne runtime remove", 3},
		{"cerne runtime unset analyst", 4},
		{"cerne runtime block codex", 4},
		{"cerne delegate read", 3},
	} {
		t.Run(c.compWords+" (no value)", func(t *testing.T) {
			got := runBashCompletionAt(t, c.compWords, c.cword)
			if len(got) != 0 {
				t.Fatalf("%s <TAB> = %v, want no suggestions", c.compWords, got)
			}
		})
	}
}

func TestZshCompletionSuggestsOriginSource(t *testing.T) {
	for language, description := range map[localization.Language]string{
		localization.English:          "Main repository",
		localization.PortugueseBrazil: "Repositório principal",
	} {
		script := zshCompletionScriptText(localizer{language: language})
		_, third, _ := strings.Cut(script, "CURRENT == 4")
		third, _, _ = strings.Cut(third, "CURRENT == 5")
		want := `"origin set"|"origin unset") values=(
      'source:` + description + `'
      ) ;;`
		if !strings.Contains(third, want) {
			t.Errorf("%s: missing third-level completion %q", language, want)
		}
	}
}

// Não depende de zsh instalado: confere a posição, as palavras e as descrições no script gerado.
func TestZshCompletionSuggestsTriageValues(t *testing.T) {
	for language := range messageCatalogs {
		messages := localizer{language: language}
		script := zshCompletionScriptText(messages)
		first, rest, _ := strings.Cut(script, "CURRENT == 3")
		second, rest, _ := strings.Cut(rest, "CURRENT == 4")
		third, fourth, _ := strings.Cut(rest, "CURRENT == 5")
		for _, c := range []struct {
			name, section, opening, prefix string
			words                          []string
		}{
			{"first", first, "subcommands=(", "", []string{"triage", "pipeline", "runtime", "delegate"}},
			{"triage", second, "triage) actions=(", "triage.", []string{"install", "uninstall", "on", "off", "accept", "status"}},
			{"pipeline", second, "pipeline) actions=(", "pipeline.", []string{"list", "show", "role", "validate"}},
			{"runtime", second, "runtime) actions=(", "runtime.", []string{"list", "models", "set", "unset", "add", "remove", "block", "unblock"}},
			{"delegate", second, "delegate) actions=(", "delegate.", []string{"read", "write"}},
			{"chats", third, `"triage install"|"triage uninstall") values=(`, "agent.", []string{"claude", "codex"}},
			{"flows", third, `"pipeline show") values=(`, "flow.", []string{"question", "fix", "improvement", "idea"}},
			{"roles", third, `"pipeline role"|"runtime set"|"runtime unset") values=(`, "role.", []string{"advisor", "analyst", "implementer", "reviewer"}},
			{"blocked", third, `"runtime block"|"runtime unblock"|"runtime models") values=(`, "agent.", []string{"codex", "claude", "antigravity"}},
			{"bound", fourth, "${words[2]} == runtime && ${words[3]} == set ]]; then\n      values=(", "agent.", []string{"codex", "claude", "antigravity"}},
		} {
			_, block, found := strings.Cut(c.section, c.opening)
			block, _, _ = strings.Cut(block, "\n      )")
			if c.name == "first" {
				block, _, _ = strings.Cut(block, "\n    )")
			} else if got := strings.Count(block, "\n"); got != len(c.words) {
				t.Errorf("%s: %s has %d items, want %v", language, c.name, got, c.words)
			}
			if !found {
				t.Errorf("%s: %s: missing %q", language, c.name, c.opening)
			}
			for _, word := range c.words {
				description, ok := messages.find(messageID("completion.desc." + c.prefix + word))
				if !ok || !strings.Contains(block, "'"+word+":"+strings.ReplaceAll(description, "'", `'\''`)+"'") {
					t.Errorf("%s: %s: missing %q with its description", language, c.name, word)
				}
			}
		}
		if strings.Contains(script, "'hook:") {
			t.Errorf("%s: suggests the internal command triage hook", language)
		}
	}
}

// A completion não lê arquivos: os fluxos e papéis iniciais são repetidos nela e precisam acompanhar
// internal/delegation.
func TestCompletionMatchesBuiltinDefinitions(t *testing.T) {
	definitions, err := delegation.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		items []completionItem
		want  []string
	}{
		{flowCompletionItems, definitions.PipelineIDs()},
		{roleCompletionItems, definitions.AgentIDs()},
	} {
		got := strings.Fields(completionNames(c.items))
		sort.Strings(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("completion = %v, want the built-in %v", got, c.want)
		}
	}
}

func TestZshCompletionContainsSubcommandsAndIsValidSyntax(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh não está disponível")
	}
	script := zshCompletionScriptText(localizer{language: localization.Default})
	for _, name := range strings.Fields(completionSubcommands) {
		if !strings.Contains(script, name) {
			t.Errorf("zshCompletionScriptText não contém o subcomando %q", name)
		}
	}
	for _, global := range []string{"--help", "--version", "--lang"} {
		if strings.Contains(script, global) {
			t.Errorf("zshCompletionScriptText contém a flag global %q, quer só subcomandos (FR-007)", global)
		}
	}
	if !strings.Contains(script, "CURRENT == 2") {
		t.Error(`zshCompletionScriptText não restringe a sugestão à primeira palavra (esperado "CURRENT == 2"); sem isso, "cerne <subcomando> <TAB>" volta a sugerir os subcomandos principais`)
	}
	for _, action := range []string{"set", "get", "unset", "install", "setup", "inspect"} {
		if !strings.Contains(script, action) {
			t.Errorf("zshCompletionScriptText não contém a ação de segundo nível %q", action)
		}
	}
	for _, value := range []string{"language", "codex", "claude", "antigravity",
		"cerne-context", "cerne-product-discovery", "cerne-git-workflow", "repo-polish", "ponytail"} {
		if !strings.Contains(script, value) {
			t.Errorf("zshCompletionScriptText não contém o valor de terceiro/quarto nível %q", value)
		}
	}
	if !strings.Contains(script, "CURRENT == 4") || !strings.Contains(script, "CURRENT == 5") {
		t.Error(`zshCompletionScriptText não cobre CURRENT == 4 / CURRENT == 5 (terceiro e quarto nível)`)
	}
	if !strings.Contains(script, "--runtime") {
		t.Error(`zshCompletionScriptText não detecta a flag "--runtime" para completar o agente`)
	}
	for _, desc := range []string{"Creates a Cerne workspace", "Saves the language preference",
		"Codex agent runtime", "Safe Git inspection skill"} {
		if !strings.Contains(script, desc) {
			t.Errorf("zshCompletionScriptText não contém a descrição %q (usada pelo _describe para o item selecionado)", desc)
		}
	}

	file, err := os.CreateTemp(t.TempDir(), "cerne-completion-*.zsh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(script); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("zsh", "-n", file.Name()).CombinedOutput(); err != nil {
		t.Fatalf("zsh -n reportou erro de sintaxe: %v\n%s", err, out)
	}
}

// Não depende de zsh instalado: um apóstrofo sem escape na descrição fecha a string do script.
func TestZshDescriptionsEscapeApostrophes(t *testing.T) {
	got := zshDescribeEntry(completionItem{"origin", "completion.desc.origin"}, localizer{language: localization.English})
	want := `      'origin:Declares or removes a repository'\''s Git origin'`
	if got != want {
		t.Fatalf("zshDescribeEntry = %q, want %q", got, want)
	}
}

func TestZshCompletionLoadsWithoutPriorCompinit(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh não está disponível")
	}
	// -f evita carregar rc files, simulando uma sessão onde compinit ainda não rodou —
	// sem o guard em zshCompletionScriptText, "compdef" não existe e o source falha.
	script := zshCompletionScriptText(localizer{language: localization.Default}) + "\nwhence -w _cerne\n"
	out, err := exec.Command("zsh", "-f", "-c", script).CombinedOutput()
	if err != nil {
		t.Fatalf("zsh -f -c falhou ao carregar o script sem compinit prévio: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "_cerne: function") {
		t.Fatalf("_cerne não foi definida como função após carregar o script:\n%s", out)
	}
}

func TestCLICompletionBashNoSideEffectsOutsideWorkspace(t *testing.T) {
	binary := buildCLI(t)
	home := t.TempDir()
	before, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	env := replaceEnvironment(portugueseTestEnvironment(), "HOME", home)
	status, stdout, stderr := executeCLI(t, binary, dir, env, "completion", "bash")
	if status != 0 || stdout == "" || stderr != "" {
		t.Fatalf("status = %d\nstdout empty = %v\nstderr = %q", status, stdout == "", stderr)
	}
	after, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("HOME ganhou arquivo(s) novo(s): antes=%v depois=%v", before, after)
	}
}

func TestCLICompletionInvalidUsage(t *testing.T) {
	binary := buildCLI(t)
	expected := "erro: shell inválido\nuso: cerne completion <bash|zsh>\n"

	cases := map[string][]string{
		"sem argumento":      {"completion"},
		"shell desconhecido": {"completion", "fish"},
		"argumentos extras":  {"completion", "bash", "extra"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, args...)
			if status != 2 || stdout != "" || stderr != expected {
				t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
			}
		})
	}
}

func TestCLICompletionIncludesUnlink(t *testing.T) {
	binary := buildCLI(t)
	for _, shell := range []string{"bash", "zsh"} {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "completion", shell)
		if status != 0 || stderr != "" || !strings.Contains(stdout, "unlink") {
			t.Fatalf("%s: status = %d stderr = %q stdout não contém unlink", shell, status, stderr)
		}
	}
}
