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

## `cerne init <project-name> [--source ... | --clone ...] [--workflow ... [--runtime ...]]`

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

`--source` valida e vincula um working tree local existente sem modificá-lo. `--clone` recusa HTTP,
`git://`, `ext::`, helpers desconhecidos, valores semelhantes a opções, credenciais embutidas,
query e fragmento antes de executar Git. Autenticação, redirects e filtros de checkout continuam
sob responsabilidade do Git; o Cerne desabilita prompts controláveis, mas helpers externos ainda
podem falhar ou agir fora do controle portátil do CLI. O clone não acrescenta depth, branch,
submódulos, LFS, push ou fetch extra. Qualquer opção de source pode ser combinada com
`--workflow`; source e clone continuam exclusivos.

Cada clone iniciado cria antes uma auditoria sanitizada em `knowledge/runs/source-clone.json`.
Falhas anteriores ao clone revertem a tentativa. Falhas posteriores preservam knowledge e
auditoria, removem somente o staging privado do Cerne e informam que o workspace ficou incompleto.
A promoção nunca substitui um source concorrente; se a auditoria final falhar após a promoção, o
source válido permanece.

## `cerne restore <origem-knowledge> [--source <caminho> | --clone <origem-source>] [--use-declared-origins]`

Clona knowledge, lê o nome do workspace em `cerne.json` e então clona source no caminho portátil do
manifesto ou vincula a raiz de um Git local não-bare sem modificá-la. O destino deve estar ausente.
Layouts existentes, concorrentes, sobrepostos, com symlink, parciais, provider desconhecido ou Git
não independente são recusados sem substituição. Workflow pronto ou pendente é preservado, nunca
executado.

Cada tentativa válida inicia antes do Git um registro privado e sanitizado em `~/.cerne/audit`.
Origens, credenciais, saída Git, argumentos, ambiente e paths absolutos dos repositórios são
excluídos. Autenticação e redirects continuam sob responsabilidade do Git externo. Falhas revertem
somente artefatos cuja identidade ainda pertença à tentativa; repetir o comando é a retomada
suportada, sem `--resume`. Sucesso/ajuda usam stdout e status `0`, falhas operacionais, inclusive
origem inválida no manifesto, stderr/status `1`, e uso inválido ou origem inválida nos argumentos
stderr/status `2`. Restore autoriza somente os
clones informados ou confirmados e não autoriza workflow, agente, push, merge,
fetch extra, submódulo, instalação, publicação ou deploy.

```sh
cerne restore git@host:org/knowledge.git
cerne restore git@host:org/knowledge.git --use-declared-origins
cerne restore ../knowledge.git --clone ../source.git
cerne restore git@host:org/knowledge.git --source ../source-existente
```

