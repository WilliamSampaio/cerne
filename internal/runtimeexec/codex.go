package runtimeexec

// codex usa o sandbox do próprio Codex, que limita gravações mas não leituras. Ao escrever, as regras
// de comando do usuário são ignoradas, porque as que liberam um comando o executam fora do sandbox.
var codex = adapter{
	arguments: func(request Request) []string {
		arguments := []string{"exec", "--ephemeral", "--color", "never", "-C", request.Repository}
		if request.Write {
			arguments = append(arguments, "-s", "workspace-write", "--ignore-rules")
		} else {
			arguments = append(arguments, "-s", "read-only")
		}
		if request.Model != "" {
			arguments = append(arguments, "-m", request.Model)
		}
		if request.Effort != "" {
			// Prevalece sobre o nível do config.toml do usuário.
			arguments = append(arguments, "-c", "model_reasoning_effort="+request.Effort)
		}
		return append(arguments, "-")
	},
	parse:       func(output []byte) (string, error) { return string(output), nil },
	readLimits:  []string{LimitReads},
	writeLimits: []string{LimitReads},
}
