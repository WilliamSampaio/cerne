package tools

type Decision struct {
	Decision string
	Source   string
}
type Policy struct{ Allow map[string]bool }

func (p Policy) Decision(tool string, terminal bool) Decision {
	if tool == "read_file" || tool == "list_files" || tool == "search" {
		return Decision{"approved", "policy"}
	}
	if p.Allow != nil && p.Allow[tool] {
		return Decision{"approved_for_session", "flag"}
	}
	if !terminal {
		return Decision{"refused", "policy"}
	}
	return Decision{"refused", "user"}
}
