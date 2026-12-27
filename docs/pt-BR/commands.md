# Referência dos comandos

[English](../en/commands.md) · **Português (Brasil)** · [Español](../es/commands.md)

[Começando](getting-started.md) · [Solução de problemas](troubleshooting.md)

Execute `cerne <comando> --help` para consultar o contrato completo implementado pela sua versão
instalada.

<!-- AUTO-GENERATED: manter sincronizado com cmd/cerne/ e os contratos do CLI. -->

## Instalador standalone

Releases para Linux e macOS publicam `install.sh`, `checksums.txt` e binários para `amd64` e `arm64`. O
instalador aceita `--version <version>`, `--runtime <codex|claude|antigravity>` e `--help`. Ele instala
somente `~/.local/bin/cerne`, verifica SHA-256 e a versão reportada pelo binário antes da promoção,
recusa destino como diretório ou symlink, nunca usa `sudo` e nunca edita arquivos de perfil do shell.

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
```

## Opções globais

- `cerne --help` exibe os comandos disponíveis e as opções globais.
- `cerne --version` exibe a versão instalada como identificador SemVer estável.
- `cerne --lang <en|pt-BR> ...` seleciona o idioma somente naquela execução, sem salvá-lo.

`CERNE_LANG` oferece a mesma substituição temporária. A precedência é `--lang`, `CERNE_LANG`,
preferência salva e, por fim, `en`. A seleção altera apenas textos destinados a pessoas; comandos,
flags, campos JSON, identificadores, códigos de saída e `--version` permanecem estáveis.

## `cerne config <set language <en|pt-BR>|get language|unset language>`

Administra a preferência de idioma do usuário atual em `~/.cerne/config.json`. `set` persiste um
idioma suportado, `get` exibe o valor salvo e `unset` remove a preferência para voltar ao padrão de
compatibilidade. Para reparar uma configuração regular inválida, use uma seleção temporária, por
exemplo:

```sh
cerne --lang pt-BR config set language pt-BR
```

O Cerne recusa links simbólicos e caminhos de configuração inseguros em vez de segui-los.

## `cerne`

Sem argumentos, em um terminal, mostra a versão e, dentro de um workspace, o que está pronto, desatualizado ou
ausente, com um único próximo passo. Só lê arquivos locais e retorna status `0`. Redirecionado, é uso
inválido: a mensagem vai para stderr com status `2`.

## `cerne setup [--plain]`

Completa o workspace mais próximo ou cria um, se não houver. Faz no máximo cinco perguntas (onde está o código,
onde criar o workspace, qual chat você usa, quem escreve o código e qual workflow de especificação) e pula as
que o workspace já responde ou que têm uma única opção. Cada sugestão é aceita com Enter.

Em um workspace existente, também propõe converter um manifesto antigo, atualizar as skills do Cerne
desatualizadas em todos os chats conectados, reinstalar uma triagem alterada e preparar um workflow declarado.
Com um manifesto antigo, há uma pergunta a mais: depois da conversão, todos no workspace precisam do Cerne
0.16.0 ou mais novo.

Antes de alterar qualquer coisa, lista cada efeito com o comando equivalente, os arquivos que mudam na sua pasta
pessoal e o acesso à rede, e pede uma confirmação. Executa os mesmos comandos descritos nesta referência, com
suas verificações e registros de auditoria. A escolha de quem escreve o código vale para este workspace.

| Situação | Resultado |
| --- | --- |
| Recusa, Esc, Ctrl-C ou fim da entrada antes de confirmar | Nada muda, status `0` |
| Uma etapa falha ou é interrompida | As concluídas ficam, as que dependem dela não são executadas, status `1`; execute de novo para continuar |
| Nada está faltando | Nada muda, status `0` |
| stdin ou stdout não é um terminal | Recusa com os comandos equivalentes, status `1` |

Escolha com as setas, `j`/`k` ou números. `--plain`, ou `TERM=dumb`, usa listas numeradas, que também servem a
leitores de tela. A triagem precisa do `cerne` no `PATH`. O assistente nunca instala agentes ou ferramentas de
workflow, inicia um agente, faz commit ou push, nem altera seu código.

## `cerne init <project-name> [--source <pasta> | --clone <origem>] [--workflow ... [--runtime ...]]`

Cria um workspace abaixo do diretório atual. O destino deve estar ausente ou ser um diretório
regular vazio; links simbólicos e destinos não vazios são recusados. Conteúdo existente nunca é
substituído. Em caso de falha, o Cerne desfaz somente os artefatos criados naquela tentativa.
Todo knowledge novo inclui um `README.md` neutro ao workflow no idioma efetivo `en` ou `pt-BR`, com
a finalidade das coleções, os limites entre os repositórios e comandos seguros de inspeção.

O nome usa de 1 a 255 caracteres ASCII, começa com letra ou número e pode continuar com letras,
números, `.`, `_` ou `-`. Nomes reservados do Windows e nomes terminados em `.` são recusados.
Sem `--workflow`, o comportamento não muda. Com ele, o Cerne executa o provider instalado somente
em knowledge e sem interação. `--runtime codex|claude` é aceito somente com `--workflow speckit`;
ele prepara descoberta local para aquela invocação sem persistir o agente. Executável ausente gera
aviso; falha de um provider executado preserva o workspace base e retorna erro operacional.

Sem `--source` nem `--clone`, o init cria só o `knowledge`; registre os repositórios de código depois
com [`cerne link`](#cerne-link-pasta---as-nome---replace).

`--source <pasta>` vincula um working tree local existente, com o nome da pasta, sem modificá-lo.
`--clone <origem>` clona em `<raiz>/<nome>`, em que o nome é o último trecho da origem sem `.git`. Um
nome fora da regra, ou `knowledge`, é uso inválido (status `2`) antes de qualquer efeito. `--clone`
recusa HTTP, `git://`, `ext::`, helpers desconhecidos, entradas parecidas com opções, credenciais
embutidas, query e fragmento antes de executar o Git. Autenticação, redirecionamentos e filtros de
checkout seguem o comportamento do Git; o Cerne desabilita prompts controláveis, mas helpers externos
ainda podem falhar ou agir fora do controle portátil do CLI. O clone não adiciona depth, branch,
submódulos, LFS, push ou fetch extra. Qualquer das opções pode ser combinada com `--workflow`; as duas
continuam exclusivas.

Nos dois casos, um remoto `origin` com uma única URL `https` ou `ssh` sem credenciais é gravado no
manifesto, como faz o `cerne link`. A saída diz que a origem foi registrada e nunca a mostra.

Cada clone iniciado cria antes uma auditoria sanitizada em `knowledge/runs/source-clone.json`.
Falha anterior ao clone desfaz a tentativa. Falha posterior preserva knowledge e a auditoria, remove
somente o staging privado do Cerne e informa workspace incompleto. A promoção nunca substitui uma
pasta concorrente; se a auditoria final falhar após a promoção, o clone válido permanece.

## `cerne restore <origem-knowledge> [--use-declared-origins]`

Clona knowledge, lê `cerne.json` e então clona em `<raiz>/<nome>` cada repositório que tem `origin` e
não tem `path`. Repositórios com `path`, ou sem origem, não são clonados: aparecem no fim com o comando
`cerne link` que os registra de novo. Todo destino precisa estar ausente. Layouts existentes,
concorrentes, sobrepostos, com links simbólicos, parciais, com workflow desconhecido ou sem
independência são recusados e nunca substituídos. Um workflow declarado como pronto ou pendente é
preservado, mas nunca executado.

