# Solução de problemas

[English](../en/troubleshooting.md) · **Português (Brasil)** ·
[Español](../es/troubleshooting.md)

[Começando](getting-started.md) · [Comandos](commands.md)

O Cerne envia erros e a `correção:` sugerida para stderr. Siga primeiro essa correção.

## O comando `cerne` ou o Git não é encontrado

Se o shell não encontrar `cerne`, adicione o diretório `GOBIN` ou `GOPATH/bin` do Go ao `PATH`.
Confirme a instalação com:

```sh
cerne --version
```

Para `erro: Git indisponível`, instale o Git e verifique se `git --version` funciona no mesmo shell.

## O `cerne setup` precisa de um terminal

O assistente faz perguntas, e por isso é recusado em scripts, pipes e CI. Use os comandos listados na
mensagem, descritos em [passo a passo sem o assistente](getting-started.md#passo-a-passo-sem-o-assistente).

## O `cerne setup` diz que o cerne não está no `PATH`

O chat chama o `cerne` a cada mensagem, e por isso a triagem precisa dele no `PATH`. Acrescente a pasta mostrada
na mensagem ao arquivo de inicialização do shell, abra um terminal novo e execute `cerne setup` de novo.

## Workspace não localizado

`erro: workspace Cerne não localizado` significa que o diretório atual não está dentro de um
workspace que contenha `knowledge/cerne.json`. Entre no workspace antes de executar `status`,
`context`, `link` ou `workflow setup`. Se você ainda não tem um, a correção mostra como obtê-lo:
crie com `cerne init <nome-do-projeto>` ou restaure nesta máquina com
`cerne restore <origem-knowledge>`.

O `cerne doctor` é diferente: execute-o na raiz do workspace.

```sh
cd meu-projeto
cerne doctor
cerne context
```

Se `knowledge/cerne.json` foi removido ou danificado, restaure-o pelo repositório knowledge antes de
continuar.

## O `init` recusa o destino

O Cerne nunca substitui conteúdo existente. Use um nome de projeto cujo destino não exista ou seja
um diretório regular vazio. Inspecione o diretório antes de remover qualquer coisa.

Uma aplicação local existente deve ser vinculada em vez de usada como destino:

```sh
cerne init meu-projeto --source ../aplicacao-existente
```

## Um repositório local é recusado

O caminho usado em `--source` ou `link` deve ser a raiz de um repositório Git existente, não-bare e
com working tree. Ele deve ser independente de `knowledge` e não pode sobrepor caminhos protegidos
do workspace.

```sh
git -C ../aplicacao-existente status
cerne link ../aplicacao-existente
```

Dentro do workspace, a pasta precisa estar na raiz e ter o nome do repositório. Use `--replace` somente
quando outra pasta já estiver registrada com o mesmo nome. Ele substitui a entrada no manifesto, não os
repositórios.

## O setup do workflow está pendente ou falha

Se o `init` informar que o executável `specify` ou `openspec` está ausente, o workspace ainda foi
criado. Instale separadamente o provider escolhido e execute dentro do workspace:

```sh
cerne workflow setup
```

Para `estrutura do workflow inválida ou parcial`, não repita o setup indefinidamente. Inspecione e
corrija o diretório parcial pertencente ao provider e execute `cerne doctor` antes de tentar outra
vez.

## Um clone deixa o workspace incompleto

Uma falha depois do início do clone pode preservar `knowledge` e sua auditoria sanitizada, deixando
o workspace incompleto. Primeiro inspecione o registro:

```text
knowledge/runs/source-clone.json
```

Depois, vincule um repositório local válido com `cerne link` ou remova manualmente o workspace incompleto após confirmar
que ele não contém nada necessário. O `init` não possui modo de retomada.

## Atualizar projetos de uma versão anterior

Instale a versão nova e execute na raiz de cada projeto:

```sh
cerne setup
```

Ele mostra o que está desatualizado e atualiza depois que você confirma. Se o manifesto ainda usa um formato antigo, o
`cerne setup` avisa e aponta para a seção abaixo; ele não o converte.

## O manifesto usa um formato antigo

Comandos que informam `manifesto usa um formato anterior ao 3` exigem que `knowledge/cerne.json` seja
reescrito à mão, uma vez. O Cerne 0.23.0 não o converte mais. O formato 3 lista cada repositório de
código em `repositories`, com `version` igual a `3`:

```json
{
  "name": "meu-projeto",
  "version": 3,
  "repositories": [
    { "name": "api", "origin": "git@host:org/api.git" },
    { "name": "docs", "path": "../../compartilhado/docs" }
  ]
}
```

- `name` é a pasta `<raiz>/<nome>`. Mova ou renomeie a pasta do antigo `source` para combinar, ou
  deixe-a onde está e declare `path`.
- `path` só existe para pastas fora da raiz do workspace.
- `origin` é opcional; `cerne link <pasta>` o grava a partir do remoto `origin`.
- Remova `primary` e o campo `source` do topo; o Cerne recusa campos desconhecidos e nomeia o que encontrou.

Depois rode `cerne doctor`, revise e faça commit do `cerne.json` no repositório knowledge. A partir daí,
todos naquele workspace precisam do Cerne 0.23.0 ou mais novo.

O `cerne restore` também recusa um knowledge em formato antigo. Reescreva-o em um clone temporário e
restaure de novo após o push.

## O `restore` falha

O destino derivado do manifesto restaurado não pode existir. Autenticação e acesso remoto são
responsabilidade do Git; confirme que as origens funcionam com sua configuração normal do Git.

Só os repositórios com `origin` e sem `path` são clonados; os outros aparecem no fim com o comando
`cerne link` que os registra de novo. Sem um terminal, como em um script, informe `--use-declared-origins`.

O restore não possui modo de retomada. Leia a correção exibida e o registro privado em
`~/.cerne/audit`, corrija a causa e tente novamente. O Cerne não substitui um destino existente
durante a recuperação.

## O pacote da skill do agente não está disponível

`erro: pacote oficial cerne-skills incorporado está inacessível` significa que o pacote incorporado não
pôde ser materializado ou validado. Verifique o acesso ao diretório temporário do sistema e reinstale o
Cerne antes de repetir `cerne skill install <codex|claude|antigravity>`.

## A skill da máquina está desatualizada

`cerne skill install` instala no workspace, mas o Claude Code continuaria usando a cópia mais antiga da sua pasta
pessoal. Atualize essa cópia com o comando mostrado na correção, ou deixe o `cerne setup` fazer isso:

```sh
cerne skill install claude cerne-context --global
```

Se o Cerne não instalou essa cópia, atualize-a ou mova-a você mesmo.

## A triagem está instalada no Codex, mas nunca agiu

`cerne triage status` mostra `instalada; ainda não agiu, aprove o hook com /hooks no Codex`. Verifique estas
causas, nesta ordem:

- O hook não foi aprovado: abra o Codex, execute `/hooks` e aprove o hook do Cerne.
- O chat foi aberto antes da instalação: abra um novo.
- O chat foi aberto fora do workspace: abra-o na raiz do workspace. Um repositório vinculado de outro
  diretório com `--source` ou `link` fica fora do workspace.

Depois, envie uma mensagem e execute `cerne triage status` de novo.

## O Codex recusa um passo que escreve sem perguntar

Um passo que escreve precisa da sua aprovação. Se a sessão do Codex não consegue mostrar o pedido, o passo é
recusado. Inicie o Codex de modo que ele possa perguntar:

```sh
codex -a on-request
```

## Um passo é recusado

`erro: role-unbound`, `erro: runtime-unavailable` e `erro: runtime-blocked` significam que nenhum agente foi
iniciado. Veja as escolhas atuais com `cerne runtime list`:

| Código | Causa | Correção |
| --- | --- | --- |
| `role-unbound` | Nenhum runtime foi escolhido para o papel | Escolha um com `cerne runtime set <papel> <runtime>`, ou deixe o chat cumprir o papel |
| `runtime-unavailable` | O comando do agente não está no `PATH` visto pelo chat | Instale o agente, ou corrija o `PATH` e reabra o chat; você também pode escolher outro |
| `runtime-blocked` | O runtime está impedido neste workspace | Libere-o com `cerne runtime unblock <runtime>`, ou escolha outro |

## Um passo termina com `violation`

Ao final, o Cerne encontrou algo que o passo não pode fazer, como alterar arquivos quando ele só lê
ou criar um commit. Edições que você fez durante o passo também podem causar isso. Nada foi revertido, e a
resposta do agente ainda pode ser útil.

O resultado lista cada caso em `violations` e os arquivos em `changes`. Antes de decidir o que manter, revise
cada repositório:

```sh
git -C knowledge status
git -C knowledge diff
git -C minha-app status
git -C minha-app diff
```

Para `commit-created`, use também `git log`. Para repositórios vinculados de outro diretório, use os
caminhos mostrados por `cerne context`. A verificação não cobre arquivos
ignorados pelo Git nem arquivos fora dos repositórios registrados.

## Seus fluxos ou papéis próprios são ignorados

Os fluxos e papéis do knowledge do workspace só são usados depois que você os aceita nesta máquina. Confira
os arquivos e corrija o que for apontado:

```sh
cerne pipeline validate
```

Revise o conteúdo, porque ele se torna instrução para agentes, e depois aceite:

```sh
cerne triage accept
```

Um arquivo inválido continua sem uso depois do aceite, até você corrigi-lo.

## `bwrap` ou `socat` não está instalado

Isso não é um erro. O Claude cumpre passos que escrevem em todos os sistemas. No Linux, quando os dois estão
no `PATH`, o Cerne também usa um sandbox que reduz o que os comandos executados pelo Claude alcançam. Sem
qualquer um deles, o passo roda sem essa proteção adicional. Para tê-la, instale os dois com o gerenciador de
pacotes da sua distribuição.
