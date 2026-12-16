// fakeagent substitui um runtime nos testes do CLI: devolve a tarefa recebida e obedece a FAKE_AGENT.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	task, _ := io.ReadAll(os.Stdin)
	mode := os.Getenv("FAKE_AGENT")
	if mode == "models" {
		entries, _ := os.ReadDir(".")
		if len(entries) != 0 || os.Getenv("CERNE_DELEGATION") != "1" {
			os.Exit(4)
		}
		switch strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") {
		case "codex":
			fmt.Println(`{"models":[{"slug":"gpt-6-sol","display_name":"GPT-6-Sol","visibility":"list"},{"slug":"hidden","visibility":"hide"}]}`)
		case "claude":
			fmt.Println(`{"type":"control_response","response":{"subtype":"success","request_id":"1","response":{"models":[{"value":"default","resolvedModel":"claude-opus-5-5","displayName":"Default (recommended)"}],"account":{"email":"secret@example.invalid"}}}}`)
		case "agy":
			fmt.Print("gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)\r\n")
		}
		return
	}
	if mode == "models-fail" {
		fmt.Fprintln(os.Stderr, "secret@example.invalid")
		os.Exit(1)
	}
	if mode == "quota" || mode == "quota-write" {
		if mode == "quota-write" {
			_ = os.WriteFile("partial.txt", []byte("agent change"), 0o600)
		}
		message := "usage limit reached; returns at 18:00"
		switch strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") {
		case "agy":
			fmt.Println(`{"event":"result","result":{"status":"ERROR","error":"` + message + `"}}`)
		case "claude":
			fmt.Println(`{"is_error":true,"result":"` + message + `"}`)
		default:
			fmt.Println(`{"type":"error","message":"` + message + `"}`)
			fmt.Println(`{"type":"turn.failed","error":{"message":"` + message + `"}}`)
		}
		os.Exit(1)
	}
	if strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") == "agy" {
		var event struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(task, &event) != nil {
			os.Exit(2)
		}
		result, _ := json.Marshal(map[string]any{"event": "result", "result": map[string]string{"status": "SUCCESS", "response": event.Message.Content}})
		fmt.Println(string(result))
		return
	}
	codex := len(os.Args) > 1 && os.Args[1] == "exec"
	answer := func(message string) {
		if codex {
			data, _ := json.Marshal(map[string]any{"type": "item.completed", "item": map[string]string{"type": "agent_message", "text": message}})
			fmt.Println(string(data))
			fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":20,"cached_input_tokens":5,"output_tokens":3}}`)
		} else {
			fmt.Print(message)
		}
	}
	switch os.Getenv("FAKE_AGENT") {
	case "args":
		answer(fmt.Sprint(os.Args[1:]))
		return
	case "fail":
		if codex {
			fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":20,"cached_input_tokens":5,"output_tokens":3}}`)
			fmt.Println(`{"type":"turn.failed","error":{"message":"sem cota"}}`)
		}
		fmt.Fprintln(os.Stderr, "sem cota")
		os.Exit(1)
	case "unknown":
		if codex {
			data, _ := json.Marshal(map[string]any{"type": "item.completed", "item": map[string]string{"type": "agent_message", "text": "unknown"}})
			fmt.Println(string(data))
			return
		}
	case "write":
		_ = os.WriteFile("unexpected.txt", []byte("x"), 0o600)
	case "commit":
		_ = exec.Command("git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "fake").Run()
	case "sleep":
		if codex {
			fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":20,"cached_input_tokens":5,"output_tokens":3}}`)
		}
		time.Sleep(2 * time.Minute)
	}
	answer("<<" + string(task) + ">>")
}