Sem `--source` nem `--clone`, o restore usa as origens declaradas no manifesto com
[`cerne origin set`](#cerne-origin-setunset-nome). Antes do primeiro clone de código, exibe em stderr o
nome, a origem e o destino de cada repositório e pede confirmação. Somente `s`, `sim`, `y` ou `yes`
autoriza; qualquer outra resposta, fim da entrada ou interrupção na pergunta cancela e reverte.

| Opções | `source` | Adicionais com origem |
| --- | --- | --- |
| Nenhuma, em um terminal | Origem declarada, após confirmação | Clonados após a mesma confirmação |
| Nenhuma, sem terminal | Uso inválido, status `2` | Não acessados |
| `--use-declared-origins` | Origem declarada, sem pergunta | Clonados |
| `--source` ou `--clone` | A escolha informada | Não clonados |
| `--source` ou `--clone`, com `--use-declared-origins` | A escolha informada | Clonados |

Origens declaradas devem ser `https` ou `ssh`, sem credenciais, query ou fragmento. Se um clone falhar,
toda a restauração é revertida. Os adicionais não obtidos são listados ao final, com o comando
`cerne link` que os registra novamente. Um knowledge cujo manifesto ainda usa o formato anterior é
recusado; consulte a [solução de problemas](troubleshooting.md#o-manifesto-usa-o-formato-anterior).

## `cerne skill install <codex|claude|antigravity> [cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish|ponytail] [--global]`

Sem argumento de skill, instala todo o portfólio compatível. Codex e Claude recebem `cerne-context`,
`cerne-product-discovery` e `cerne-git-workflow`; Antigravity recebe `cerne-git-workflow`. Todos os agentes
também recebem as skills de terceiros `repo-polish` e `ponytail`. Com argumento de skill, instala exatamente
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

`cerne-product-discovery` avalia criticamente ideias de produto e features sem criar arquivos ou
iniciar workflow por padrão. Quando uma ideia está pronta e Spec Kit está configurado, pede uma
autorização nova antes de entregar o resumo mínimo da descoberta ao `speckit-specify`. A skill não está
disponível para Antigravity nesta versão porque a ponte Spec Kit do Cerne suporta Codex e Claude.

[`repo-polish`](https://github.com/WilliamSampaio/repo-polish) (versão 0.1.2, MIT) avalia a apresentação
de um repositório GitHub; para usá-la é preciso Python 3.11+, Git e internet.
[`ponytail`](https://github.com/DietrichGebert/ponytail) (versão 5.4.0, MIT) muda o modo como o agente escreve código: só neste projeto por padrão, em todos com `--global`. Somente a skill principal e
a licença são instaladas, não os hooks, comandos nem outras skills daquele projeto. Diga `"stop ponytail"`
para desligá-la em uma conversa; apague a pasta da skill para removê-la, e instale o portfólio de novo
para trazê-la de volta.

Nenhuma das duas skills de terceiros vem no binário: o Cerne as baixa com Git, sem usar credenciais, e só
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

## `cerne git inspect`

Fornece a superfície segura de inspeção Git usada por `cerne-git-workflow`. O Cerne não executa
efeitos Git; o agente usa os dados inspecionados e pede confirmação antes de branch, commit, push ou
Pull Request.

```sh
cerne git inspect --runtime codex --task task-1 --json
```

`inspect` é somente leitura e retorna schema versão 1 com `state_id` determinístico, remotes
sanitizados, branches locais, paths alterados literais e id privado de auditoria. Comandos de
branch, commit, push e Pull Request não estão disponíveis pelo Cerne; operações Git destrutivas ou
fora de escopo continuam fora da skill.

Sucesso JSON usa stdout/status `0`; snapshot de workspace inválido usa stdout/status `1`; uso
inválido usa stderr/status `2`. Auditorias privadas em `~/.cerne/audit` cobrem somente `inspect` e
excluem conversas, output Git, URLs remotas, tokens, conteúdo de arquivos, corpo de PR e erros
brutos. A evidência da execução pertence ao agente ou harness, não ao audit do Cerne.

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
de `source/`.

## `cerne context [--json] [--repo <nome>]...`

Localiza o workspace ancestral mais próximo e informa paths canônicos de workspace, knowledge,
product, specs, decisions, policies, source e workflow declarado. `--json` emite o schema estável
versão 1 para skills e scripts. Relatórios saudáveis ou com avisos retornam `0`; relatórios
estruturalmente inválidos continuam válidos e retornam `1`; uso inválido retorna `2` em stderr.

O comando lê somente metadados estruturais. Não lê conteúdo dos repositórios nem arquivos de
agente, executa Git ou providers, consulta remotos ou executáveis, acessa rede ou cria auditoria,
cache, instrução ou alteração no manifesto.

```sh
cerne context
cerne context --json
```


Os repositórios adicionais registrados aparecem em `repositories`, cada um com `name`, `path`,
`inside_workspace` e `selected`. Listar não é entregar: por padrão todos vêm com
`"selected": false`. `--repo <nome>` é repetível e marca como selecionados os repositórios que
compõem o escopo da tarefa. Um nome não registrado falha o relatório inteiro, sem produzir contexto
parcial. O campo é omitido quando não há repositórios registrados.

## `cerne doctor`

Executa dez verificações somente de leitura a partir da raiz: manifesto, diretórios dos dois
repositórios, independência Git, isolamento de versionamento, caminhos do manifesto, diretórios
obrigatórios de conhecimento, Git, permissões e versão do manifesto. O comando nunca corrige o
workspace. Um workflow declarado acrescenta uma verificação para os estados pronto, pendente,
indisponível, desconhecido, parcial ou com Git aninhado.

## `cerne status`

Localiza o workspace ancestral mais próximo a partir do diretório atual e lê os dois repositórios.
Reconhece árvore limpa ou com alterações, detached HEAD e repositórios sem commits. Não executa
fetch nem compara com remotos.

O relatório termina com `Próximo comando:` e o comando sugerido, que nunca é executado:
`cerne workflow setup` quando o workflow declarado ainda não foi preparado, e `cerne context --json`
nos demais casos. Usa o mesmo estado de workflow que `cerne context --json` informa.

Em um terminal, aparecem só as contagens diferentes de zero, e o próximo passo é voltado a uma pessoa:
`cerne setup` enquanto houver algo pendente, ou o comando que abre o chat conectado.

## `cerne link <caminho> [--as <nome>] [--replace]`

Vincula como `source` um repositório Git local não-bare com árvore de trabalho. Aceita caminhos
relativos, absolutos e worktrees válidos. Knowledge e source devem ser distintos e não podem ter
aninhamento perigoso. Trocar um source já configurado exige `--replace`; vincular o mesmo source
conclui sem regravar o manifesto. A substituição do manifesto é atômica.
Trocar o source, ou um adicional, por outro repositório remove a origem declarada do anterior.


Com `--as <nome>`, o repositório é registrado como um **repositório adicional** do workspace, ao
lado do `source`, em vez de substituí-lo. O nome é único no workspace, segue a mesma regra do nome
de projeto (1 a 255 caracteres ASCII, iniciando por letra ou número, com ponto, hífen e sublinhado)
e não pode ser `source` nem `knowledge`. Registrar o mesmo nome com o mesmo caminho conclui sem
regravar o manifesto; com caminho diferente exige `--replace`, que preserva a posição da entrada na
lista. O repositório candidato não pode compartilhar histórico Git com knowledge, com o `source`
nem com outro repositório já registrado — por isso um worktree de um repositório já registrado é
recusado. Nenhum arquivo do repositório vinculado é criado, alterado ou removido, e nenhum remoto é
acessado.

Status 0: registrado, nenhuma alteração ou ajuda. Status 1: falha operacional. Status 2: uso
inválido.

## `cerne unlink <nome>`

Remove um repositório adicional do manifesto do workspace. Altera somente `knowledge/cerne.json`:
não apaga, move nem modifica o repositório no disco, e não acessa remotos. Funciona também sobre um
vínculo quebrado — é assim que se limpa um registro cujo diretório não existe mais. `source` e
`knowledge` são recusados, por serem repositórios próprios do workspace; para trocar o source, use
`cerne link`.

Status 0: removido ou ajuda. Status 1: nome não registrado, nome reservado ou falha de gravação.
Status 2: uso inválido.

## `cerne origin <set|unset> <nome>`

Declara ou remove a origem Git de um repositório registrado em `knowledge/cerne.json`, para que o
`cerne restore` possa cloná-lo em outra máquina. Use `source` para o repositório principal ou o nome de
um adicional. `set` lê a URL do remoto `origin` na configuração Git local do repositório; ela deve ser
única, `https` ou `ssh`, sem credenciais, query ou fragmento, e caminhos locais são recusados. `unset`
não exige que o repositório exista no disco.

A origem fica visível a quem tiver acesso ao repositório knowledge e, depois de um commit, permanece no
histórico Git mesmo após `unset`. O comando nunca exibe a URL, acessa a rede, altera o repositório ou
cria commit.

```sh
cerne origin set source
cerne origin unset frontend
```

Status 0: atualizado, nenhuma alteração ou ajuda. Status 1: falha operacional. Status 2: uso inválido.

## `cerne migrate`

Converte o manifesto do workspace atual do formato anterior, com o campo `source` separado, para o
formato 2, em que todo repositório de código é uma entrada de `repositories`. Altera somente
`knowledge/cerne.json`, de forma atômica, preservando caminhos, ordem e campos desconhecidos. Os
repositórios de código não precisam existir no disco, e Git e rede não são usados. Executar de novo não
altera nada. Revise o resultado e faça commit no repositório knowledge. O Cerne 0.15.1 e anteriores não
leem o formato 2.

Os demais comandos que leem o manifesto recusam o formato anterior e indicam o `cerne migrate`.

Status 0: convertido, nenhuma alteração ou ajuda. Status 1: falha operacional. Status 2: uso inválido.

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
| `--repo <nome>` | Repositório do passo: `source` por padrão, ou um repositório adicional |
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
da segunda palavra de `config` (`set`/`get`/`unset`), `skill` (`install`), `workflow` (`setup`), `git`
(`inspect`), `origin` (`set`/`unset`), `triage` (`install`/`uninstall`/`on`/`off`/`accept`/`status`),
`pipeline` (`list`/`show`/`role`/`validate`), `runtime`
(`list`/`models`/`set`/`unset`/`add`/`remove`/`block`/`unblock`) e `delegate` (`read`/`write`). Após `origin
set` ou `origin unset`, sugere apenas `source` (o repositório principal). Também completa um terceiro
e, quando aplicável, um quarto nível nos demais pontos de vocabulário fechado: `language` depois de
`config set|get|unset`; o runtime (`codex`/`claude`/`antigravity`) depois de `skill install`, e o nome
da skill depois disso (dependendo do runtime escolhido — `cerne-context`, `cerne-product-discovery`,
`cerne-git-workflow`, `repo-polish` e `ponytail` para `codex`/`claude`; `cerne-git-workflow`,
`repo-polish` e `ponytail` para `antigravity`); e o runtime depois da flag `--runtime` em `workflow
setup --runtime` e `git inspect --runtime`. Para a triagem, sugere `codex` e `claude` depois de `triage install|uninstall`; os fluxos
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
