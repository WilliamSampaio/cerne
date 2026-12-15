// Package delegation define papéis, fluxos e a execução de um passo por outro agente. Não conhece
// nenhum fornecedor: runtimes e Git entram por funções.
package delegation

// Failure é uma recusa ou falha identificada. Reason e Detail explicam definições e configurações
// inválidas; Path aponta o arquivo.
type Failure struct {
	Code   string
	Reason string
	Detail string
	Path   string
	Err    error
}

func (failure Failure) Error() string {
	text := failure.Code
	for _, part := range []string{failure.Reason, failure.Detail, failure.Path} {
		if part != "" {
			text += ": " + part
		}
	}
	if failure.Err != nil {
		text += ": " + failure.Err.Error()
	}
	return text
}

func (failure Failure) Unwrap() error { return failure.Err }
