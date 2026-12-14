package chathook

import "path/filepath"

// codexRules executa a leitura fora do sandbox do Codex, que bloqueia a rede de que o outro agente
// precisa, e pergunta antes de um passo que escreve.
const codexRules = `# Managed by Cerne. Remove with: cerne triage uninstall codex
prefix_rule(pattern=["cerne", "delegate", "read"], decision="allow")
prefix_rule(pattern=["cerne", "delegate", "write"], decision="prompt")
`

// openRules lê o arquivo próprio do Cerne e recusa um conteúdo que não seja o dele.
func openRules(directory string) (File, error) {
	file, err := openFile(filepath.Join(directory, "rules", "cerne.rules"))
	if err != nil {
		return File{}, err
	}
	if file.exists && string(file.Before) != codexRules {
		return File{}, Error{Kind: ErrModified, Path: file.Path}
	}
	return file, nil
}
