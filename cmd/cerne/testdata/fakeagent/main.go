// fakeagent substitui um runtime nos testes do CLI: devolve a tarefa recebida e obedece a FAKE_AGENT.
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

func main() {
	task, _ := io.ReadAll(os.Stdin)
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
