# Segurança e privacidade

- `cerne agent` envia prompts e o conteúdo dos arquivos que lê ao modelo conectado. No terminal, pede
  aprovação antes de editar ou executar shell; `--prompt` recusa essas ferramentas sem `--allow edit,shell`.
  `--allow shell` autoriza amplamente comandos que começam na pasta de trabalho, mas podem acessar outros
  caminhos permitidos ao usuário. Credenciais e sessões ficam em
  arquivos privados em `~/.cerne/agent`, fora dos repositórios. O uso elegível do plano ChatGPT Plus divide
  o limite com outros aplicativos; consulte https://chatgpt.com/settings/usage.

[English](../en/safety.md) · **Português (Brasil)** · [Español](../es/safety.md)

- `doctor` e `status` são somente de leitura.
- `link` atualiza apenas `knowledge/cerne.json`, depois que todas as validações passam.
- O setup usa argumentos fixos, não usa shell, recebe ambiente reduzido, HOME/perfil temporário do
  provider e desabilita a telemetria do OpenSpec. Não recebe caminhos de repositórios de código e não registra a
  saída bruta do provider. O provider ainda é um executável local: use somente instalações confiáveis.
- O clone usa argumentos Git fixos sem shell, allowlist de protocolos, staging privado e promoção
  sem substituição. Origem e saída Git bruta não entram na saída do Cerne nem na auditoria, e
  clonar nunca grava a origem no manifesto; a autenticação permanece externa e o Git mantém a origem como remoto `origin`.
- `restore` mantém o audit privado em `~/.cerne/audit`, valida os dois limites Git e usa rollback
  por identidade com promoção sem substituição. Origens declaradas no manifesto são exibidas e só são
  usadas após confirmação ou com `--use-declared-origins`.
- `link`, `init --source` e `init --clone` gravam o remoto `origin` no manifesto só quando ele é uma
  única URL `https` ou `ssh` sem credenciais, query ou fragmento, e nunca exibem a URL.
- `skill install` escreve somente no workspace mais próximo ou, com `--global`, no perfil do agente. Valida o pacote oficial
  incorporado antes da cópia e recusa conteúdo desconhecido no destino. As skills de terceiros
  (`repo-polish` e `ponytail`) são baixadas sem credenciais e só são instaladas se corresponderem ao
  conteúdo fixado.
- `triage` e `delegate` guardam suas escolhas somente na sua máquina, em `~/.cerne`, nunca nos
  repositórios administrados. A tarefa e os arquivos que um agente lê podem ser enviados ao fornecedor
  dele; `cerne runtime block` impede um agente em um workspace.
- Depois de cada passo delegado, o Cerne compara o knowledge e todos os repositórios registrados com o
  estado anterior e informa o que é proibido, sem reverter. Ele não detecta mudanças em arquivos
  ignorados pelo Git nem fora desses repositórios. A auditoria em `~/.cerne/audit` nunca contém a tarefa
  nem a resposta, e nenhum agente é iniciado sem ela.
- Uma tentativa falha preserva o workspace base e a auditoria, removendo somente uma nova raiz
  pertencente ao provider.
- A inspeção Git desativa locks opcionais e prompts e remove variáveis `GIT_*` capazes de
  redirecionar os processos filhos.
- Somente `init --clone`, `restore` ou `skill install` explícito pode acessar uma origem; só os dois
  primeiros podem usar credenciais externas.
- Não coloque tokens, senhas, chaves privadas ou outros segredos nos repositórios administrados.
