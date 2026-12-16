# Cerne

[![Testes](https://github.com/WilliamSampaio/cerne/actions/workflows/test.yml/badge.svg)](https://github.com/WilliamSampaio/cerne/actions/workflows/test.yml)
[![Licença: MIT](https://img.shields.io/badge/licen%C3%A7a-MIT-blue.svg)](LICENSE)

[English](README.md) · **Português (Brasil)** · [Español](README.es.md)

[Documentação do usuário](docs/pt-BR/getting-started.md)

O Cerne é um CLI open source que mantém o conhecimento privado de um projeto (decisões de produto,
especificações, políticas) em um repositório Git e o código-fonte em outros, para que pessoas e
agentes de IA de programação trabalhem com o mesmo contexto sem misturar os dois. No Claude Code ou
no Codex, ele também pode triar o que você pede e entregar cada passo ao agente que você escolheu.

Um workspace Cerne começa com dois repositórios Git independentes e pode registrar mais repositórios
de código:

- **knowledge** — intenção do projeto, informações do produto, especificações, decisões, políticas
  e registros de execução; normalmente privado;
- **source** — código-fonte da aplicação.

O nome *Cerne* representa o núcleo. O projeto começa pela administração local e segura do workspace
e foi concebido para evoluir para um harness independente de modelos e fornecedores, capaz de
coordenar agentes de IA em documentação, produto, implementação, validação e manutenção.

## Por que Cerne?

O Cerne segue algumas regras duradouras:

- seu conhecimento pertence a você e permanece acessível como arquivos comuns e histórico Git;
- conhecimento privado e código da aplicação ficam em repositórios separados, e um workspace pode
  associar mais de um repositório de código;
- integrações ficam atrás de adaptadores, sem contaminar o domínio;
- trabalho automatizado deve ser rastreável e receber apenas o contexto necessário;
- push, merge, publicação, deploy e operações destrutivas exigem autorização explícita;
- segredos e credenciais nunca devem ser armazenados nos repositórios administrados.

O Cerne mantém seus arquivos locais e não hospeda, publica nem faz deploy de nada. Ele só inicia um
agente de IA por meio de `cerne delegate`, para um papel que você ligou a um agente instalado na sua
máquina; a tarefa e os arquivos que esse agente lê podem ser enviados ao fornecedor dele. Somente
operações explícitas de `init --clone`, `restore` e `skill install` fazem o próprio Cerne acessar uma
origem remota.

A primeira linha da saída confirma que o Cerne criou o workspace.

```console
$ cerne --lang pt-BR init example
Workspace "example" criado.
```

Um fluxo lista os passos de um pedido e quem cumpre cada um. Enquanto você não escolhe um agente, o
próprio chat faz o trabalho. O exemplo mostra a saída em inglês:

```console
$ cerne --lang en pipeline show question
Flow: question (built-in)
The user asks something that requires investigating the project to answer.

1. analyze: analyst, reads only, this chat
   An answer with evidence, and whether this is a question, a defect, an improvement or an idea

May propose next: fix, improvement, idea
...
```

## Requisitos

- Git disponível no `PATH`;
- Go 1.26.5 ou mais recente para compilar o projeto;
- Linux, Windows ou macOS.

O executável `specify`, do Spec Kit, ou `openspec`, do OpenSpec, é opcional e necessário somente
quando esse workflow é selecionado. O Cerne nunca instala nem atualiza essas ferramentas.
Veja o [passo 7 do início rápido](#7-adicione-um-workflow-de-especificação-e-skills-de-agente-opcional).

## Instalação

No Linux e macOS, instale o binário standalone estável mais recente sem Go:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
~/.local/bin/cerne --version
```

Se `~/.local/bin` não estiver no seu `PATH`, adicione-o antes de continuar; os próximos passos chamam
`cerne` diretamente.

Inspecione o instalador antes usando o mesmo `curl` sem `| sh`. Para instalar uma versão fixa, use
a URL da release daquela tag:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/download/vX.Y.Z/install.sh |
  sh -s -- --version vX.Y.Z
```

O instalador escreve somente `~/.local/bin/cerne`, verifica checksums da release antes de substituir
um arquivo regular, recusa destino como diretório ou symlink, nunca usa `sudo` e nunca edita perfis
de shell. Remova com `rm ~/.local/bin/cerne`. Para instalação manual, baixe o arquivo compatível e
`checksums.txt` na release, verifique o SHA-256, extraia `cerne` e coloque-o no `PATH`.

Instale diretamente com Go:

```sh
go install github.com/WilliamSampaio/cerne-cli/cmd/cerne@latest
cerne --version
cerne --help
```

O Go coloca o binário em `GOBIN` ou em `GOPATH/bin` quando `GOBIN` não está definido. Certifique-se
de que esse diretório esteja no `PATH`.

Para compilar uma cópia de desenvolvimento:

```sh
git clone https://github.com/WilliamSampaio/cerne.git
cd cerne
go build -o cerne ./cmd/cerne
./cerne --version
```

Para instalar o estado local do checkout no binário usado pelo host, sem depender de commits ou do
remoto:

```sh
go install ./cmd/cerne
# ou
make install-local
```

No Windows, o binário gerado é `cerne.exe`.

## Idioma

As mensagens do CLI estão disponíveis em inglês e português do Brasil. Salve uma preferência ou
substitua-a somente em uma execução:

```sh
cerne config set language pt-BR
cerne --lang en doctor
CERNE_LANG=en cerne status
```

A precedência é `--lang`, `CERNE_LANG`, preferência salva e, por fim, `en`. Saídas estruturadas,
comandos, flags, identificadores, códigos de saída e a versão são neutros quanto ao idioma.

## Início rápido

### 1. Crie um workspace

```sh
cerne init meu-projeto
cd meu-projeto
```

O Cerne cria:

```text
meu-projeto/
├── knowledge/
│   ├── .git/
│   ├── cerne.json
│   ├── README.md
│   ├── product/
│   ├── specs/
│   ├── decisions/
│   ├── policies/
│   └── runs/
└── source/
    └── .git/
```

Os dois repositórios são locais, independentes e começam sem commits ou remotos. A raiz do
workspace não é um repositório Git.

`knowledge/README.md` usa o idioma efetivo `en` ou `pt-BR` e explica as coleções, os limites entre os
repositórios e os primeiros comandos seguros sem depender de workflow ou agente selecionado.

Como o Git não registra diretórios vazios, o Cerne cria um arquivo `.gitkeep` em cada diretório
obrigatório de `knowledge`. Você pode removê-lo quando adicionar conteúdo ao diretório. O Cerne não
cria commits automaticamente.

Para começar com um source existente, escolha exatamente um modo de source:

```sh
cerne init meu-projeto --source ../aplicacao-existente
cerne init meu-projeto --clone https://host/organizacao/aplicacao.git
```

`--source` vincula um working tree Git local non-bare, resolve caminhos relativos a partir do
diretório da invocação e nunca cria source interno nem altera o repositório externo. `--clone`
aceita path local existente, `file`, HTTPS ou SSH (inclusive SCP-like), faz um clone padrão completo
no `source` interno e mantém o remoto `origin`. `--source` e `--clone` são mutuamente exclusivas.

### 2. Valide a estrutura

Execute a partir da raiz do workspace:

```sh
cerne doctor
```

O relatório identifica cada verificação com `✓` (aprovada), `!` (aviso) ou `✗` (erro bloqueante).

### 3. Consulte o estado local do Git

```sh
cerne status
```

O comando mostra branch, commit abreviado, estado da árvore, arquivos em stage, modificados e não
rastreados nos dois repositórios. Alterações pendentes são informação, não erro. O relatório
termina com o próximo comando sugerido (`cerne workflow setup` enquanto o workflow declarado não foi
preparado, `cerne context --json` nos demais casos); o Cerne nunca o executa por você.

### 4. Avalie uma ideia de produto (opcional)

Instale `cerne-product-discovery` para Codex ou Claude e use a skill antes de transformar uma ideia
imatura em especificação:

```sh
cerne skill install codex cerne-product-discovery
```

A skill questiona problema, evidências, escopo e valor sem criar arquivos por padrão. Se a ideia
ficar pronta e Spec Kit estiver configurado, ela pede uma autorização nova antes de iniciar
`speckit-specify` com o resumo da descoberta.

### 5. Coordene uma etapa Git aprovada (opcional)

Instale `cerne-git-workflow` com `cerne skill install <agent>` e deixe a skill inspecionar primeiro
e pedir uma confirmação separada antes de o agente executar qualquer efeito Git:

```sh
cerne git inspect --runtime codex --task task-1 --json
```

Branch, commit, push e Pull Request são etapas separadas executadas pelo agente. O Cerne só fornece
o snapshot sanitizado (`state_id`, repositórios, branches, remotes e paths alterados). Operações Git destrutivas ou fora de escopo são recusadas pela skill.
Veja a [referência de comandos](docs/pt-BR/commands.md) para o contrato completo de JSON/auditoria.
O audit do Cerne cobre somente a inspeção; a evidência dos efeitos nativos pertence ao agente ou harness.

### 6. Vincule um source existente (opcional)

O `init` já configura o repositório `source` vazio. Use `--replace` para apontar o manifesto para
outro repositório local:

```sh
cerne link ../aplicacao-existente --replace
```

Somente a referência do manifesto é alterada. O Cerne nunca copia, move, limpa, faz checkout,
commit ou exclui o source anterior ou o novo.

### 7. Adicione um workflow de especificação e skills de agente (opcional)

O Cerne funciona sem escolher método nem agente: `init`, `status` e `context` bastam para manter o
contexto fora do código do cliente e entregá-lo a qualquer agente. Quando você também quiser um
workflow de especificação ou as skills oficiais do Cerne para um agente, use as opções abaixo.

Para inicializar um workflow opcional de especificação durante a criação:

```sh
cerne init meu-projeto --workflow speckit
cerne init meu-projeto --workflow speckit --runtime codex
cerne init meu-projeto --workflow openspec
cerne init meu-projeto --clone https://host/organizacao/aplicacao.git --workflow speckit
```

O Spec Kit mantém as especificações em `knowledge/specs` e controla `knowledge/.specify`. O
OpenSpec usa `knowledge/openspec/specs` e controla `knowledge/openspec`, sem criar o diretório
superior `knowledge/specs`. Produto, decisões, políticas e execuções permanecem comuns.

Se o executável estiver ausente, o `init` ainda conclui, registra a escolha e avisa em stderr.
Depois de instalar a ferramenta, execute `cerne workflow setup` de qualquer diretório dentro do
workspace. O setup é idempotente; estruturas parciais ou com Git aninhado são recusadas.
Quando `--runtime codex` ou `--runtime claude` é usado com Spec Kit, o Cerne também pede ao Spec Kit
para criar a integração correspondente dentro de `knowledge` e grava pequenas pontes na raiz do
workspace em `.agents/skills` ou `.claude/skills`. Essas pontes apontam de volta para `knowledge` e
não contêm conhecimento privado, remotos, credenciais, dumps de ambiente ou paths absolutos. Para o
Codex descobrir essas skills locais, inicie a sessão a partir da raiz do workspace Cerne; uma sessão
iniciada dentro de `source/` não sobe para a raiz do workspace porque `source` é um repositório Git
separado.

`--workflow` pode ser combinado com `--source` ou `--clone`.

Para instalar o Cerne e as skills opcionais de um agente num só passo:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh |
  sh -s -- --runtime codex
```

`--runtime codex` e `--runtime claude` instalam todas as skills oficiais compatíveis. `--runtime
antigravity` instala a skill de fluxo Git. Todos também recebem as skills de terceiros
[`repo-polish`](https://github.com/WilliamSampaio/repo-polish) e
[`ponytail`](https://github.com/DietrichGebert/ponytail), baixadas em versões fixadas. A `ponytail`
muda o modo como o agente escreve código em todos os seus projetos, não apenas em workspaces do Cerne;
diga `"stop ponytail"` para desligá-la em uma conversa, ou apague a pasta dela para removê-la (instalar o
portfólio de novo a traz de volta). Se o Cerne já estiver instalado, rode `cerne skill install
<codex|claude|antigravity>`; veja [`cerne skill
install`](docs/pt-BR/commands.md#cerne-skill-install-codexclaudeantigravity-cerne-contextcerne-product-discoverycerne-git-workflowrepo-polishponytail)
para os detalhes.

### 8. Faça a triagem de pedidos e delegue a agentes (opcional)

No Claude Code ou no Codex, o Cerne pode classificar o que você pede e entregar cada passo do trabalho
ao agente que você escolheu. Com os dois instalados e com login feito, execute dentro do workspace:

```sh
cerne triage install claude
cerne runtime models
cerne runtime set implementer codex
cerne triage status
```

`cerne runtime models` pergunta a cada ferramenta quais modelos ela oferece (veja [`cerne runtime`](docs/pt-BR/commands.md#cerne-runtime-listmodelssetunsetaddremoveblockunblock) para detalhes). Depois, abra um chat novo na raiz do workspace e peça o que precisa. Quando o chat acabou de encontrar
uma causa com evidências e você pede a correção, ele vai direto para a implementação se os arquivos não
tiverem mudado. Ao final de um fluxo, ele informa os tokens usados em cada passo delegado (ou diz que o
uso é desconhecido). Se um agente atingir seu limite de uso, o chat informa isso e oferece assumir os
papéis daquela ferramenta pelo resto da conversa, sem mudar sua configuração. Para conversar no Codex,
use `cerne triage install codex` e aprove o hook com `/hooks`. O Antigravity também pode cumprir papéis
pelo `agy`. Instale-o e faça login antes. Ele foi verificado com o `agy` 1.5.31 real no Linux; Windows
e macOS seguem a documentação dele. Veja [Delegue seu primeiro
pedido](docs/pt-BR/getting-started.md#delegue-seu-primeiro-pedido) para o passo a passo completo.

## Manifesto

O arquivo `knowledge/cerne.json` identifica o projeto e localiza seus repositórios de código:

```json
{
  "name": "meu-projeto",
  "version": 2,
  "repositories": [
    { "name": "source", "path": "../source", "primary": true }
  ]
}
```

`"primary": true` marca o repositório principal, sempre chamado `source`; os repositórios adicionais
são entradas da mesma lista. O Cerne armazena um caminho relativo e normalizado sempre que as
plataformas e localizações permitirem. Manifestos sem `version`, ou com a versão 1, usam o formato
anterior: execute [`cerne migrate`](docs/pt-BR/commands.md#cerne-migrate) uma vez para convertê-los.

Uma entrada também pode declarar uma `origin`, gravada somente por um `cerne origin set <nome>`
explícito, para que o `cerne restore` obtenha os repositórios em outra máquina. Ela fica visível a
quem tiver acesso ao repositório knowledge.

Com um workflow selecionado, o manifesto também contém `"workflow":{"provider":"speckit"}` ou
`"workflow":{"provider":"openspec"}`. Estado de instalação, versão e escolha local de agente não
são guardados no manifesto.

## Referência dos comandos

Consulte a [referência completa dos comandos do Cerne](docs/pt-BR/commands.md).

## Códigos de saída e streams

| Código | Significado |
| --- | --- |
| `0` | Sucesso, ajuda, workspace saudável, somente avisos ou status pendente consultado com sucesso |
| `1` | Falha operacional ou erro bloqueante encontrado pelo `doctor` |
| `2` | Uso inválido do comando ou nome de projeto inválido |

Saídas normais e ajuda usam stdout. Erros de uso e falhas operacionais usam stderr. Os relatórios do
`doctor`, inclusive com erros bloqueantes, usam stdout para manter o diagnóstico em um único stream.

`doctor` e `status` colorem o ícone de severidade (`✓`/`!`/`✗`) quando stdout é um terminal
interativo. Defina [`NO_COLOR`](https://no-color.org) (qualquer valor não vazio) ou redirecione a
saída para desativar a cor; o ícone permanece, e a saída `--json` nunca é colorida.

Quando stdout é um terminal interativo, `doctor`, `status` e `context` também ganham régua de seção
com título, uma única coluna de valores alinhada em toda a saída do comando, título em negrito e
rótulos/caminhos esmaecidos; `cerne --version` mostra um pequeno banner "CERNE". `NO_COLOR` remove
só cor, negrito e esmaecido — a régua e o alinhamento continuam. Redirecionar a saída (pipe, arquivo,
CI) desativa tudo isso e mantém a saída byte a byte idêntica a uma versão sem esse acabamento.

## Segurança e privacidade

- `doctor` e `status` são somente de leitura.
- `link` atualiza apenas `knowledge/cerne.json`, depois que todas as validações passam.
- O setup usa argumentos fixos, não usa shell, recebe ambiente reduzido, HOME/perfil temporário do
  provider e desabilita a telemetria do OpenSpec. Não recebe o caminho de source e não registra a
  saída bruta do provider. O provider ainda é um executável local: use somente instalações confiáveis.
- O clone usa argumentos Git fixos sem shell, allowlist de protocolos, staging privado e promoção
  sem substituição. Origem e saída Git bruta não entram na saída do Cerne nem na auditoria, e
  clonar nunca grava a origem no manifesto; a autenticação permanece externa e o Git mantém a origem como remoto `origin`.
- `restore` mantém o audit privado em `~/.cerne/audit`, valida os dois limites Git e usa rollback
  por identidade com promoção sem substituição. Origens declaradas no manifesto são exibidas e só são
  usadas após confirmação ou com `--use-declared-origins`.
- `origin set` é o único comando que grava uma origem no manifesto. Aceita somente `https` e `ssh` sem
  credenciais, query ou fragmento, e nunca exibe a URL.
- `skill install` escreve somente no perfil do agente autorizado, valida o pacote oficial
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

## Projeto técnico

O código mantém responsabilidades pequenas e explícitas:

```text
cmd/cerne/          argumentos, saída do terminal e códigos de saída
internal/workspace/ regras de domínio e operações do workspace
internal/gitexec/   adaptador para o executável Git local
internal/filecheck/ verificações multiplataforma de permissões
internal/workflowexec/ adaptadores para executáveis locais opcionais de workflow
internal/skillinstall/ instalação global explícita das skills oficiais
internal/delegation/ fluxos, papéis, escolhas locais, verificação e auditoria dos passos delegados
internal/runtimeexec/ adaptadores que executam os agentes e aplicam os limites que cada um oferece
internal/chathook/  hook de triagem na configuração do Claude Code e do Codex
```

A implementação prefere a biblioteca padrão de Go. Comportamentos específicos de sistema de
arquivos são isolados com build tags. O CI executa os testes em Linux, Windows e macOS. O domínio é
separado da impressão no terminal para permitir reutilização em interfaces futuras.

## Desenvolvimento

```sh
go build -o cerne ./cmd/cerne
go install ./cmd/cerne
go test ./...
go test -count=1 ./...
go vet ./...
gofmt -w <arquivos-go-alterados>
```

Atalhos equivalentes estão disponíveis via `make build`, `make install-local`, `make test`,
`make test-fresh`, `make vet`, `make fmt` e `make check`. Use `make install-path` para ver onde
`make install-local` disponibiliza o executável. Para instalar em outro diretório, defina `GOBIN`,
por exemplo `GOBIN=/tmp/bin make install-local`.

Os testes usam o pacote `testing`, diretórios temporários e apenas repositórios Git locais. Eles não
dependem de rede nem credenciais.

## Como contribuir

Contribuições são bem-vindas:

1. Abra uma issue ou discuta o comportamento antes de uma alteração grande.
2. Crie uma branch focada e mantenha as regras de domínio fora da impressão do terminal.
3. Adicione ou atualize um teste que falhe sem a mudança proposta.
4. Execute `gofmt`, `go vet ./...` e `go test -count=1 ./...`.
5. Abra um pull request explicando o objetivo, a issue, os comandos de
   validação e qualquer impacto de compatibilidade no CLI.

Use assuntos curtos no estilo Conventional Commits, como `feat: add command` ou
`fix: preserve manifest`.

Para dúvidas e relatos de erros, [abra uma issue](https://github.com/WilliamSampaio/cerne/issues/new).

O histórico de versões está documentado em [CHANGELOG.md](CHANGELOG.md).

## Roadmap e escopo

O escopo atual inclui criação com source vazio, vinculado ou clonado, bootstrap opcional de
workflow, validação, status local, vínculo de source, descoberta de produto opcional para Codex e
Claude e triagem opcional dos pedidos feitos no Claude Code ou no Codex, com cada passo delegado a um
agente local. Futuramente, o Cerne poderá ampliar a coordenação auditável de agentes para documentação,
implementação, validação e manutenção, sem depender de modelos, agentes ou fornecedores
específicos.

O próprio Cerne nunca faz commit, push nem abre pull requests. Administração de hospedagem remota,
merge, publicação, deploy e interface gráfica também não fazem parte do CLI atual.

## Licença

O Cerne é distribuído sob a [Licença MIT](LICENSE).
