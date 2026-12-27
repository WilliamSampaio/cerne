package session

import (
	"fmt"
	"strings"
)

// SkillUse is a skill the person called with $NAME (spec 044). The user_message keeps its content, so a resumed session
// does not depend on the file.
type SkillUse struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

// UserText is what the model receives for a message: the skill's content, when one was called, before the text.
func UserText(skill *SkillUse, text string) string {
	if skill == nil {
		return text
	}
	return strings.TrimSpace(fmt.Sprintf("<skill name=%q>\n%s\n</skill>\n\n%s", skill.Name, skill.Content, text))
}

// TypedText is what the person sees for a message: $NAME and the text, without the skill's content.
func TypedText(skill *SkillUse, text string) string {
	if skill == nil {
		return text
	}
	return strings.TrimSpace("$" + skill.Name + " " + text)
}
