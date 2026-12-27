package agent

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/skills"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

// Instructions joins the role's instructions, the always-active skills, the environment, the skills the role may load and the workspace metadata.
func Instructions(cwd string, role roles.Role, always []skills.Active, skillList []skills.Skill, context wsctx.Result) string {
	shell := "/bin/sh"
	if runtime.GOOS == "windows" {
		shell = "PowerShell"
	}
	var b strings.Builder
	b.WriteString(role.Instructions)
	for _, skill := range always {
		note := ""
		if skill.Path == "builtin:ponytail" {
			note = " (level: full; Cerne has no /ponytail command, the person changes the level by asking)"
		}
		fmt.Fprintf(&b, "\n\nAlways-active skill: %s%s.\n<skill name=%q>\n%s\n</skill>", skill.Name, note, skill.Name, skill.Text)
	}
	fmt.Fprintf(&b, "\n\nYou run in Cerne, an experimental agent harness, as the %s role. Work only inside the working directory.\nWorking directory: %s\nOperating system: %s\nShell: %s", role.Name, cwd, runtime.GOOS, shell)
	if len(skillList) > 0 {
		b.WriteString("\nSkills you can load with load_skill:")
		for _, skill := range skillList {
			fmt.Fprintf(&b, "\n- %s: %s", skill.Name, skill.Description)
		}
	}
	if context.Mode == "workspace" {
		metadata, _ := json.Marshal(context)
		b.WriteString("\nCerne workspace context (metadata and paths only): " + string(metadata))
		if context.Root != "" && context.Root != cwd {
			fmt.Fprintf(&b, "\nYou may read, never change, the rest of the workspace (%s) with read_file, list_files and search, through paths relative to the working directory such as ../other-repo/README.md.", context.Root)
		}
	}
	return b.String()
}
