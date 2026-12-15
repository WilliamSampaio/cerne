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
	switch os.Getenv("FAKE_AGENT") {
	case "args":
		fmt.Print(os.Args[1:])
		return
	case "fail":
		fmt.Fprintln(os.Stderr, "sem cota")
		os.Exit(1)
	case "write":
		_ = os.WriteFile("unexpected.txt", []byte("x"), 0o600)
	case "commit":
		_ = exec.Command("git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "fake").Run()
	case "sleep":
		time.Sleep(time.Minute)
	}
	fmt.Print("<<" + string(task) + ">>")
}
