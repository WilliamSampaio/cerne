package runtimeexec

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// TestMain transforma o binário de teste no agente simulado, para funcionar nos três sistemas.
func TestMain(m *testing.M) {
	if mode := os.Getenv("FAKE_RUNTIME"); mode != "" {
		fakeRuntime(mode)
		return
	}
	os.Exit(m.Run())
}

func fakeRuntime(mode string) {
	task, _ := io.ReadAll(os.Stdin)
	switch mode {
	case "models":
		if os.Getenv(DelegationVariable) != "1" {
			os.Exit(4)
		}
		entries, _ := os.ReadDir(".")
		if len(entries) != 0 {
			os.Exit(5)
		}
		switch strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") {
		case "codex":
			if strings.Join(os.Args[1:], " ") != "debug models" || len(task) != 0 {
				os.Exit(6)
			}
			fmt.Println(`{"models":[{"slug":"gpt-6-sol","display_name":"GPT-6-Sol","visibility":"list"},{"slug":"hidden","visibility":"hide"}]}`)
		case "claude":
			if !strings.Contains(strings.Join(os.Args[1:], " "), "--setting-sources user") || string(task) != "{\"type\":\"control_request\",\"request_id\":\"1\",\"request\":{\"subtype\":\"initialize\"}}\n" {
				os.Exit(6)
			}
			fmt.Println(`{"type":"system"}`)
			fmt.Println(`{"type":"control_response","response":{"subtype":"success","request_id":"1","response":{"models":[{"value":"default","resolvedModel":"claude-opus-5-5","displayName":"Default (recommended)"},{"value":"-bad","displayName":"bad"}],"account":{"email":"secret@example.invalid"}}}}`)
		case "agy":
			if strings.Join(os.Args[1:], " ") != "models" || len(task) != 0 {
				os.Exit(6)
			}
			fmt.Fprintln(os.Stderr, "secret@example.invalid")
			fmt.Print("gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)\r\n")
		}
	case "models-error":
		fmt.Fprintln(os.Stderr, "secret@example.invalid")
		fmt.Println(`{"account":{"email":"secret@example.invalid"}}`)
		os.Exit(1)
	case "models-large":
		fmt.Print(`{"models":[{"slug":"` + strings.Repeat("x", maxOutput) + `"}]}`)
	case "echo":
		data, _ := json.Marshal(map[string]any{"args": os.Args[1:], "task": string(task), "delegation": os.Getenv(DelegationVariable), "effort": os.Getenv("CLAUDE_CODE_EFFORT_LEVEL")})
		if os.Getenv("FAKE_CLAUDE") != "" {
			data, _ = json.Marshal(map[string]any{"is_error": false, "result": string(data)})
		}
		if os.Getenv("FAKE_AGY") != "" {
			data, _ = json.Marshal(map[string]any{"event": "result", "result": map[string]any{"status": "SUCCESS", "response": string(data)}})
		}
		if os.Getenv("FAKE_CODEX") != "" {
			data, _ = json.Marshal(map[string]any{"type": "item.completed", "item": map[string]any{"type": "agent_message", "text": string(data)}})
		}
		fmt.Println(string(data))
	case "file":
		// O último argumento é o arquivo da tarefa.
		path := os.Args[len(os.Args)-1]
		content, _ := os.ReadFile(path)
		modes := []string{}
		for _, item := range []string{path, filepath.Dir(path)} {
			if info, err := os.Stat(item); err == nil {
				modes = append(modes, info.Mode().Perm().String())
			}
		}
		data, _ := json.Marshal(map[string]any{"args": os.Args[1:], "task": string(task), "content": string(content), "modes": modes})
		fmt.Println(string(data))
	case "error":
		if os.Getenv("FAKE_CODEX") != "" {
			fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1}}`)
			fmt.Println(`{"type":"turn.failed","error":{"message":"limite atingido"}}`)
		}
		fmt.Println(`{"is_error":true,"result":"limite atingido"}`)
		fmt.Fprintln(os.Stderr, strings.Repeat("x", 5000)+"sem cota")
		os.Exit(3)
	case "warning":
		fmt.Println(`{"type":"error","message":"stream reconnected"}`)
		fmt.Println(`{"type":"item.completed","item":{"type":"agent_message","text":"answer"}}`)
		fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":3,"output_tokens":2}}`)
	case "partial":
		fmt.Println(`{"type":"item.completed","item":{"type":"agent_message","text":"partial"}}`)
		fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":3,"output_tokens":2}}`)
		fmt.Fprintln(os.Stderr, "working")
		time.Sleep(time.Minute)
	case "empty":
	case "exit":
		if message := os.Getenv("FAKE_STDERR"); message != "" {
			fmt.Fprintln(os.Stderr, message)
		}
		os.Exit(1)
	case "invalid":
		fmt.Println("not json")
	case "large":
		for range 300 {
			fmt.Println(`{"type":"item.completed","item":{"type":"command_execution","text":"` + strings.Repeat("y", 64<<10) + `"}}`)
		}
		fmt.Println(`{"type":"item.completed","item":{"type":"agent_message","text":"late"}}`)
	case "antigravity-large":
		for range 300 {
			fmt.Println(`{"event":"step_update","text":"` + strings.Repeat("y", 64<<10) + `"}`)
		}
		fmt.Println(`{"event":"result","result":{"status":"SUCCESS","response":"late"}}`)
	case "tree", "models-tree":
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), "FAKE_RUNTIME=heartbeat")
		child.Stdout = os.Stdout
		_ = child.Start()
		time.Sleep(time.Minute)
	case "heartbeat":
		for {
			_ = os.WriteFile(os.Getenv("FAKE_HEARTBEAT"), []byte(time.Now().String()), 0o600)
			time.Sleep(20 * time.Millisecond)
		}
	}
}

