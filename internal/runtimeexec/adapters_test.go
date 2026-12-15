package runtimeexec

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

type fakeEcho struct {
	Args, Modes                       []string
	Task, Content, Delegation, Effort string
}

func runEcho(t *testing.T, name string, command []string, request Request) fakeEcho {
	t.Helper()
	result, err := Run(context.Background(), name, command, request)
	if err != nil {
		t.Fatal(err)
	}
	var got fakeEcho
	if err := json.Unmarshal([]byte(result.Output), &got); err != nil {
		t.Fatalf("%v: %q", err, result.Output)
	}
	return got
}

// isolateTemp aponta o diretório temporário para um lugar vazio, para conferir o que sobra nele.
func isolateTemp(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
}

func expectEmpty(t *testing.T, dir string) {
	t.Helper()
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("sobras em %s: %v, %v", dir, entries, err)
	}
}

func TestGeminiArguments(t *testing.T) {
	repository, reference, comma := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "a,b")
	if err := os.Mkdir(comma, 0o700); err != nil {
		t.Fatal(err)
	}
	file, second := filepath.Join(reference, "file.md"), filepath.Join(reference, "second.md")
	for _, path := range []string{file, second, filepath.Join(comma, "file.md")} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	base := func(mode string, extra ...string) []string {
		return append([]string{"-p", geminiPrompt, "--output-format", "json", "--approval-mode", mode}, extra...)
	}
	for name, test := range map[string]struct {
		request Request
		want    []string
	}{
		"leitura":         {Request{}, base("default")},
		"escrita":         {Request{Write: true}, base("auto_edit")},
		"modelo":          {Request{Model: "any/model"}, base("default", "-m", "any/model")},
		"diretório":       {Request{References: []string{reference}}, base("default", "--include-directories", reference)},
		"arquivo":         {Request{References: []string{file}}, base("default", "--include-directories", reference)},
		"mesmo diretório": {Request{References: []string{file, reference, second}}, base("default", "--include-directories", reference)},
		"vírgula":         {Request{References: []string{comma, filepath.Join(comma, "file.md"), reference}}, base("default", "--include-directories", reference)},
		"tudo": {Request{Write: true, Model: "m", References: []string{reference, filepath.Dir(comma)}},
			base("auto_edit", "-m", "m", "--include-directories", reference, "--include-directories", filepath.Dir(comma))},
	} {
		t.Run(name, func(t *testing.T) {
			installFake(t, "gemini", "echo")
			test.request.Repository, test.request.Task = repository, "linha 1\n\"linha\" $2"
			got := runEcho(t, "gemini", nil, test.request)
			if !slices.Equal(got.Args, test.want) || got.Task != test.request.Task || got.Delegation != "1" {
				t.Fatalf("recebido = %#v", got)
			}
			for _, refused := range []string{"plan", "yolo", "--yolo", "-y", "--skip-trust"} {
				if slices.Contains(got.Args, refused) {
					t.Errorf("argumento proibido %q", refused)
				}
			}
		})
	}
}

func TestGeminiParse(t *testing.T) {
	for name, test := range map[string]struct{ output, want, failure string }{
		"sucesso":      {`{"response":"ok","stats":{}}`, "ok", ""},
		"erro nulo":    {`{"response":"ok","error":null}`, "ok", ""},
		"erro":         {"{\"error\": {\n\"message\": \"sem cota\" }}", `{"message":"sem cota"}`, `{"message":"sem cota"}`},
		"erro longo":   {`{"error":{"m":"` + strings.Repeat("é", 5000) + `"}}`, "", "éé"},
		"com ambos":    {`{"response":"parcial","error":{"code":1}}`, "parcial", `{"code":1}`},
		"malformada":   {"not json", "", ErrNoResult.Error()},
		"outro tipo":   {`{"response":1}`, "", ErrNoResult.Error()},
		"vazia":        {"", "", ErrNoResult.Error()},
		"sem resposta": {`{"stats":{}}`, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			output, err := gemini.parse([]byte(test.output))
			if name != "erro longo" && output != test.want {
				t.Errorf("resposta = %q", output)
			}
			if (err != nil) != (test.failure != "") || err != nil && !strings.Contains(err.Error(), test.failure) {
				t.Errorf("erro = %v", err)
			}
			if err != nil && len([]rune(err.Error())) > maxDiagnostic+100 {
				t.Errorf("erro não foi encurtado: %d", len(err.Error()))
			}
		})
	}
}