Em um terminal, antes do primeiro clone de código, o restore exibe em stderr o nome, a origem e o
destino de cada repositório e pede confirmação. Só `s`, `sim`, `y` ou `yes` autorizam; qualquer outra
resposta, fim da entrada ou interrupção no prompt cancela e desfaz. Sem terminal, `--use-declared-origins`
é obrigatório; sem ele o comando é uso inválido, status `2`, e nenhum repositório é acessado. As antigas
opções `--source` e `--clone` foram removidas e terminam com status `2` e uma explicação.

```sh
cerne restore git@host:org/knowledge.git
cerne restore git@host:org/knowledge.git --use-declared-origins
```

As origens declaradas devem ser `https` ou `ssh` sem credenciais, query ou fragmento. Se algum clone
falhar, o restore inteiro é desfeito. Um knowledge cujo manifesto usa formato anterior ao 3 é recusado;
veja a [solução de problemas](troubleshooting.md#o-manifesto-usa-um-formato-antigo).

Cada tentativa válida inicia antes do Git um registro privado e sanitizado em `~/.cerne/audit`.
Origens, credenciais, saída do Git, argumentos, ambiente e caminhos absolutos de repositórios ficam
de fora. Autenticação e redirecionamentos do clone seguem o Git. A falha desfaz somente os artefatos
cuja identidade ainda pertence à tentativa; repetir o comando é a recuperação suportada — não há modo
de retomada. Sucesso e ajuda usam stdout e status `0`; falhas operacionais, incluindo origem inválida
no manifesto, usam stderr e status `1`; uso inválido usa stderr e status `2`. O restore autoriza só os
clones confirmados: nenhum setup de workflow, agente, push, merge, fetch extra, submódulo, instalação,
publicação ou deploy.

## `cerne skill install <codex|claude|antigravity> [cerne-context|repo-polish|ponytail] [--global]`

Sem argumento de skill, instala todo o portfólio compatível. Codex e Claude recebem `cerne-context`.
Todos os agentes também recebem as skills de terceiros `repo-polish` e `ponytail`. Com argumento de skill, instala exatamente
aquela skill.

| Agente | No workspace (padrão) | Na máquina (`--global`) |
| --- | --- | --- |
| Claude Code | `.claude/skills` | `~/.claude/skills` |
| Codex | `.agents/skills` | `~/.codex/skills` |
| Antigravity | `.agents/skills` | `~/.gemini/config/skills` |

Por padrão, as skills vão para a raiz do workspace mais próximo e afetam só aquele projeto. Abra o agente nessa
raiz: ele não as procura de dentro de um repositório. Codex e Antigravity dividem a mesma pasta. Fora de um
workspace, o comando é recusado, a menos que você use `--global`, que instala para todos os seus projetos.

O Claude Code sempre prefere a cópia da máquina, e o Codex mostra as duas. Por isso, antes de instalar em um
workspace, o Cerne olha a cópia da máquina de cada skill:

| Cópia da máquina | O que acontece no workspace |
| --- | --- |
| Ausente | A skill é instalada ou atualizada |
| Mesma versão ou mais nova | A da máquina é usada, e nada é instalado |
| Mais antiga | Essa skill não é instalada; atualize-a com `--global`, ou à mão se o Cerne não a instalou |
| Não reconhecida | Essa skill não é instalada; mova a cópia antes |

Uma skill oficial que não pode ser instalada não impede as demais, e o comando retorna status `1`.

Os [passos delegados](#cerne-delegate-readwrite---pipeline-fluxo---stage-passo---task-texto----task-file-arquivo-opções)
recebem a lista das skills do Cerne instaladas que o agente deles ainda não carrega, em qualquer papel e fluxo.
Somente cópias desta versão sem alterações são oferecidas, e os limites do passo prevalecem sobre as skills.

[`repo-polish`](https://github.com/WilliamSampaio/repo-polish) (versão 0.1.2, MIT) avalia a apresentação
de um repositório GitHub; para usá-la é preciso Python 3.11+, Git e internet.
[`ponytail`](https://github.com/DietrichGebert/ponytail) (versão 5.4.0, MIT) muda o modo como o agente escreve código: só neste projeto por padrão, em todos com `--global`. Somente a skill principal e
a licença são instaladas, não os hooks, comandos nem outras skills daquele projeto. Diga `"stop ponytail"`
para desligá-la em uma conversa; apague a pasta da skill para removê-la, e instale o portfólio de novo
para trazê-la de volta.

Este comando não tira do binário nenhuma das duas skills de terceiros: o Cerne as baixa com Git, sem usar credenciais, e só
as instala se o conteúdo corresponder à revisão e à integridade fixadas nesta versão do Cerne. Nenhum
arquivo dessas skills é executado na instalação. O Cerne nunca procura versões mais novas; uma nova
versão fixada chega com uma nova release.

Se você já tem `repo-polish` ou `ponytail`, o Cerne compara o `metadata.version` da sua cópia na máquina com a versão fixada. Ele procura no perfil do agente, seguindo links simbólicos, e para Codex e Antigravity
também em `~/.agents/skills`, que ambos leem. Com a mesma versão ou uma mais nova, o Cerne usa a sua
cópia, não baixa nada e retorna status `0`. Uma cópia mais antiga, ou sem versão legível (incluindo a
cópia da origem da `ponytail`, que não tem versão), é mantida intacta e tratada como falha, conforme
descrito abaixo. O Cerne não verifica nem atualiza cópias que não instalou.

Na instalação do portfólio, as skills de terceiros são instaladas por último. Se o download falhar, a
integridade não conferir ou houver uma cópia existente que não possa ser usada, as skills oficiais
permanecem instaladas, um aviso em stderr explica como tentar de novo e o status é `0`. Pedida pelo
nome, as mesmas falhas retornam status `1`. Depois de instalada e íntegra, repetir o comando não exige
rede. Para receber somente skills oficiais, peça cada uma pelo nome.

Para as skills oficiais, o comando usa o pacote `cerne-skills` incorporado ao binário, sem rede, valida manifesto,
adaptador, entrypoint e schema `cerne.context.v1` antes de copiar e registra auditoria privada em
`~/.cerne/audit` para cada skill instalada.

Uso inválido, incluindo `generic`, caixa diferente, agente ausente ou argumentos extras, retorna
status `2` sem criar auditoria nem alterar arquivos. Falhas operacionais retornam status `1` em
stderr. Reinstalar a mesma versão é no-op; versões gerenciadas diferentes são atualizadas.
`init`, `restore` e `workflow setup` nunca instalam skills por implicação.

## `cerne workflow setup [--provider speckit|openspec] [--runtime codex|claude]`

Localiza o workspace ancestral mais próximo e materializa o provider declarado no manifesto. Não aceita caminho
nem opção de força.

`--provider speckit|openspec` adota um workflow em um workspace que não tem um: o Cerne prepara a estrutura,
valida e só então declara o provider no manifesto. Os documentos existentes continuam como estão. O comando é
recusado se houver outro workflow declarado, se a ferramenta não estiver instalada ou se a estrutura estiver
parcial; nesses casos o manifesto não muda. O Cerne não troca um workspace de provider.

O Spec Kit guarda as especificações em `knowledge/specs` e é dono de `knowledge/.specify`. O OpenSpec as guarda
em `knowledge/openspec/specs` e é dono de `knowledge/openspec`.

Com `--runtime`, o workflow declarado deve ser Spec Kit
e o Cerne prepara ou atualiza a ponte de descoberta na raiz para o agente local escolhido. Cada
subprocesso real de provider ou integração de agente cria um JSON de auditoria sanitizado em
`knowledge/runs`; executável ausente e layout pronto sem setup de agente não criam auditoria. Para
o Codex descobrir a ponte em `.agents/skills`, inicie a sessão na raiz do workspace Cerne, não dentro
de um repositório de código.

## `cerne context [--json] [--repo <nome>]...`

Localiza o workspace ancestral mais próximo e informa paths canônicos de workspace, knowledge,
product, specs, decisions, policies, cada repositório registrado e workflow declarado. `--json` emite o schema estável
versão 1 para skills e scripts. Relatórios saudáveis ou com avisos retornam `0`; relatórios
estruturalmente inválidos continuam válidos e retornam `1`; uso inválido retorna `2` em stderr.

O comando lê somente metadados estruturais. Não lê conteúdo dos repositórios nem arquivos de
agente, executa Git ou providers, consulta remotos ou executáveis, acessa rede ou cria auditoria,
cache, instrução ou alteração no manifesto.

```sh
cerne context
cerne context --json
```


Os repositórios registrados aparecem em `repositories`, cada um com `name`, `path`,
`inside_workspace` e `selected`. Listar não é entregar: por padrão todos vêm com
`"selected": false`. `--repo <nome>` é repetível e marca como selecionados os repositórios que
compõem o escopo da tarefa. Um nome não registrado falha o relatório inteiro, sem produzir contexto
parcial. O campo é omitido quando não há repositórios registrados. O campo `source` está obsoleto:
só é preenchido quando o workspace tem exatamente um repositório, e vale `null` nos demais casos. Leia
`repositories`.

## `cerne doctor`

Executa verificações somente de leitura a partir da raiz: leitura e formato do manifesto,
independência Git, isolamento de versionamento, caminhos do manifesto, diretórios obrigatórios do
knowledge, Git disponível, permissões e versão do manifesto, mais uma verificação por repositório
registrado (existe, é a raiz do próprio Git, está na raiz do workspace com o seu nome ou fora do
workspace, e tem caminho portátil). Um workflow declarado acrescenta uma verificação de estado
pronto, pendente, indisponível, desconhecido, parcial ou com Git aninhado. Nunca corrige o workspace.

## `cerne status`

Localiza o workspace ancestral mais próximo a partir do diretório atual e lê o knowledge e cada
repositório registrado.
Reconhece árvore limpa ou com alterações, detached HEAD e repositórios sem commits. Não executa
fetch nem compara com remotos. Quando o remoto `origin` de um repositório falta no manifesto ou difere
dele, o status mostra um aviso em stderr com o comando `cerne link` que o registra; o endereço nunca
aparece e o manifesto nunca é gravado.

O relatório termina com `Próximo comando:` e o comando sugerido, que nunca é executado:
`cerne workflow setup` quando o workflow declarado ainda não foi preparado, e `cerne context --json`
nos demais casos. Usa o mesmo estado de workflow que `cerne context --json` informa.

Em um terminal, aparecem só as contagens diferentes de zero, e o próximo passo é voltado a uma pessoa:
`cerne setup` enquanto houver algo pendente, ou o comando que abre o chat conectado.

## `cerne link <pasta> [--as <nome>] [--replace]`

Registra no workspace um repositório Git local não-bare com árvore de trabalho. Aceita caminhos
relativos, absolutos e worktrees válidos. O nome é o da pasta, ou o valor de `--as`: único no
workspace sem diferenciar maiúsculas, de 1 a 255 caracteres ASCII começando por letra ou número
(ponto, hífen e sublinhado permitidos) e diferente de `knowledge`.

Dentro do workspace, a pasta precisa estar na raiz e ter o nome do repositório; o manifesto grava
então só o nome. Fora do workspace, o local é gravado em `path`, relativo à raiz do workspace sempre
que a plataforma permitir.

Se o remoto `origin` for uma única URL `https` ou `ssh` sem credenciais, query ou fragmento, ele é
gravado como `origin`, para que o `cerne restore` possa clonar o repositório em outra máquina. Quem tem
acesso ao repositório knowledge pode vê-lo. A saída diz que a origem foi registrada e nunca mostra a
URL. Um remoto com credenciais, formato não suportado ou mais de uma URL gera um aviso e nada é
gravado. Vincular de novo o mesmo repositório atualiza a origem; é assim que se registra um remoto
trocado.

Registrar outra pasta com um nome já usado exige `--replace`, que preserva a posição da entrada na
lista. O candidato não pode compartilhar histórico Git com knowledge nem com outro repositório
registrado, e por isso um worktree de um repositório registrado é recusado. Só
`knowledge/cerne.json` muda, de forma atômica; o repositório não é tocado e nenhum remoto é acessado.

Status 0: registrado, sem alteração ou ajuda. Status 1: falha operacional. Status 2: uso inválido.

## `cerne unlink <nome>`

Remove um repositório do manifesto do workspace. Altera somente `knowledge/cerne.json`: não apaga,
move nem modifica o repositório no disco, e não acessa remotos. Funciona também sobre um vínculo
quebrado — é assim que se limpa um registro cujo diretório não existe mais. `knowledge` é recusado.

Status 0: removido ou ajuda. Status 1: nome não registrado, nome reservado ou falha de escrita.
Status 2: uso inválido.

## Comandos removidos: `cerne origin` e `cerne migrate`

Os dois foram removidos na 0.23.0 e terminam com status 2 e uma explicação. `cerne link`, `cerne init`
e `cerne restore` agora registram a origem; para atualizá-la, rode `cerne link <pasta>` de novo. Para
converter um manifesto antigo, reescreva `knowledge/cerne.json` no formato 3 como descrito na
[solução de problemas](troubleshooting.md#o-manifesto-usa-um-formato-antigo).

## `cerne triage <install <claude|codex>|uninstall <claude|codex>|on|off|accept|status>`

Faz o chat que você já usa classificar cada pedido e, quando ele exige trabalho no projeto, seguir um
fluxo cujos passos podem ser cumpridos por outros agentes. `install` acrescenta um hook à ferramenta de
chat. A cada mensagem enviada dentro de um workspace Cerne, o hook entrega ao agente do chat regras curtas
para classificar o pedido e escolher um fluxo. Fora de um workspace, ou com a triagem desligada, não
acrescenta nada. O Cerne descarta a mensagem sem lê-la nem guardá-la.

As regras orientam o agente a atender sozinho continuações da conversa, perguntas sem relação com o
projeto e pedidos para não delegar. Um comando ou skill explícito também não passa pela triagem, mas
seus passos que implementam ou revisam código usam os papéis que você configurou. Um fluxo que escreve só
começa se você pediu a alteração ou aceitou a proposta. Perguntas sobre o comportamento, os valores ou as
regras do projeto exigem investigação mesmo quando a resposta parece óbvia.

Se o chat acabou de encontrar a causa com evidências e você pede a correção, ele vai direto para a
implementação sem repetir a análise, desde que os arquivos envolvidos não tenham mudado; a revisão
sempre acontece. Se um agente delegado atingir o limite de uso, o chat mostra a causa e o horário de
retorno (quando a ferramenta o informa) e oferece assumir os papéis atribuídos àquela ferramenta pelo
resto da conversa. Nada muda antes do seu aceite, e a configuração continua igual; se ele parou enquanto
escrevia, o chat confere o que ficou e não descarta nada. Ao final de um fluxo, o chat informa o uso de
tokens por passo delegado (ou diz que o uso é desconhecido).

| Chat | Arquivo alterado por `install` | O que é acrescentado |
| --- | --- | --- |
| `claude` | `~/.claude/settings.json` | O hook; `cerne pipeline` e `cerne delegate read` rodam sem perguntar; `cerne delegate write` pede aprovação |
| `codex` | `~/.codex/hooks.json` | O hook |
| `codex` | `~/.codex/rules/cerne.rules` | `cerne delegate read` roda sem perguntar; `cerne delegate write` pede aprovação |

`CLAUDE_CONFIG_DIR` e `CODEX_HOME`, quando contêm um caminho absoluto, substituem `~/.claude` e
`~/.codex`. O Cerne lembra o diretório usado por `install`, e `uninstall` e `status` o usam qualquer que
seja o valor atual; para instalar em outro diretório, desinstale antes. `install` exige este mesmo `cerne`
no `PATH`, e repeti-lo não altera nada. **O Codex ignora hooks novos até você aprová-los:** abra o Codex,
execute `/hooks` e aprove o hook do Cerne. `uninstall` remove somente o que o Cerne acrescentou e recusa se
o hook ou o arquivo de regras do Codex foi editado.

`on` e `off` valem para o workspace atual nesta máquina; depois de `install`, a triagem vem ligada.
`status` mostra se cada chat está instalado e quando seu hook agiu pela última vez, a situação do workspace
atual e quem cumpre cada papel.

`accept` lista os fluxos e papéis guardados no knowledge do workspace atual e passa a usá-los. Revise os
arquivos antes, porque eles se tornam instruções para agentes. O aceite vale para um workspace em uma
máquina; por isso, cada pessoa aceita na sua. Mudanças posteriores nesses arquivos também passam a valer,
sem novo aceite, e não há comando que o desfaça.

```sh
cerne triage install claude
cerne triage status
cerne triage accept
cerne triage off
cerne triage uninstall claude
```

Status 0: feito, nenhuma alteração ou ajuda. Status 1: falha operacional. Status 2: uso inválido.

## `cerne pipeline <list|show <fluxo>|role <papel>|validate>`

Mostra os fluxos e papéis disponíveis para a triagem. Um fluxo é a sequência de passos que atende um
pedido; cada passo tem um papel, um acesso (`read` ou `write`) e um objetivo. Ele é diferente do workflow,
que é a ferramenta que produz especificações, como o Spec Kit.

- `list` mostra os fluxos e papéis em uso e de onde vem cada um.
- `show <fluxo>` mostra os passos, quem cumpre cada um, o comando que o delega e a orientação seguida pelo
  agente do chat.
- `role <papel>` mostra as instruções de um papel.
- `validate` confere todos os seus fluxos e papéis próprios, globais e do workspace, aceitos ou não.

| Fluxo inicial | Quando se aplica | Passos (papel) |
| --- | --- | --- |
| `question` | Algo que exige investigar o projeto para responder | `analyze` (`analyst`) |
| `fix` | Algo que não funciona como deveria | `investigate` (`analyst`), `implement` (`implementer`), `review` (`reviewer`) |
| `improvement` | Uma mudança ou adição definida em algo que já funciona | `define` (`analyst`), `implement` (`implementer`), `review` (`reviewer`) |
| `idea` | Uma ideia ainda vaga, ou a dúvida se algo vale a pena | `assess` (`advisor`) |

Somente os passos `implement` escrevem. Para criar fluxos e papéis próprios, acrescente
`pipelines/<fluxo>.json` e `agents/<papel>.md` ao knowledge do workspace ou a `~/.cerne`. O nome do arquivo
identifica a definição e usa até 64 letras minúsculas, números e hifens. Para o mesmo nome, o workspace
prevalece sobre o global, e o global sobre o inicial, sempre substituindo a definição inteira. Os do
workspace são ignorados até
[`cerne triage accept`](#cerne-triage-install-claudecodexuninstall-claudecodexonoffacceptstatus); os globais
não precisam de aceite.

Um papel tem somente `description` no cabeçalho, seguida das instruções. Por exemplo,
`agents/security-reviewer.md`:

```markdown
---
description: Procura problemas de segurança em uma alteração.
---

Revise a alteração descrita na tarefa. Para cada problema, informe o arquivo, o risco e uma correção.
```

Um fluxo tem de 1 a 10 passos e pode ter `next`, uma lista de fluxos a propor em seguida. Por exemplo,
`pipelines/security-check.json`:

```json
{
  "version": 1,
  "description": "O usuário pergunta se uma alteração é segura.",
  "stages": [
    { "id": "review", "agent": "security-reviewer", "access": "read", "goal": "Problemas de segurança encontrados ou aprovação" }
  ]
}
```

Campos desconhecidos são recusados, assim como os que citam runtime, modelo, fornecedor, ferramenta ou
comando: quem cumpre cada papel é escolhido em cada máquina com `cerne runtime`. Um arquivo inválido impede
somente o próprio fluxo ou papel, além dos fluxos que usam esse papel. Ele não é trocado pelo global nem
pelo inicial.

```sh
cerne pipeline validate
cerne pipeline list
cerne pipeline show question
cerne pipeline role analyst
```

`pipeline show` lista documentos do knowledge e diretórios de especificações que podem se aplicar ao fluxo.
Antes do primeiro passo, passe os caminhos relevantes com `--ref`; o knowledge prevalece sobre comentários no código.

Status 0: sucesso ou ajuda. Status 1: falha operacional ou definição inválida. Status 2: uso inválido.

## `cerne runtime <list|models|set|unset|add|remove|block|unblock>`

Escolhe qual agente cumpre cada papel. Codex, Claude e Antigravity têm suporte pronto; outras
ferramentas podem ser declaradas. Um papel sem runtime é cumprido pelo próprio chat. As escolhas ficam
somente nesta máquina, em `~/.cerne/delegation.json`, e nunca vão para o repositório knowledge.

| Comando | Efeito |
| --- | --- |
| `list` | Mostra se cada runtime está disponível e quem cumpre cada papel |
| `models [runtime]` | Lista os modelos informados por cada runtime ou por um runtime informado |
| `set <papel> <runtime> [--model <modelo>] [--effort <low\|medium\|high\|xhigh\|max>] [--workspace]` | Escolhe o runtime de um papel, o modelo e o nível de esforço |
| `unset <papel> [--workspace]` | Remove a escolha |
| `add <nome> -- <comando> [argumentos]` | Declara um runtime |
| `remove <nome>` | Remove um runtime declarado; recusa enquanto um papel o usar |
| `block <runtime>`, `unblock <runtime>` | Impede ou libera um runtime no workspace atual |

Sem argumento, `models` consulta todos os runtimes prontos e declarados; com um nome, apenas esse. Ele
também funciona fora de um workspace. Um runtime impedido no workspace atual não é executado. A lista vem
de cada ferramenta a cada execução; o Cerne não guarda lista própria. Nenhum prompt é enviado a um modelo e
nenhum conteúdo do workspace é usado, mas a ferramenta pode usar a rede. Cada consulta tem limite de 15
segundos.

A primeira coluna é o nome a copiar para `cerne runtime set <papel> <runtime> --model <nome>`. Ao lado
aparecem o nome de exibição, a versão a que um apelido corresponde e a indicação de padrão, quando a
ferramenta os informa. Modelos marcados pela ferramenta como ocultos não são mostrados. Estar na lista não
garante acesso ao modelo, e `runtime set` continua aceitando qualquer nome sem conferir a lista. Runtimes
declarados com `cerne runtime add` não informam seus modelos. Quando não há lista, o comando diz o motivo:
não instalado, impedido, não informa os modelos, demorou demais ou falhou.

```sh
cerne runtime models claude
```

```text
claude
  default  Default (claude-sonnet-4-6), padrão
  opus     Opus (claude-opus-5-5)
Estar na lista não garante acesso. --model ainda aceita qualquer nome.
```

Sem `--workspace`, `set` e `unset` valem para todos os workspaces. Com ele, valem para o atual e prevalecem.
Sem `--model`, o Codex usa `gpt-6-sol`; os demais usam o próprio padrão.

Sem `--effort`, Codex e Claude usam `medium` qualquer que seja o modelo. O nível usado pelo Cerne
prevalece sobre o do `config.toml` do Codex e o da variável `CLAUDE_CODE_EFFORT_LEVEL`. Antigravity usa
`medium`, exceto quando o nome do modelo termina em um nível, como `gemini-4-hydrogen-high`; nesse
caso, usa esse nível. `--effort` funciona com Antigravity. Um nível diferente do sufixo do modelo é
recusado com `runtime-effort-conflict`. Em `runtime list` e `pipeline show`, um modelo Antigravity
terminado no seu nível de esforço mostra esse nível só uma vez.

Um runtime declarado é um comando que recebe a tarefa, trabalha sem interação no repositório do passo e
escreve a resposta em stdout. `--` é obrigatório antes do comando, que é um nome do `PATH` ou um caminho
absoluto e roda sem shell. `{model}`, `{effort}`, `{repository}` e `{task_file}` são substituídos nos
argumentos; sem `{task_file}`, a tarefa vai por stdin. `set` exige `--model` quando o comando usa `{model}` e
o recusa nos demais casos. Só aceita `--effort` quando o comando usa `{effort}`; sem a opção, `{effort}` vira
`medium`. No exemplo, `my-tool` representa a sua ferramenta:

```sh
cerne runtime list
cerne runtime set analyst codex
cerne runtime set reviewer claude --model opus --effort high --workspace
cerne runtime add my-tool -- my-tool run --model '{model}' '{task_file}'
cerne runtime set implementer my-tool --model large
cerne runtime block antigravity
```

Cada runtime oferece limites diferentes, e `list` não os mostra:

| Runtime | Passo que lê | Passo que escreve | O que não é garantido |
| --- | --- | --- | --- |
| Codex | O sandbox dele impede gravações; consegue ler outros arquivos da máquina | O sandbox dele limita as gravações ao repositório; consegue ler outros arquivos da máquina | `reads-not-contained` |
| Claude | Lê somente o repositório e as referências | As edições se limitam ao repositório e os comandos Git que escrevem são negados, mas comandos de shell alcançam outros arquivos | Ao escrever: `reads-not-contained` e `shell-writes-not-contained` |
| Antigravity | Lê arquivos; as permissões que o Cerne passa ao `agy` negam edições e comandos, então um revisor não consegue executar `git diff` nem testes | As edições ficam no repositório. Comandos rodam no sandbox do `agy` e podem usar a pasta temporária do sistema. Gravações diretas no Git são negadas; opções Git antes do verbo só são detectadas na verificação do Cerne após o passo. | `reads-not-contained` |
| Declarado | Nenhum limite garantido | Nenhum limite garantido | `reads-not-contained` e `shell-writes-not-contained` |

`reads-not-contained` significa que o agente consegue ler arquivos fora do repositório e das referências;
`shell-writes-not-contained`, que os comandos executados por ele podem gravar fora do repositório. No Linux,
com `bwrap` e `socat` instalados, um passo que escreve com o Claude usa um sandbox adicional, que reduz esse
alcance sem eliminá-lo; sem eles, a escrita também funciona.

O Antigravity executa `agy`. Instale-o e faça login antes. Ele foi verificado com o `agy` 1.5.31 real
no Linux; Windows e macOS seguem a documentação dele. Cópias antigas em `~/.gemini/skills` não são
usadas nem contadas e você pode apagá-las.

**Privacidade:** a tarefa e os arquivos que um agente lê podem ser enviados ao fornecedor do runtime.
Use `block` para impedir um runtime em um workspace. O `agy` guarda a conversa nesta máquina em
`~/.gemini/antigravity-cli`. O Cerne não encontrou opção para desativar isso.

Status 0: sucesso ou ajuda (para `models`, ao menos um runtime informou modelos, ou o informado o fez).
Status 1: falha operacional (para `models`, nenhum runtime informou modelos ou o runtime não existe).
Status 2: uso inválido.

## `cerne delegate <read|write> --pipeline <fluxo> --stage <passo> (--task <texto> | --task-file <arquivo>) [opções]`

Executa um passo de um fluxo no agente escolhido para o papel, espera que ele termine e devolve o resultado.
Normalmente é o chat que executa este comando, mas você também pode executá-lo. `read` e `write` devem
corresponder ao acesso do passo, mostrado por `cerne pipeline show`.

| Opção | Uso |
| --- | --- |
| `--pipeline <fluxo>`, `--stage <passo>` | Obrigatórias; o passo a executar |
| `--task <texto>` ou `--task-file <arquivo>` | Exatamente uma delas, com até 100.000 bytes |
| `--authorized requested` ou `--authorized accepted` | Obrigatória em `write` e recusada em `read`: você pediu a alteração ou aceitou a proposta |
| `--demand <id>` | Continua uma demanda, com o id de um resultado anterior; sem ela, começa uma nova |
| `--repo <nome>` | Repositório do passo; opcional quando o workspace tem exatamente um, obrigatório com dois ou mais (status 2 sem ele) |
| `--ref <caminho>` | Arquivo ou diretório do knowledge ou do repositório do passo, sem links simbólicos; pode repetir |
| `--timeout <minutos>` | De 1 a 240; 30 por padrão |

Uma demanda reúne os passos de um pedido e aceita no máximo duas escritas: a implementação e uma correção.
Uma escrita que começou e falhou também conta. Enquanto um passo escreve, nenhum outro ocorre no workspace;
passos que só leem podem ocorrer juntos.

```sh
cerne delegate read --pipeline question --stage analyze --task 'Por que X acontece?'
cerne delegate write --pipeline fix --stage implement --authorized requested --task 'Corrija X.'
```

O resultado é JSON em stdout, inclusive quando o passo falha. Além do fluxo, passo, papel, runtime, modelo,
nível de esforço (`effort`, ausente quando o runtime não o recebe) e repositório usados, ele traz `id`,
`demand`, `status`, `duration_ms`, `result` (a resposta, com até 48.000 caracteres), `result_truncated`,
`error` (somente em falhas), `usage` (objeto opcional com `input_tokens`, `cached_input_tokens` — parte de
`input_tokens` — e `output_tokens`), `changes`, `violations` e `limits` (o que o runtime não garante). A
entrada inclui tokens em cache para todas as ferramentas. Quando a ferramenta não informa nada — como em
comandos adicionados por `cerne runtime add` ou um passo do Codex interrompido antes do fim — `usage` fica
ausente, o que significa desconhecido, nunca zero. O Cerne não calcula preço nem mede o próprio chat.

| `status` | Significado |
| --- | --- |
| `completed` | O agente respondeu e a verificação não encontrou nada proibido |
| `failed` | O agente terminou com erro ou sem resposta |
| `interrupted` | O comando foi interrompido |
| `timed-out` | O passo atingiu o tempo máximo |
| `violation` | A verificação encontrou algo proibido, qualquer que seja a resposta |

Uma recusa usa stderr, com um código e sem JSON, e nenhum agente é iniciado: por exemplo, `role-unbound` (o
papel não tem runtime), `runtime-unavailable`, `runtime-blocked`, `workspace-busy` ou `retry-limit` (terceira
escrita). Depois de uma recusa ou de um passo que não terminou, o stderr também diz ao chat como seguir, por
exemplo depois de um limite de uso. Um passo de revisão recebe o diff das mudanças sem commit do repositório
quando ele tem até 32.000 bytes, com o conteúdo dos arquivos novos que o `.gitignore` não exclui.

Depois de cada passo, o Cerne compara o knowledge e todos os repositórios registrados com o estado anterior.
`changes` lista cada arquivo alterado (`changed`), apagado (`deleted`) ou descartado (`discarded`, conteúdo sem
commit que deixou de existir). É violação alterar arquivos em um passo que só lê ou fora do repositório do
passo; fazer commit, trocar de branch, usar stash ou preparar arquivos para commit; alterar referências,
configuração ou hooks do Git; ou fazer push de modo que atualize as referências locais. Edições que você
fizer durante o passo também entram na comparação. Uma violação é relatada, nunca revertida. **A verificação
não detecta mudanças em arquivos ignorados pelo Git nem em arquivos fora dos repositórios registrados.**

**Auditoria:** cada passo tem um registro privado em `~/.cerne/audit`, com workspace, fluxo, passo, papel,
acesso, runtime, modelo, nível de esforço, repositório, referências, autorização, status, uso (quando
informado), arquivos alterados, violações, as chamadas de ferramenta do delegado (a ferramenta, o arquivo,
a pasta ou o glob que ela tocou e o tamanho da resposta; padrões de busca e comandos de shell não são
registrados, e passos do Codex registram só o tipo de cada chamada) e horários. A tarefa e a resposta nunca são registradas. Se o
registro não puder ser criado, o agente não é iniciado.

Status 0: concluído ou ajuda. Status 1: recusado, não concluído ou com registro de auditoria incompleto.
Status 2: uso inválido.

## `cerne agent` (experimental)

`cerne agent login` inicia **Continue with ChatGPT** no navegador deste computador. Solicitações elegíveis
usam o plano ChatGPT e compartilham o limite com outros aplicativos. `cerne agent models` lista os modelos
e os papéis que usam cada um. `cerne agent logout` tenta revogar a conexão e apaga os tokens.

`cerne agent` inicia a conversa no terminal. `cerne agent --prompt "tarefa" --model SLUG` executa uma tarefa;
`--json` devolve o resultado estruturado. `cerne agent sessions` lista as sessões e
`cerne agent --resume ID` continua uma delas. `--repo NOME` seleciona um repositório registrado. Sem essa
opção, a pasta de trabalho é o repositório em que você está; na raiz do workspace, é o único repositório
ou, havendo vários, a própria raiz. Fora de um workspace, usa a pasta atual.

Leituras não exigem aprovação. Para edição e shell no terminal, `y` aprova uma vez, `a` libera a ferramenta
na sessão e Enter ou `n` recusa. `--prompt` não faz perguntas; `--allow edit,shell` autoriza essas ferramentas
antes da tarefa. `--allow shell` permite comandos de shell que começam na pasta de trabalho, mas podem acessar
outros caminhos permitidos ao usuário: use apenas
em tarefas confiáveis. `--max-steps N` limita as chamadas ao modelo por turno, para cada agente (1–200; padrão 50).

**A tela no terminal.** Num terminal, `cerne agent` escreve a conversa no próprio terminal: a rodinha do mouse, a
seleção e a cópia funcionam como sempre, e a conversa fica lá ao sair. As suas mensagens têm uma barra à esquerda;
cada chamada de ferramenta do agente principal aparece como `⏺ ferramenta(argumento)`, com o resultado em uma linha
sob `⎿`; equipes e subagentes aparecem ao começar e ao terminar, com chamadas, tokens e tempo; cada resposta termina
com o agente, o modelo, o tempo e os tokens. Enquanto algo trabalha, uma linha acima da entrada diz quem trabalha, há
quanto tempo e quantos tokens gastou, com os subagentes em execução e as últimas chamadas deles embaixo; durante um
fluxo, o quadro também fica ali. As perguntas (aprovação de ferramenta e de site, o plano, pausas do fluxo) abrem numa
caixa própria com opções numeradas: `↑`/`↓` ou o número, depois `Enter`; enquanto uma está aberta, nada do que você
digita vai para a conversa. `Enter` envia; `Shift-Enter` (em terminais com o protocolo de teclado do kitty),
`Alt-Enter`, `Ctrl-J` ou uma `\` no fim da linha seguida de `Enter` quebram a linha; a entrada cresce até um terço da
janela. `↑` e `↓` trazem de volta o que você enviou desde que a abriu. `/` lista os comandos e `?` os atalhos. Os comandos: `/help`; `/status` (papel,
modelo, pasta, sessão); `/usage` (tokens por agente, cache, orçamento); `/model` lista os modelos e `/model SLUG` troca
o modelo do agente principal a partir da próxima mensagem, também no `--resume`; `/agents` mostra o modelo e o
esforço de cada papel e os troca; `/connect` conecta o ChatGPT ou um provedor por chave de API; `/teams` e `/flows`
listam o catálogo; `/compact` resume a conversa mais antiga antes da próxima mensagem; `/copy` copia a última resposta
pela área de transferência do terminal (OSC 52); `/new` fecha a sessão e começa outra na próxima mensagem; `/resume`
lista as sessões recentes e `/resume ID` abre uma conversa (sessão de equipe ou de fluxo retoma com
`cerne agent --resume ID`); `/board`, `/task STEP` e `/stop` durante um fluxo; `/exit`. `$NOME texto` envia
a skill instalada NOME (`.agents/skills` do projeto, depois `~/.agents/skills`, depois a `ponytail` embutida) junto com a mensagem, para qualquer
papel; `$NOME` sozinho guarda a skill para a próxima mensagem. `$` lista as skills, e o
`/help` também; um `$nome` em minúsculas que não existe dá erro e não vai ao modelo. `--prompt '$NOME texto'` também
funciona, com aspas simples para o shell manter o `$`. A sessão guarda a skill
como foi enviada, então o `--resume` não depende do arquivo. `Esc` ou `Ctrl-C` interrompe o turno ou recusa a pergunta aberta; um
segundo `Ctrl-C` sai. As cores seguem o tema do terminal, e `NO_COLOR` as desliga. `--plain`, `--json`, `--prompt`,
`TERM=dumb` ou a saída fora de um terminal mantêm o texto linha a linha.

**O CEO.** Sem `--role`, `--team` ou `--flow`, `cerne agent` conversa com o CEO, um papel embutido que só lê e
propõe. Para cada pedido ele responde direto, ou chama `propose` com uma equipe do catálogo para uma tarefa delimitada,
ou um fluxo (do catálogo, ou composto quando nenhum serve) para trabalho em etapas, com objetivo, critérios
verificáveis e o motivo. A proposta é mostrada para aprovação: `[a]` aprovar, `[e]` ajustar (seu texto volta ao CEO,
até 5 revisões) ou `[r]` recusar. Uma equipe cujos papéis só leem começa direto; uma equipe que escreve pergunta
`[y/N]`. Sem terminal, a sessão pausa com `pause.reason: plan_approval` (código 2) e
`cerne agent --resume ID --approve-plan` a executa; trabalho que edita arquivos precisa então de `--allow edit`, já que ninguém pode aprovar as edições, ou
para com `agent-approval-unavailable` e a proposta continua pendente. O CEO nunca recebe `edit_file`, `shell` nem `delegate`; a equipe ou
o fluxo aprovado faz o trabalho, com as aprovações de sempre. `--budget N` limita a sessão, e o fluxo recebe o menor
entre ele e o orçamento da proposta. O resultado JSON ganha `mode` (`answer`, `team` ou `flow`) e, em equipe e fluxo,
a `proposal`. Até a spec 039 o padrão era o agente único `assistant`; use `--role assistant` para ele.

**Pesquisa, Council e decisões.** Antes de propor, o CEO pode chamar `ask_research`: o papel embutido `researcher` lê
o código e, com `web_fetch`, páginas públicas, e devolve um dossiê de fatos com fontes, o que vai contra eles e as
lacunas, nunca uma recomendação (até 2 rodadas por decisão). `ask_council` entrega um dossiê à equipe embutida
`council` (`pragmatist`, `skeptic`, `user-advocate`), uma opinião de cada. `decide` registra a escolha com o dossiê e
as opiniões em que se apoia; a proposta cita suas decisões e a equipe ou o fluxo aprovado as recebe. Papéis com
`web: true` leem páginas com `web_fetch`; cada site é perguntado uma vez por sessão e, sem terminal, você libera sites
com `--allow-host SITE` (repetível) ou todos com `--allow-web`. **Risco do `--allow-web`:** o modelo pode então ler
qualquer site público, uma página pode trazer instruções escritas para desviá-lo, e uma URL pode levar texto da sessão
para aquele site. As entregas chegam ao CEO como dados e nada começa sem sua aprovação, mas prefira `--allow-host`
quando souber os sites.

**Durante e depois de um fluxo proposto pelo CEO.** Um fluxo composto também oferece `[s]` aprovar e salvar, que o
grava em `~/.cerne/agent/flows/NOME.yaml` e nunca sobre um arquivo existente; depois de três composições inválidas o
CEO volta ao `generic`. Enquanto o fluxo roda, digite uma mensagem para conversar com o CEO; ele pode propor uma
mudança nas etapas que ainda não começaram, aplicada só se você responder `y`. Quando uma tarefa falha duas vezes ou
fica bloqueada, o CEO decide primeiro (repetir uma vez por etapa, ou responder com o que leu); toda outra pausa é sua,
e o CEO recomenda uma opção. No fim, o CEO resume o que foi entregue, o que ficou aberto e o que recomenda (`summary` e
`decisions` no JSON). `--resume` reconstrói a conversa, a proposta pendente, as decisões e o quadro; a proposta gravada
vale mesmo que o catálogo tenha mudado, e uma chamada cortada por uma queda volta ao CEO como interrompida.

**Papéis e subagentes.** Um papel é um arquivo Markdown com um cabeçalho curto: `description` (obrigatório),
`access` (`read`, `run` ou `write`; padrão `read`) e
`skills`, seguido das instruções. O Cerne procura papéis em `.cerne/roles` (na raiz do workspace, dentro de um
workspace Cerne), depois em `~/.cerne/agent/roles` e por fim entre os embutidos `assistant`, `explorer` e
`reviewer`; vale o primeiro encontrado. `cerne agent roles [--json]` lista os papéis e explica os arquivos
inválidos. `--role NOME` abre a sessão num papel (padrão `assistant`); ferramentas acima do acesso do papel
não são oferecidas ao modelo.

**Skills sempre ativas.** `cerne agent skills [--json]` lista as skills com origem, tamanho e se estão sempre ativas.
`cerne agent skills --always NOME` põe uma skill nas instruções de todo agente com `access: write`, na conversa, nas
equipes e como subagente, em todos os projetos; `--never NOME` a tira. A escolha fica em `~/.cerne/agent/skills.json` e
vale a partir da próxima sessão; uma conversa retomada mantém o que tinha ao começar. A skill vai em todo pedido, então
custa o seu tamanho em tokens de entrada a cada vez; o início da sessão e o `/status` a mostram. Uma skill de mesmo nome
no projeto vale antes da sua, e a sua antes da embutida. Nenhuma vem sempre ativa por padrão. O binário inclui a
[`ponytail`](https://github.com/DietrichGebert/ponytail) 5.4.0, de DietrichGebert, sem alteração e com a licença MIT; os
comandos `/ponytail` dela não existem aqui: peça outro nível na conversa.

O agente pode entregar uma tarefa a um subagente com a ferramenta `delegate`. O subagente vê só o seu papel e
a tarefa, nunca recebe mais acesso do que o papel, quem chamou ou o pedido permitem, e devolve um resumo de
até 8 KiB. Chamadas na mesma resposta rodam em paralelo. As perguntas de aprovação mostram o papel e o nível
de quem pede; `a` libera a ferramenta só para aquele agente, e `--allow` vale para todos. Ctrl-C para todos os
agentes. Limites por sessão: `--max-depth` (1–3, padrão 2), `--max-agents` trabalhando ao mesmo tempo (1–16,
padrão 4) e `--subagent-timeout` (1m–2h, padrão 15m). Uma sessão retomada mantém o papel e os limites e marca
os subagentes interrompidos, sem executá-los de novo.

**Equipes.** Uma equipe é um arquivo YAML com `description`, `capabilities`, `coordination` e os membros:
`leader` (um papel `leader` que delega só aos `roles` da equipe), `single` (um papel em `roles`) ou `script`
(`steps`, cada uma com `role` e `instruction`, rodadas em ordem, cada uma vendo o resultado anterior). A
lista opcional `skills` acrescenta skills a todos os membros. As equipes vêm de `.cerne/teams`, depois de
`~/.cerne/agent/teams`, depois das embutidas `explore`, `plan`, `implement-review` e `review`; `cerne agent teams [--json]` lista as equipes e
explica os arquivos inválidos. `cerne agent --team NOME --prompt OBJETIVO` roda uma equipe, com `--criteria`
(até 20) e `--input` (até 20) repetíveis. A equipe não pode mudar a tarefa. O agente que fecha a equipe
chama `deliver` uma vez, com status (`completed`, `returned`, `blocked` ou `failed`), resumo, artefatos, uma
evidência por critério e pendências. Uma entrega inválida volta até duas vezes; depois disso, a equipe
falha. `completed`, `returned` e `blocked` saem com 0; `failed` sai com 1. Um agente também chama uma equipe
pelo `delegate`, com `team` no lugar de `role`. Retomar uma sessão de equipe mostra a entrega, ou `failed`
se ela foi interrompida, e não roda a equipe de novo.

Fluxos encadeiam equipes em etapas. Um fluxo é YAML (`name`, `version`, `description`, `when_to_use`,
`limits` opcional com `returns` e `budget` em tokens, e até 30 `steps`). Cada etapa tem `requires` com uma
capacidade, um `deliverable` e, se quiser, `depends_on`, `returns_to` com `max_returns` e `approval: user`.
Fluxos vêm de `.cerne/flows`, depois de `~/.cerne/agent/flows`, depois do embutido `generic` (entender,
planejar, executar, verificar); `cerne agent flows [--json]` lista os fluxos e explica os arquivos inválidos.
Uma capacidade usa a equipe ligada com `cerne agent bind CAPACIDADE EQUIPE` ou, sem ligação, a única equipe
que a declara; com várias candidatas, o terminal pergunta e salva a escolha, e sem terminal o comando sai
com 2 e indica o `bind`. `bind --unset CAPACIDADE` remove uma escolha e `bind --list [--json]` mostra as
ligações, guardadas em `~/.cerne/agent/bindings.json`.

`cerne agent --flow NOME --prompt OBJETIVO` roda o fluxo: as etapas começam quando as dependências terminam,
uma etapa pode devolver o trabalho a uma anterior, e o quadro é redesenhado no stderr (uma linha por mudança
sem terminal). Durante o fluxo, `/board` mostra o quadro, `/task ETAPA` mostra a tarefa mais recente da etapa
e `/stop` para o fluxo. O fluxo pausa quando as devoluções chegam ao limite, uma etapa falha duas vezes, uma
equipe fica bloqueada, o orçamento acaba ou uma etapa espera aprovação; o terminal pergunta com opções
numeradas. Sem terminal, o fluxo termina `paused` e sai com 2; `--resume ID` continua, e `--approve ETAPA` e
`--retry-interrupted` respondem de antemão a aprovações e a etapas de escrita interrompidas. `--budget N`
define o orçamento em tokens; o fluxo avisa em 80%. Códigos: 0 `completed` ou parado, 1 `failed`, 2
`paused`, 130 interrompido.

**Conectar na conversa.** `/connect` lista o ChatGPT, os provedores por chave de API e o estado de cada um, e deixa
acrescentar outro por nome e URL. O ChatGPT abre o navegador e também mostra o endereço; `Esc` encerra a espera. A chave
digitada aparece só como pontos e só é gravada se o provedor a aceitar; se ele recusar, a pergunta volta. A conversa aberta já pode usar os modelos novos.
Ao escolher um provedor já conectado, você pode trocar a chave (ou entrar de novo) ou remover a conexão: o Cerne mostra
antes os papéis que o usam e guarda as escolhas deles para quando você reconectar. Uma chave que vem de variável de
ambiente precisa ser retirada no seu shell. Num terminal sem nada conectado, `cerne agent` começa nesse menu e, depois da primeira conexão, pergunta os modelos dos
papéis. Com `--plain`, as mesmas perguntas são texto numerado. Fora de um terminal, sem conexão, o comando continua
terminando com código 4.

**Chaves de API.** Além do ChatGPT, o agente usa provedores acessados por chave de API.
`cerne agent connect nvidia` conecta a API da NVIDIA, compatível com a da OpenAI; `cerne agent connect anthropic`
conecta a API da Anthropic (se o SDK da Anthropic já achar uma credencial, como `ANTHROPIC_AUTH_TOKEN` ou um perfil
do `ant auth login`, ela é usada e nenhuma chave é pedida). `cerne agent connect NOME --base-url URL` acrescenta
qualquer outro provedor compatível com a OpenAI; a URL precisa de `https`, exceto em `localhost` ou `127.0.0.1`. A
chave é lida sem eco no terminal, ou de uma linha da entrada padrão, nunca de um argumento; ela é conferida na
listagem de modelos do provedor, ou num pedido de um token quando ela é pública, e só é gravada em `~/.cerne/agent/keys/NOME` se aceita. `NVIDIA_API_KEY`,
`ANTHROPIC_API_KEY` e `CERNE_<NOME>_API_KEY` (maiúsculas, `-` vira `_`), quando definidas, valem no lugar da chave
gravada. As chaves nunca chegam à ferramenta `shell`, ao log da sessão nem à saída. `cerne agent disconnect NOME`
apaga o que o Cerne gravou.

Escolha um modelo de provedor por chave como `PROVEDOR:SLUG`, por exemplo `--model nvidia:nvidia/nemotron-…` ou
`cerne agent models --set anthropic:claude-sonnet-5-6 --role explorer`; um slug sem prefixo é do ChatGPT.
`cerne agent models` lista todos os provedores conectados e avisa sobre um que falhe, sem esconder os outros. O
ChatGPT só é exigido quando um modelo em uso é dele. As requisições à Anthropic usam cache de prompt, raciocínio
adaptativo quando o modelo oferece e o esforço do papel; o resultado `--json` ganha `cache_read_input_tokens` e `cache_creation_input_tokens`, e `usage_known: false`
quando um provedor não informou o uso. Uma recusa do modelo termina com `agent-model-refused` (código 1).

**Um modelo por papel.** Cada papel usa o modelo e o esforço que você escolhe, em `/agents` ou com
`cerne agent models --set SLUG --role NOME [--effort low|medium|high|default]`. `default` deixa o esforço por conta do
provedor; um modelo que não aceita esforço recusa os outros. O Cerne pode recomendar um esforço, mas nunca escolhe por
você. Se um papel necessário está sem modelo, a pergunta aparece na hora; um script termina com
`agent-role-without-model` (código 2) e o comando a rodar. `--model SLUG [--effort NÍVEL]` vale só para esta sessão:
serve ao agente principal e aos papéis sem modelo. Em `/agents`, a última opção da lista de modelos deixa o papel sem modelo, e a última da lista de papéis pede a um modelo da sua escolha uma
recomendação para todos os papéis, com modelos dos provedores que você permitir: um pedido só, que gasta tokens e envia apenas os nomes e descrições dos papéis e a
lista de modelos. Você aceita todas, algumas ou nenhuma.

Credenciais e sessões ficam em arquivos privados em `~/.cerne/agent` e são removidas por `cerne uninstall`.
Gerencie o uso do plano em https://chatgpt.com/settings/usage.

## `cerne uninstall [--dry-run|--yes]`

Remove o Cerne deste computador: o hook e as permissões nos chats, as skills instaladas para todos os
projetos, `~/.cerne` e o programa, nesta ordem. Mostra a lista e pergunta antes; recusar termina com status
0. `--dry-run` só mostra a lista, e `--yes` não pergunta. Fora de um terminal, um deles é obrigatório.

Sempre mantidos: projetos, skills que o Cerne não instalou, skills que você alterou e arquivos em `~/.cerne`
que o Cerne não criou. Seus próprios fluxos e papéis, e as skills de outra versão do Cerne, só são removidos
se você aceitar no terminal. No Windows, ou quando o `cerne` do `PATH` é um link simbólico, o programa fica
para você apagar. Uma falha termina com status 1 e mantém o programa. Um passo delegado não pode executar
este comando.

## `cerne completion <bash|zsh>`

Imprime em stdout um script de completion de shell que completa os nomes de subcomando do `cerne`, além
da segunda palavra de `config` (`set`/`get`/`unset`), `skill` (`install`), `workflow` (`setup`),
`triage` (`install`/`uninstall`/`on`/`off`/`accept`/`status`),
`pipeline` (`list`/`show`/`role`/`validate`), `runtime`
(`list`/`models`/`set`/`unset`/`add`/`remove`/`block`/`unblock`) e `delegate` (`read`/`write`). Também completa um terceiro
e, quando aplicável, um quarto nível nos demais pontos de vocabulário fechado: `language` depois de
`config set|get|unset`; o runtime (`codex`/`claude`/`antigravity`) depois de `skill install`, e o nome
da skill depois disso (dependendo do runtime escolhido — `cerne-context`,
`repo-polish` e `ponytail` para `codex`/`claude`;
`repo-polish` e `ponytail` para `antigravity`); e o runtime depois da flag `--runtime` em `workflow
setup --runtime`. Para a triagem, sugere `codex` e `claude` depois de `triage install|uninstall`; os fluxos
iniciais depois de `pipeline show`; os papéis iniciais depois de `pipeline role` e `runtime set|unset`;
e `codex`, `claude` e `antigravity` depois de `runtime models`, `runtime block|unblock` e `runtime set <papel>`. Seus
próprios fluxos e papéis e os runtimes declarados não são sugeridos, porque a completion não lê
arquivos. Outras flags e argumentos livres (caminhos, nomes de projeto) não são completados. No zsh, o
item destacado na lista de sugestões mostra uma descrição de uma linha no idioma efetivo da invocação;
o bash não tem descrição por item na sua API de completion. Carregue na sessão atual com `eval "$(cerne
completion bash)"` ou `eval "$(cerne completion zsh)"`; para persistir, anexe a mesma saída ao arquivo
de inicialização do seu shell (`~/.bashrc` ou `~/.zshrc`) por conta própria — o Cerne nunca grava nesse
arquivo. Não exige workspace inicializado. Um shell não suportado ou ausente falha como uso inválido
com status 2.

<!-- END AUTO-GENERATED -->
