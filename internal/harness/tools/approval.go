package tools

type Decision struct {
	Decision string
	Source   string
}
type Policy struct{ Allow map[string]bool }

func (p Policy) Decision(tool string, terminal bool) Decision {
	if tool == "read_file" || tool == "list_files" || tool == "search" || tool == "load_skill" || tool == "delegate" || tool == "deliver" || tool == "web_fetch" {
		return Decision{"approved", "policy"} // web_fetch asks per host when it runs (spec 039)
	}
	if p.Allow != nil && p.Allow[tool] {
		return Decision{"approved_for_session", "flag"}
	}
	if !terminal {
		return Decision{"refused", "policy"}
	}
	return Decision{"refused", "user"}
}