func TestDeclaredCommandArguments(t *testing.T) {
	parent := t.TempDir()
	// O caminho contém o texto de outro marcador e caracteres que um shell interpretaria.
	repository := filepath.Join(parent, "{model} $HOME;`x`'&")
	if err := os.Mkdir(repository, 0o700); err != nil {
		t.Fatal(err)
	}
	task := "{model} $(touch x); \"a\" 'b' | c\n"
	for name, test := range map[string]struct {
		model           string
		arguments, want []string
	}{
		"modelo":               {"m 1", []string{"--model", "{model}"}, []string{"--model", "m 1"}},
		"repositório":          {"", []string{"{repository}"}, []string{repository}},
		"dentro do argumento":  {"m", []string{"--x={model}:{repository}/y"}, []string{"--x=m:" + repository + "/y"}},
		"repetido":             {"m", []string{"{model}{model}", "{model}"}, []string{"mm", "m"}},
		"desconhecido":         {"", []string{"{other}", "{Model}", "{}", "{model"}, []string{"{other}", "{Model}", "{}", "{model"}},
		"valor não se expande": {"{repository}", []string{"{model}", "{repository}"}, []string{"{repository}", repository}},
		"sem shell":            {"", []string{"$HOME", "a;b", "*", ""}, []string{"$HOME", "a;b", "*", ""}},
	} {
		t.Run(name, func(t *testing.T) {
			installFake(t, "tool", "echo")
			got := runEcho(t, "mine", append([]string{"tool"}, test.arguments...), Request{Repository: repository, Task: task, Model: test.model})
			if !slices.Equal(got.Args, test.want) || got.Task != task || got.Delegation != "1" {
				t.Fatalf("recebido = %#v", got)
			}
		})
	}
	if entries, _ := os.ReadDir(repository); len(entries) != 0 {
		t.Fatalf("repositório alterado: %v", entries)
	}
	if want := []string{LimitReads, LimitShellWrites}; !slices.Equal(Limits("mine", []string{"tool"}, false), want) || !slices.Equal(Limits("mine", []string{"tool"}, true), want) {
		t.Error("limites do runtime declarado")
	}
}

func TestDeclaredCommandEffort(t *testing.T) {
	installFake(t, "tool", "echo")
	// Uma única passagem: o valor de um marcador não é expandido por outro.
	command := []string{"tool", "--e={effort}", "{model}", "{effort}{effort}"}
	got := runEcho(t, "mine", command, Request{Repository: t.TempDir(), Model: "{effort}", Effort: "low"})
	if want := []string{"--e=low", "{effort}", "lowlow"}; !slices.Equal(got.Args, want) {
		t.Errorf("argumentos = %v", got.Args)
	}
}

func TestEffortIsRefusedBeforeStarting(t *testing.T) {
	for name, command := range map[string][]string{"gemini": nil, "mine": {"mine", "x"}} {
		for _, write := range []bool{false, true} {
			installFake(t, name, "echo")
			result, err := Run(context.Background(), name, command, Request{Repository: t.TempDir(), Effort: "high", Write: write})
			if !errors.Is(err, ErrEffortUnsupported) || err.Error() != "runtime-effort-unsupported" || result != (Result{}) {
				t.Errorf("%s: %#v, %v", name, result, err)
			}
		}
	}
}

func TestDeclaredCommandTaskFile(t *testing.T) {
	repository, temp := t.TempDir(), t.TempDir()
	installFake(t, "tool", "file")
	isolateTemp(t, temp)
	request := Request{Repository: repository, Task: "linha 1\n{model} $(x) é\n"}
	got := runEcho(t, "mine", []string{"tool", "--file", "{task_file}"}, request)
	if got.Content != request.Task || got.Task != "" || len(got.Args) != 2 {
		t.Fatalf("recebido = %#v", got)
	}
	if path := got.Args[1]; !filepath.IsAbs(path) || !strings.HasPrefix(path, temp) || strings.HasPrefix(path, repository) {
		t.Errorf("arquivo da tarefa em %q", path)
	}
	if runtime.GOOS != "windows" && !slices.Equal(got.Modes, []string{"-rw-------", "-rwx------"}) {
		t.Errorf("permissões = %v", got.Modes)
	}
	expectEmpty(t, temp)

	t.Setenv("FAKE_RUNTIME", "error")
	if result, err := Run(context.Background(), "mine", []string{"tool", "{task_file}"}, request); err == nil || !strings.HasSuffix(result.Diagnostic, "sem cota") {
		t.Errorf("falha: %v", err)
	}
	expectEmpty(t, temp)
	t.Setenv("FAKE_RUNTIME", "empty")
	if _, err := Run(context.Background(), "mine", []string{"tool", "{task_file}"}, request); !errors.Is(err, ErrNoResult) {
		t.Errorf("vazio: %v", err)
	}
	expectEmpty(t, temp)
}

