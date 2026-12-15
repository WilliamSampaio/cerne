package chathook

import (
	"encoding/json"
	"slices"
)

// claudePermissions libera o que só lê e pergunta antes de um passo que escreve.
var claudePermissions = []struct{ list, rule string }{
	{"allow", "Bash(cerne pipeline *)"},
	{"allow", "Bash(cerne delegate read *)"},
	{"ask", "Bash(cerne delegate write *)"},
}

// addPermissions devolve somente as regras que ainda não existiam.
func addPermissions(document *object) ([]string, error) {
	permissions, err := document.child("permissions")
	if err != nil {
		return nil, err
	}
	var added []string
	for _, permission := range claudePermissions {
		items, err := permissions.list(permission.list)
		if err != nil {
			return nil, err
		}
		rule := marshal(permission.rule)
		if slices.ContainsFunc(items, func(item json.RawMessage) bool { return sameJSON(item, rule) }) {
			continue
		}
		permissions.setList(permission.list, append(items, rule))
		added = append(added, permission.rule)
	}
	document.setChild("permissions", permissions)
	return added, nil
}

func removePermissions(document *object, added []string) error {
	if len(added) == 0 {
		return nil
	}
	permissions, err := document.child("permissions")
	if err != nil {
		return err
	}
	for _, permission := range claudePermissions {
		if !slices.Contains(added, permission.rule) {
			continue
		}
		items, err := permissions.list(permission.list)
		if err != nil {
			return err
		}
		rule := marshal(permission.rule)
		kept := slices.DeleteFunc(items, func(item json.RawMessage) bool { return sameJSON(item, rule) })
		permissions.setList(permission.list, kept)
	}
	document.setChild("permissions", permissions)
	return nil
}
