package agent

import (
	"encoding/json"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
	"runtime"
)

func Instructions(cwd string, context ...wsctx.Result) string {
	shell := "/bin/sh"
	if runtime.GOOS == "windows" {
		shell = "PowerShell"
	}
	instructions := fmt.Sprintf("You are Cerne, an experimental coding agent. Work only inside the working directory.\nWorking directory: %s\nOperating system: %s\nShell: %s", cwd, runtime.GOOS, shell)
	if len(context) > 0 && context[0].Mode == "workspace" {
		metadata, _ := json.Marshal(context[0])
		instructions += "\nCerne workspace context (metadata and paths only): " + string(metadata)
	}
	return instructions
}