func TestDeclaredCommandRemovesTaskFileWhenStopped(t *testing.T) {
	for name, stop := range map[string]func() (context.Context, context.CancelFunc){
		"tempo esgotado": func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), time.Second)
		},
		"interrupção": func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(time.Second, cancel)
			return ctx, cancel
		},
	} {
		t.Run(name, func(t *testing.T) {
			temp, heartbeat := t.TempDir(), filepath.Join(t.TempDir(), "heartbeat")
			installFake(t, "tool", "tree")
			isolateTemp(t, temp)
			t.Setenv("FAKE_HEARTBEAT", heartbeat)
			ctx, cancel := stop()
			defer cancel()
			if _, err := Run(ctx, "mine", []string{"tool", "{task_file}"}, Request{Repository: t.TempDir(), Task: "x"}); err == nil || !errors.Is(err, ctx.Err()) {
				t.Fatalf("erro = %v", err)
			}
			if _, err := os.Stat(heartbeat); err != nil {
				t.Fatalf("agente não chegou a iniciar: %v", err)
			}
			expectEmpty(t, temp)
		})
	}
}

func TestDeclaredCommandRefusesTaskFileInsideTheRepository(t *testing.T) {
	repository := t.TempDir()
	temp := filepath.Join(repository, "tmp")
	if err := os.Mkdir(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	installFake(t, "tool", "file")
	isolateTemp(t, temp)
	if result, err := Run(context.Background(), "mine", []string{"tool", "{task_file}"}, Request{Repository: repository, Task: "x"}); err == nil || result != (Result{}) {
		t.Errorf("executado: %#v", result)
	}
	expectEmpty(t, temp)
}

func TestDeclaredExecutable(t *testing.T) {
	installFake(t, "tool", "echo")
	file := "tool"
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	dir := os.Getenv("PATH")
	absolute := filepath.Join(dir, file)
	for _, executable := range []string{"tool", absolute} {
		if command := []string{executable}; !Available("mine", command) {
			t.Errorf("%q indisponível", executable)
		} else {
			runEcho(t, "mine", command, Request{Repository: t.TempDir()})
		}
	}
	// O arquivo existe no diretório atual, mas só um nome do PATH ou um caminho absoluto pode ser usado.
	t.Chdir(filepath.Dir(dir))
	relative := filepath.Join(filepath.Base(dir), file)
	for _, command := range [][]string{{relative}, {"." + string(filepath.Separator) + relative}, {"absent"}, {filepath.Join(dir, "absent")}, {"{repository}"}, {""}, {}, nil} {
		if Available("mine", command) {
			t.Errorf("%q disponível", command)
		}
		if _, err := Run(context.Background(), "mine", command, Request{Repository: t.TempDir()}); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%q: %v", command, err)
		}
	}
}

func TestDeclaredModelRulesBeforeStarting(t *testing.T) {
	installFake(t, "tool", "echo")
	for _, test := range []struct {
		command []string
		model   string
		want    error
	}{
		{[]string{"tool", "--m={model}"}, "", ErrModelRequired},
		{[]string{"tool"}, "m", ErrModelUnsupported},
	} {
		if result, err := Run(context.Background(), "mine", test.command, Request{Repository: t.TempDir(), Model: test.model}); !errors.Is(err, test.want) || result != (Result{}) {
			t.Errorf("%v: %#v, %v", test.command, result, err)
		}
	}
}

func TestBuiltinNameIgnoresDeclaredCommand(t *testing.T) {
	installFake(t, "codex", "echo")
	declared := []string{"absent", "{model}"}
	if !Available("codex", declared) || !slices.Equal(Limits("codex", declared, true), []string{LimitReads}) {
		t.Error("o comando declarado substituiu o adaptador pronto")
	}
	if got := runEcho(t, "codex", declared, Request{Repository: t.TempDir(), Task: "x"}); got.Args[0] != "exec" {
		t.Errorf("argumentos = %v", got.Args)
	}
}