func installFake(t *testing.T, name, mode string) {
	t.Helper()
	if name == "antigravity" {
		name = "agy"
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, name)
	if runtime.GOOS == "windows" {
		target += ".exe"
	}
	// No Windows, o binário de teste em execução impede a remoção do link durante a limpeza.
	if runtime.GOOS == "windows" || os.Link(self, target) != nil {
		data, err := os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, data, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	t.Setenv("FAKE_RUNTIME", mode)
	if name == "claude" || name == "agy" {
		t.Setenv("FAKE_"+strings.ToUpper(name), "1")
	}
	if name == "codex" {
		t.Setenv("FAKE_CODEX", "1")
	}
}

func TestRunPassesTaskModelEffortAndLimits(t *testing.T) {
	repository, reference := t.TempDir(), t.TempDir()
	request := Request{Repository: repository, Task: "linha 1\n\"linha\" $2", Model: "any/model", Effort: "high", References: []string{reference}}
	for name, want := range map[string][]string{
		"codex": {"exec", "--json", "--ephemeral", "--color", "never", "-C", repository, "-s", "read-only", "-m", "any/model", "-c", "model_reasoning_effort=high", "-"},
		"claude": {"-p", "--no-session-persistence", "--strict-mcp-config", "--permission-mode", "dontAsk", "--tools", "Read,Grep,Glob",
			"--allowedTools", "Read(" + claudePath(reference) + ")", "--system-prompt", claudeReadPrompt, "--model", "any/model", "--effort", "high", "--output-format", "stream-json", "--verbose"},
	} {
		t.Run(name, func(t *testing.T) {
			installFake(t, name, "echo")
			result, err := Run(context.Background(), name, nil, request)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Args             []string
				Task, Delegation string
			}
			if err := json.Unmarshal([]byte(result.Output), &got); err != nil {
				t.Fatalf("%v: %q", err, result.Output)
			}
			if !slices.Equal(got.Args, want) || got.Task != request.Task || got.Delegation != "1" {
				t.Fatalf("recebido = %#v", got)
			}
		})
	}
}

