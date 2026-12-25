package agent

import (
	"fmt"
	"runtime"
)

func Instructions(cwd string) string {
	shell := "/bin/sh"
	if runtime.GOOS == "windows" {
		shell = "PowerShell"
	}
	return fmt.Sprintf("You are Cerne, an experimental coding agent. Work only inside the working directory.\nWorking directory: %s\nOperating system: %s\nShell: %s", cwd, runtime.GOOS, shell)
}
