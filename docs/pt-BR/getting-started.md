# Começando com o Cerne

[English](../en/getting-started.md) · **Português (Brasil)** ·
[Español](../es/getting-started.md)

Para o Cerne v0.16.0 (manifesto v2). [Sugira uma correção](https://github.com/WilliamSampaio/cerne/issues/new).

O Cerne administra um workspace de software com dois repositórios Git independentes:

- `knowledge` guarda contexto de produto, decisões, políticas e registros de execução. Normalmente
  é privado.
- `source` guarda o código-fonte da aplicação.

A raiz do workspace conecta esses repositórios, mas não é um repositório Git. O Cerne não faz
commit, push, publicação ou deploy do seu trabalho.

## Antes de começar

Você precisa do Git no `PATH` e de Linux, Windows ou macOS.

No Linux e macOS, instale o binário standalone estável mais recente sem Go:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
~/.local/bin/cerne --version
```

Para inspecionar o instalador antes:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh
```

Instale uma versão fixa:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/download/vX.Y.Z/install.sh |
  sh -s -- --version vX.Y.Z
```

O instalador escreve somente `~/.local/bin/cerne`, nunca usa `sudo` e nunca edita arquivos de
perfil do shell. Se `~/.local/bin` não estiver no `PATH`, adicione manualmente. Remova o Cerne com:

```sh
rm ~/.local/bin/cerne
```

Para instalação manual, baixe o arquivo compatível e `checksums.txt` na release do GitHub,
verifique o SHA-256, extraia `cerne` e coloque-o em um diretório no `PATH`.

Para instalar o Cerne com Go:

```sh
go install github.com/WilliamSampaio/cerne-cli/cmd/cerne@latest
cerne --version
```

O Go instala o binário em `GOBIN` ou em `GOPATH/bin` quando `GOBIN` não está definido. Adicione esse
diretório ao `PATH` caso o comando `cerne` não seja encontrado.

## Crie seu workspace

Escolha o comando que representa onde seu código-fonte está agora:

| Ponto de partida | Comando | O que acontece |
| --- | --- | --- |
| Projeto novo | `cerne init meu-projeto` | Cria repositórios `knowledge` e `source` vazios. |
| Repositório local existente | `cerne init meu-projeto --source ../minha-app` | Vincula o repositório sem movê-lo ou alterá-lo. |
| Repositório remoto existente | `cerne init meu-projeto --clone git@host:org/minha-app.git` | Clona o repositório no workspace como `source`. |

Entre no workspace e verifique sua estrutura:

```sh
cd meu-projeto
cerne doctor
cerne status
cerne context
```

`doctor` valida a estrutura e os limites de segurança do workspace. `status` resume o estado local
do Git nos dois repositórios e termina com o próximo comando sugerido. `context` mostra os caminhos e o workflow opcional detectado pelo
Cerne. Esses comandos são somente leitura.

## Entenda a estrutura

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

Comece por `knowledge/README.md`; ele usa o idioma efetivo `en` ou `pt-BR` e explica as coleções, os
limites entre os repositórios e os comandos seguros de inspeção sem depender de workflow ou agente.

Trabalhe com `knowledge` e `source` como repositórios separados: cada um tem seu próprio histórico,
branches, commits e remotos. Não armazene credenciais ou segredos em nenhum deles.

## Workflow opcional

Você pode preparar um workflow de especificação compatível ao criar o workspace:

```sh
cerne init meu-projeto --workflow speckit
cerne init meu-projeto --workflow openspec
```

O Cerne usa uma instalação local existente do `specify` ou `openspec`; ele nunca instala ou atualiza
essas ferramentas. Se o executável não estiver disponível durante a criação, instale-o separadamente
e depois execute:

```sh
cerne workflow setup
```

Para instalar também as skills opcionais do Cerne para um agente, use o instalador com `--runtime`:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh |
  sh -s -- --runtime codex
```

`--runtime codex` e `--runtime claude` instalam todas as skills oficiais compatíveis; `--runtime gemini`
instala a skill de fluxo Git. Todos também recebem a skill de terceiros
[`repo-polish`](https://github.com/WilliamSampaio/repo-polish), baixada em versão fixada.
Se o Cerne já estiver instalado, rode
`cerne skill install <codex|claude|gemini>`.

## Restaure um workspace existente

Se o manifesto [declara as origens](commands.md#cerne-origin-setunset-nome) dos repositórios de código,
basta a origem do `knowledge`. O Cerne mostra o que vai clonar e pede confirmação:

```sh
cerne restore git@host:org/knowledge.git
```

Para declará-las antes, execute `cerne origin set source` no workspace e faça commit e push do
repositório knowledge. Sem origem declarada, informe uma origem ou um caminho local para `source`:

```sh
cerne restore git@host:org/knowledge.git --clone git@host:org/source.git
cerne restore ../knowledge.git --source ../source-existente
```

O Cerne cria um novo destino e se recusa a substituir um destino existente.

## Detalhes dos comandos

Consulte a [referência dos comandos](commands.md), os
[códigos de saída](../../README.pt-BR.md#códigos-de-saída-e-streams) e as regras de
[segurança e privacidade](../../README.pt-BR.md#segurança-e-privacidade). Para orientações de
recuperação, consulte a [solução de problemas](troubleshooting.md).