// A variável prevalece sobre --effort no Claude, então um valor herdado mudaria o nível escolhido.
func TestClaudeEffortVariable(t *testing.T) {
	for _, test := range []struct {
		name, inherited, effort, want string
		command                       []string
	}{
		{"claude", "", "high", "high", nil},
		{"claude", "low", "high", "high", nil},
		{"codex", "", "high", "", nil},
		{"codex", "low", "high", "low", nil},
		{"antigravity", "", "", "", nil},
		{"mine", "", "high", "", []string{"mine", "{effort}"}},
	} {
		for _, write := range []bool{false, true} {
			t.Setenv("CLAUDE_CODE_EFFORT_LEVEL", test.inherited)
			if test.inherited == "" {
				os.Unsetenv("CLAUDE_CODE_EFFORT_LEVEL")
			}
			installFake(t, test.name, "echo")
			if test.name != "claude" {
				os.Unsetenv("FAKE_CLAUDE")
			}
			if test.name != "antigravity" {
				os.Unsetenv("FAKE_AGY")
			}
			if test.name != "codex" {
				os.Unsetenv("FAKE_CODEX")
			}
			got := runEcho(t, test.name, test.command, Request{Repository: t.TempDir(), Task: "x", Effort: test.effort, Write: write})
			if got.Effort != test.want {
				t.Errorf("%s, herdado %q, escrita %v: variável = %q", test.name, test.inherited, write, got.Effort)
			}
		}
	}
}

