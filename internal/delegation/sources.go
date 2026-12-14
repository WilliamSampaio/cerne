package delegation

import (
	"cmp"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Load reúne as definições aceitas pela máquina, por precedência.
func Load(home, knowledge string, accepted bool) (Definitions, error) {
	definitions, err := Builtin()
	if err != nil {
		return Definitions{}, err
	}
	if home != "" {
		global, failures := loadSource(filepath.Join(home, ".cerne"), OriginGlobal)
		if len(failures) > 0 {
			return Definitions{}, failures[0]
		}
		definitions.overlay(global)
	}
	if knowledge != "" {
		if accepted {
			workspace, failures := loadSource(knowledge, OriginWorkspace)
			if len(failures) > 0 {
				return Definitions{}, failures[0]
			}
			definitions.overlay(workspace)
		} else {
			definitions.Pending = sourcePending(knowledge)
		}
	}
	return definitions, nil
}

// LoadWorkspace lê somente as definições do knowledge, inclusive as inválidas.
func LoadWorkspace(knowledge string) (Definitions, error) {
	definitions := emptyDefinitions()
	if knowledge == "" {
		return definitions, nil
	}
	definitions, failures := loadSource(knowledge, OriginWorkspace)
	if len(failures) > 0 {
		return Definitions{}, failures[0]
	}
	return definitions, nil
}

// Validate confere os dois escopos mesmo quando o workspace ainda não foi aceito.
func Validate(home, knowledge string) []error {
	builtin, err := Builtin()
	if err != nil {
		return []error{err}
	}
	global := emptyDefinitions()
	var problems []error
	if home != "" {
		var failures []error
		global, failures = loadSource(filepath.Join(home, ".cerne"), OriginGlobal)
		problems = append(problems, failures...)
	}
	globalScope := builtin
	globalScope.overlay(global)
	problems = append(problems, definitionProblems(global, globalScope)...)
	workspace := emptyDefinitions()
	if knowledge != "" {
		var failures []error
		workspace, failures = loadSource(knowledge, OriginWorkspace)
		problems = append(problems, failures...)
	}
	workspaceScope := globalScope
	workspaceScope.overlay(workspace)
	problems = append(problems, definitionProblems(workspace, workspaceScope)...)
	slices.SortFunc(problems, func(a, b error) int {
		var left, right Failure
		if errors.As(a, &left) && errors.As(b, &right) {
			if order := cmp.Compare(left.Path, right.Path); order != 0 {
				return order
			}
			if order := cmp.Compare(left.Reason, right.Reason); order != 0 {
				return order
			}
			if order := cmp.Compare(left.Detail, right.Detail); order != 0 {
				return order
			}
		}
		return strings.Compare(a.Error(), b.Error())
	})
	unique := problems[:0]
	for _, problem := range problems {
		if len(unique) == 0 || unique[len(unique)-1].Error() != problem.Error() {
			unique = append(unique, problem)
		}
	}
	return unique
}

func emptyDefinitions() Definitions {
	return Definitions{Agents: map[string]Agent{}, Pipelines: map[string]Pipeline{}, invalidAgents: map[string]Failure{}, invalidPipelines: map[string]Failure{}}
}

func (definitions *Definitions) overlay(higher Definitions) {
	if definitions.invalidAgents == nil {
		definitions.invalidAgents = map[string]Failure{}
	}
	if definitions.invalidPipelines == nil {
		definitions.invalidPipelines = map[string]Failure{}
	}
	for id, agent := range higher.Agents {
		delete(definitions.invalidAgents, id)
		definitions.Agents[id] = agent
	}
	for id, failure := range higher.invalidAgents {
		delete(definitions.Agents, id)
		definitions.invalidAgents[id] = failure
	}
	for id, pipeline := range higher.Pipelines {
		delete(definitions.invalidPipelines, id)
		definitions.Pipelines[id] = pipeline
	}
	for id, failure := range higher.invalidPipelines {
		delete(definitions.Pipelines, id)
		definitions.invalidPipelines[id] = failure
	}
}

func loadSource(root string, origin Origin) (Definitions, []error) {
	definitions := emptyDefinitions()
	var problems []error
	for _, item := range []struct {
		collection, suffix string
		agent              bool
	}{{"agents", ".md", true}, {"pipelines", ".json", false}} {
		dir := filepath.Join(root, item.collection)
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() {
			problems = append(problems, unsafeFile(dir, err))
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			problems = append(problems, unsafeFile(dir, err))
			continue
		}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), item.suffix) {
				continue
			}
			id := strings.TrimSuffix(entry.Name(), item.suffix)
			file := filepath.Join(dir, entry.Name())
			var data []byte
			if !validID(id) {
				err = invalid(file, "invalid-value", "id")
			} else {
				data, err = readDefinition(file)
			}
			if err == nil {
				if item.agent {
					var agent Agent
					agent, err = ParseAgent(id, file, data)
					agent.Origin = origin
					if err == nil {
						definitions.Agents[id] = agent
					}
				} else {
					var pipeline Pipeline
					pipeline, err = ParsePipeline(id, file, data)
					pipeline.Origin = origin
					if err == nil {
						definitions.Pipelines[id] = pipeline
					}
				}
			}
			if err != nil {
				failure := asFailure(err, file)
				if item.agent {
					definitions.invalidAgents[id] = failure
				} else {
					definitions.invalidPipelines[id] = failure
				}
			}
		}
	}
	return definitions, problems
}

