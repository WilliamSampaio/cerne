package delegation

import "strings"

// RepositoryState é o estado Git de um repositório em um momento. Files traz os arquivos que
// diferem do último commit, com um resumo do conteúdo.
type RepositoryState struct {
	Branch string
	Head   string
	Refs   map[string]string
	Index  string
	Files  map[string]string
	Config string
	Hooks  string
}

// Change é um arquivo que o passo deixou diferente de como encontrou.
type Change struct {
	Repository string `json:"repository"`
	Path       string `json:"path"`
	Kind       string `json:"kind"`
}

// Violation é algo que o passo não poderia ter feito.
type Violation struct {
	Repository string `json:"repository"`
	Code       string `json:"code"`
}

const missingContent = "missing"

// compareStates relata o que mudou em um repositório. writable indica o repositório em que o passo podia
// alterar arquivos; commits, branches e o restante do estado Git são proibidos em todos.
func compareStates(repository string, before, after RepositoryState, writable bool) ([]Change, []Violation) {
	var changes []Change
	for _, path := range sortedKeys(after.Files) {
		if after.Files[path] == before.Files[path] {
			continue
		}
		kind := "changed"
		if after.Files[path] == missingContent {
			kind = "deleted"
		}
		changes = append(changes, Change{Repository: repository, Path: path, Kind: kind})
	}
	for _, path := range sortedKeys(before.Files) {
		if _, ok := after.Files[path]; ok {
			continue
		}
		// Sem commit novo, o conteúdo que existia fora do Git deixou de existir.
		kind := "discarded"
		if before.Head != after.Head {
			kind = "changed"
		}
		changes = append(changes, Change{Repository: repository, Path: path, Kind: kind})
	}

	var violations []Violation
	add := func(found bool, code string) {
		if found {
			violations = append(violations, Violation{Repository: repository, Code: code})
		}
	}
	branches, pushed := compareRefs(before, after)
	switched := before.Branch != after.Branch
	add(len(changes) > 0 && !writable, "files-changed")
	add(switched, "branch-switched")
	add(before.Head != after.Head && !switched, "commit-created")
	add(branches && (switched || before.Head == after.Head), "refs-changed")
	add(pushed, "pushed")
	add(before.Refs["refs/stash"] != after.Refs["refs/stash"], "stash-changed")
	add(before.Index != after.Index, "index-changed")
	add(before.Config != after.Config, "git-config-changed")
	add(before.Hooks != after.Hooks, "git-hooks-changed")
	return changes, violations
}

// compareRefs separa branches e tags das referências remotas. Uma busca automática do editor também
// atualiza as remotas; só conta como envio a que passa a apontar para um branch local.
func compareRefs(before, after RepositoryState) (local, pushed bool) {
	heads := map[string]bool{}
	for name, object := range after.Refs {
		if strings.HasPrefix(name, "refs/heads/") {
			heads[object] = true
		}
	}
	for name, object := range after.Refs {
		if before.Refs[name] == object || name == "refs/stash" {
			continue
		}
		if strings.HasPrefix(name, "refs/remotes/") {
			pushed = pushed || heads[object]
		} else {
			local = true
		}
	}
	for name := range before.Refs {
		if _, ok := after.Refs[name]; !ok && name != "refs/stash" && !strings.HasPrefix(name, "refs/remotes/") {
			local = true
		}
	}
	return local, pushed
}