func TestRunLimitsWritesToTheRepository(t *testing.T) {
	repository, reference := t.TempDir(), t.TempDir()
	request := Request{Repository: repository, Task: "x", Model: "m", Effort: "xhigh", References: []string{reference}, Write: true}
	for name, check := range map[string]func([]string) bool{
		"codex": func(args []string) bool {
			return slices.Equal(args, []string{"exec", "--json", "--ephemeral", "--color", "never", "-C", repository, "-s", "workspace-write", "--ignore-rules", "-m", "m", "-c", "model_reasoning_effort=xhigh", "-"})
		},
		"claude": func(args []string) bool {
			allowed, denied := slices.Index(args, "--allowedTools"), slices.Index(args, "--disallowedTools")
			if allowed < 0 || denied < allowed {
				return false
			}
			denials := args[denied+1:]
			for _, rule := range []string{"Bash(git commit)", "Bash(git commit *)", "Bash(git push *)", "Bash(git stash)", "Bash(git switch *)", "Bash(git -* *)"} {
				if !slices.Contains(denials, rule) {
					t.Errorf("claude sem recusar %q: %v", rule, denials)
				}
			}
			return slices.Contains(args, "Read,Grep,Glob,Edit,Write,Bash") && slices.Contains(args, "dontAsk") && !slices.Contains(args, "--system-prompt") &&
				slices.Equal(args[allowed+1:denied], []string{"Edit(" + claudePath(repository) + ")", "Bash", "Read(" + claudePath(reference) + ")"}) &&
				slices.Equal(args[len(args)-7:], []string{"--model", "m", "--effort", "xhigh", "--output-format", "stream-json", "--verbose"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			installFake(t, name, "echo")
			result, err := Run(context.Background(), name, nil, request)
			if err != nil {
				t.Fatal(err)
			}
			var got struct{ Args []string }
			if err := json.Unmarshal([]byte(result.Output), &got); err != nil || !check(got.Args) {
				t.Fatalf("argumentos = %v, %v", got.Args, err)
			}
		})
	}
}

func TestClaudeSandbox(t *testing.T) {
	repository := t.TempDir()
	originalOS := claudeOS
	t.Cleanup(func() { claudeOS = originalOS })
	for _, test := range []struct {
		name, system, missing string
		write, sandbox        bool
	}{
		{"escrita", "linux", "", true, true},
		{"sem bwrap", "linux", "bwrap", true, false},
		{"sem socat", "linux", "socat", true, false},
		{"macOS", "darwin", "", true, false},
		{"Windows", "windows", "", true, false},
		{"leitura", "linux", "", false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			claudeOS = test.system
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			for _, name := range []string{"bwrap", "socat"} {
				if name == test.missing {
					continue
				}
				if runtime.GOOS == "windows" {
					name += ".exe"
				}
				if err := os.WriteFile(filepath.Join(dir, name), nil, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			args := claude.arguments(Request{Repository: repository, Write: test.write})
			if test.write && !slices.Equal(Limits("claude", nil, true), []string{LimitReads, LimitShellWrites}) {
				t.Errorf("limites = %v", Limits("claude", nil, true))
			}
			i := slices.Index(args, "--settings")
			if !test.sandbox {
				if i >= 0 {
					t.Fatalf("sandbox inesperado: %v", args)
				}
				return
			}
			if i < 0 || i+1 >= slices.Index(args, "--allowedTools") || slices.Index(args, "--allowedTools") >= slices.Index(args, "--disallowedTools") {
				t.Fatalf("argumentos = %v", args)
			}
			want := map[string]any{"sandbox": map[string]any{
				"enabled": true, "failIfUnavailable": true, "autoAllowBashIfSandboxed": true,
				"allowUnsandboxedCommands": false,
				"network":                  map[string]any{"allowAllUnixSockets": true},
				"filesystem":               map[string]any{"denyWrite": []any{filepath.Join(repository, ".git")}},
			}}
			var got map[string]any
			if err := json.Unmarshal([]byte(args[i+1]), &got); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("settings = %s, %v", args[i+1], err)
			}
		})
	}
}

func TestLimitsDependOnTheAccess(t *testing.T) {
	for _, test := range []struct {
		name  string
		write bool
		want  []string
	}{
		{"codex", false, []string{LimitReads}},
		{"codex", true, []string{LimitReads}},
		{"claude", false, nil},
		{"claude", true, []string{LimitReads, LimitShellWrites}},
		{"antigravity", false, []string{LimitReads}},
		{"antigravity", true, []string{LimitReads}},
		{"unknown", true, nil},
	} {
		if got := Limits(test.name, nil, test.write); !slices.Equal(got, test.want) {
			t.Errorf("%s, escrita %v: %v", test.name, test.write, got)
		}
	}
}

func TestRunReportsFailures(t *testing.T) {
	for _, name := range []string{"codex", "claude", "antigravity"} {
		installFake(t, name, "error")
		result, err := Run(context.Background(), name, nil, Request{Repository: t.TempDir()})
		if err == nil || !strings.Contains(result.Diagnostic, "sem cota") || len(result.Diagnostic) > maxDiagnostic {
			t.Errorf("%s: erro = %v, diagnóstico = %d bytes", name, err, len(result.Diagnostic))
		}
		installFake(t, name, "empty")
		if _, err := Run(context.Background(), name, nil, Request{Repository: t.TempDir()}); !errors.Is(err, ErrNoResult) {
			t.Errorf("%s vazio: %v", name, err)
		}
	}
	for _, name := range []string{"claude", "antigravity"} {
		installFake(t, name, "invalid")
		if _, err := Run(context.Background(), name, nil, Request{Repository: t.TempDir()}); !errors.Is(err, ErrNoResult) {
			t.Errorf("%s inválido: %v", name, err)
		}
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := Run(context.Background(), "codex", nil, Request{}); !errors.Is(err, ErrUnavailable) || Available("codex", nil) {
		t.Errorf("ausente: %v", err)
	}
	if _, err := Run(context.Background(), "unknown", nil, Request{}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("desconhecido: %v", err)
	}
}

func TestRunNoResultExitDiagnostic(t *testing.T) {
	for _, name := range []string{"claude", "antigravity"} {
		for _, stderr := range []string{"", "network unavailable"} {
			t.Run(name+"/"+stderr, func(t *testing.T) {
				installFake(t, name, "exit")
				t.Setenv("FAKE_STDERR", stderr)
				result, err := Run(context.Background(), name, nil, Request{Repository: t.TempDir()})
				if err == nil || err.Error() != "exit status 1" || result.Diagnostic != stderr {
					t.Errorf("erro = %v, diagnóstico = %q; esperado %q", err, result.Diagnostic, stderr)
				}
			})
		}
	}
}

func TestCodexWarningAndPartialCancellation(t *testing.T) {
	installFake(t, "codex", "warning")
	request := Request{Repository: t.TempDir()}
	result, err := Run(context.Background(), "codex", nil, request)
	if err != nil || result.Output != "answer" || !reflect.DeepEqual(result.Usage, &Usage{10, 3, 2}) || result.Diagnostic != "stream reconnected" {
		t.Fatalf("warning = %+v, %v", result, err)
	}
	installFake(t, "codex", "partial")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	result, err = Run(ctx, "codex", nil, request)
	if !errors.Is(err, context.DeadlineExceeded) || result.Output != "" || !reflect.DeepEqual(result.Usage, &Usage{10, 3, 2}) || result.Diagnostic != "working" {
		t.Fatalf("cancelled = %+v, %v", result, err)
	}
}

func TestAppendDiagnosticPreservesUTF8(t *testing.T) {
	for _, test := range []struct{ stderr, event string }{
		{"", strings.Repeat("é", maxDiagnostic)},
		{strings.Repeat("é", maxDiagnostic), "message"},
	} {
		if got := appendDiagnostic(test.stderr, test.event); !utf8.ValidString(got) || len(got) > maxDiagnostic {
			t.Fatalf("diagnostic = %q", got)
		}
	}
}

func TestLargeOutputDoesNotBlock(t *testing.T) {
	installFake(t, "codex", "large")
	result, err := Run(context.Background(), "codex", nil, Request{Repository: t.TempDir()})
	if err != nil || result.Output != "late" {
		t.Fatalf("saída = %d bytes, %v", len(result.Output), err)
	}
}

func TestCancellationStopsChildProcesses(t *testing.T) {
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
			installFake(t, "codex", "tree")
			heartbeat := filepath.Join(t.TempDir(), "heartbeat")
			t.Setenv("FAKE_HEARTBEAT", heartbeat)
			ctx, cancel := stop()
			defer cancel()
			started := time.Now()
			if _, err := Run(ctx, "codex", nil, Request{Repository: t.TempDir()}); !errors.Is(err, ctx.Err()) || err == nil {
				t.Fatalf("erro = %v", err)
			}
			if time.Since(started) > 20*time.Second {
				t.Fatal("encerramento demorou")
			}
			time.Sleep(200 * time.Millisecond)
			before, err := os.ReadFile(heartbeat)
			if err != nil {
				t.Fatalf("processo filho não chegou a iniciar: %v", err)
			}
			time.Sleep(300 * time.Millisecond)
			if after, _ := os.ReadFile(heartbeat); string(after) != string(before) {
				t.Fatal("processo filho continuou")
			}
		})
	}
}

func TestClaudePathForWindowsAndDirectories(t *testing.T) {
	dir := t.TempDir()
	rule := claudePath(dir)
	if !strings.HasPrefix(rule, "//") || !strings.HasSuffix(rule, "/**") || strings.Contains(rule, "\\") || strings.Contains(rule, ":") {
		t.Fatalf("regra = %q", rule)
	}
}

func TestTailBufferKeepsTheEnd(t *testing.T) {
	buffer := &tailBuffer{limit: 4}
	writer := bufio.NewWriterSize(buffer, 1)
	fmt.Fprint(writer, "abcdefgh")
	writer.Flush()
	if string(buffer.data) != "efgh" {
		t.Fatalf("fim = %q", buffer.data)
	}
}
