package agent

var accessRank = map[string]int{"read": 0, "run": 1, "write": 2}

// EffectiveAccess is the lowest of the given levels (read < run < write); empty levels are ignored (FR-008).
func EffectiveAccess(levels ...string) string {
	effective := "write"
	for _, level := range levels {
		if rank, ok := accessRank[level]; ok && rank < accessRank[effective] {
			effective = level
		}
	}
	return effective
}

func offered(tools []string, name string) bool {
	for _, tool := range tools {
		if tool == name {
			return true
		}
	}
	return false
}
