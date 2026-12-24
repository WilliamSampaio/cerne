# Começando com o Cerne

[English](../en/getting-started.md) · **Português (Brasil)** ·
[Español](../es/getting-started.md)

Para o Cerne v0.23.0 (manifesto v3). [Sugira uma correção](https://github.com/WilliamSampaio/cerne/issues/new).

O Cerne mantém as especificações, decisões e instruções de IA de um projeto em um repositório Git
`knowledge`, separado dos repositórios de código, para que pessoas e agentes trabalhem com o
mesmo contexto sem misturar os dois. A raiz do workspace conecta esses repositórios e não é um
repositório Git. O Cerne não faz commit, push, publicação ou deploy do seu trabalho.

## Instale

Você precisa do Git no `PATH` e de Linux, macOS ou Windows (com Go no Windows).

No Linux e macOS, instale o binário standalone mais recente sem Go:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
~/.local/bin/cerne --version
```

O instalador escreve somente `~/.local/bin/cerne`, nunca usa `sudo` e nunca edita arquivos de
perfil do shell. Se `~/.local/bin` não estiver no `PATH`, adicione manualmente. Para versões fixas
ou instalação manual, consulte [Instalação](../../README.pt-BR.md#instalação). Para remover o Cerne,
consulte [Desinstale](#desinstale).

Para instalar com Go (necessário no Windows):

```sh
go install github.com/WilliamSampaio/cerne-cli/cmd/cerne@latest
cerne --version
```

O Go instala o binário em `GOBIN` ou em `GOPATH/bin`. Adicione esse diretório ao `PATH` caso `cerne`
não seja encontrado. As mensagens da CLI são em inglês por padrão; consulte
[Idioma](../../README.pt-BR.md#idioma) para mudar para português do Brasil.

## Configure com `cerne setup`

Execute `cerne setup` dentro do repositório Git do seu projeto (ou em qualquer pasta para um projeto
novo):

```sh
cd minha-app
cerne setup
```

O assistente verifica o que está instalado e faz no máximo cinco perguntas, cada uma com uma
sugestão aceita com Enter:

1. **Onde está o código** — repositório atual, outro caminho, clonar uma origem ou projeto novo.
2. **Onde criar o workspace** — sugerido ao lado do repositório (`../minha-app-workspace`).
3. **Em qual chat você conversa** — Claude Code ou Codex.
4. **Quem escreve o código** — este chat ou outro agente instalado.
5. **Qual workflow de especificação usar** — `Agora não`, Spec Kit ou OpenSpec.

Nada muda antes de você confirmar o resumo. Recusar, pressionar Esc ou Ctrl-C, ou fechar a entrada
mantém todos os arquivos intactos.

> **Privacidade:** Quando um agente trabalha em um passo, a tarefa e os arquivos lidos podem ser
> enviados ao fornecedor dele. O Cerne nunca faz commit nem push; revisar e fazer commit cabe a você.

## Abra o chat e faça seu primeiro pedido

Quando o `cerne setup` termina, ele mostra o comando para abrir o chat na raiz do workspace, por
exemplo:

```sh
cd ../minha-app-workspace && claude
```

Abra sempre o chat na raiz do workspace para que ele carregue as skills do workspace e a triagem.

- **Somente no Codex:** abra o Codex, execute `/hooks` e aprove o hook do Cerne antes de enviar uma
  mensagem. Até lá, o Codex o ignora.

Peça uma alteração em palavras simples, por exemplo: *"O desconto está sendo aplicado duas vezes.
Corrija."* O chat escolhe um fluxo, executa passos somente leitura sem perguntar e pede sua aprovação
antes de delegar um passo que escreve.

Para desligar a triagem neste workspace ou removê-la do chat:

```sh
cerne triage off
cerne triage uninstall claude
```

## Entenda a estrutura

```text
minha-app-workspace/
├── knowledge/
│   ├── .git/
│   ├── cerne.json
│   ├── README.md
│   ├── product/
│   ├── specs/
│   ├── decisions/
│   ├── policies/
│   └── runs/
└── minha-app/
    └── .git/
```

`minha-app/` aparece com `--clone`, com o nome tirado da origem. Com `--source`, que o assistente usa para
o seu repositório atual, o código fica onde está; sem nenhuma das opções, só existe o `knowledge`.

Comece por `knowledge/README.md`; ele usa seu idioma efetivo (`en` ou `pt-BR`) e explica as
coleções e os limites. Trabalhe com `knowledge` e cada repositório de código como repositórios Git separados: cada um
tem seu próprio histórico, branches e remotos. Nunca guarde credenciais ou segredos em nenhum deles.

## Conclua ou atualize um workspace existente

Execute `cerne setup` dentro de um workspace existente para ver o que está pronto e agir somente no
que falta ou está desatualizado:

- registrar origens que faltam no manifesto ou mudaram (`cerne link`);
- atualizar skills do Cerne desatualizadas nos chats conectados;
- reinstalar hooks de triagem alterados;
- preparar um workflow declarado ou adotar Spec Kit ou OpenSpec quando nenhum está declarado.

Se tudo estiver pronto, o `cerne setup` não altera nada.

## Passo a passo sem o assistente

Para scripts ou automação, cada etapa tem um comando próprio:

```sh
cerne init meu-projeto --source ../minha-app
cd meu-projeto
cerne workflow setup --provider speckit --runtime claude
cerne skill install claude
cerne triage install claude
cerne runtime set implementer codex --workspace
```

Use `cerne init meu-projeto` para um projeto vazio, `--source <pasta>` para vincular código existente ou
`--clone <origem>` para clonar um repositório remoto. Confira o workspace a qualquer momento com `cerne`, `cerne status` ou `cerne doctor`.

## Restaure um workspace existente

`cerne link`, `cerne init --source` e `cerne init --clone` registram a origem de cada repositório no
manifesto, então basta a origem do `knowledge`. O Cerne mostra o que vai clonar e pede confirmação:

```sh
cerne restore git@host:org/knowledge.git
```

Repositórios sem origem, ou fora da raiz do workspace, aparecem no fim com o comando `cerne link` que
os registra de novo.

O Cerne cria um novo destino e se recusa a substituir um destino existente.

## Desinstale

```sh
cerne uninstall --dry-run
cerne uninstall
```

O primeiro comando só mostra o que seria removido e mantido. O segundo mostra a mesma lista e pergunta
antes de mudar qualquer coisa. Depois, o Cerne remove, nesta ordem:

1. o hook e as permissões dele no Claude Code e no Codex;
2. as skills que ele instalou para todos os projetos;
3. a configuração e o histórico dele em `~/.cerne`;
4. o próprio programa. No Windows, ou se outra ferramenta o instalou, o Cerne mostra o arquivo para
   você apagar.

Seus projetos nunca são alterados: `knowledge`, código e skills do workspace ficam onde estão. As skills
que você alterou são mantidas, e o Cerne pergunta antes de apagar seus próprios fluxos e papéis. Em
scripts, use `--yes`, que também os mantém.

Se uma etapa falhar, o programa permanece, para você resolver a causa e executar o comando de novo.

O Cerne deixa para você:

- **O autocompletar** que você acrescentou ao `~/.bashrc` ou ao `~/.zshrc`.
- **As skills do workspace**, em `.claude/skills` e `.agents/skills`. Você pode apagar as pastas que contêm
  `.cerne-install.json`.
- **O registro do Codex** da sua aprovação do hook, em `config.toml`, em `[hooks.state]`.

**Apagou o programa à mão?** Os chats continuam chamando um hook que não existe mais. Reinstale o Cerne e
execute `cerne uninstall`.

## Detalhes dos comandos

Consulte a [referência dos comandos](commands.md), os
[códigos de saída](../../README.pt-BR.md#códigos-de-saída-e-streams) e as regras de
[segurança e privacidade](safety.md). Para orientações de
recuperação, consulte a [solução de problemas](troubleshooting.md).