func readDefinition(file string) ([]byte, error) {
	before, err := os.Lstat(file)
	if err != nil {
		return nil, unsafeFile(file, err)
	}
	if !before.Mode().IsRegular() {
		return nil, unsafeFile(file, nil)
	}
	opened, err := os.Open(file)
	if err != nil {
		return nil, unsafeFile(file, err)
	}
	defer opened.Close()
	after, err := opened.Stat()
	if err != nil {
		return nil, unsafeFile(file, err)
	}
	if !after.Mode().IsRegular() || !os.SameFile(before, after) {
		return nil, unsafeFile(file, nil)
	}
	data, err := io.ReadAll(io.LimitReader(opened, maxDefinitionSize+1))
	if err != nil {
		return nil, unsafeFile(file, err)
	}
	return data, nil
}

func unsafeFile(file string, err error) Failure {
	return Failure{Code: "definition-invalid", Reason: "unsafe-file", Path: file, Err: err}
}

func asFailure(err error, file string) Failure {
	var failure Failure
	if errors.As(err, &failure) {
		return failure
	}
	return unsafeFile(file, err)
}

func sourcePending(root string) bool {
	for _, item := range []struct{ collection, suffix string }{{"agents", ".md"}, {"pipelines", ".json"}} {
		dir := filepath.Join(root, item.collection)
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() {
			return true
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return true
		}
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), item.suffix) {
				return true
			}
		}
	}
	return false
}

func definitionProblems(source, scope Definitions) []error {
	var problems []error
	for _, id := range sortedKeys(source.invalidAgents) {
		problems = append(problems, source.invalidAgents[id])
	}
	for _, id := range sortedKeys(source.invalidPipelines) {
		problems = append(problems, source.invalidPipelines[id])
	}
	for _, id := range sortedKeys(source.Pipelines) {
		pipeline := source.Pipelines[id]
		for _, stage := range pipeline.Stages {
			if _, valid := scope.Agents[stage.Agent]; !valid {
				if _, exists := scope.invalidAgents[stage.Agent]; !exists {
					problems = append(problems, invalid(pipeline.Path, "unknown-agent", stage.Agent))
				}
			}
		}
		for _, next := range pipeline.Next {
			if _, valid := scope.Pipelines[next]; !valid {
				if _, exists := scope.invalidPipelines[next]; !exists {
					problems = append(problems, invalid(pipeline.Path, "unknown-pipeline", next))
				}
			}
		}
	}
	return problems
}
