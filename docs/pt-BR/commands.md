# Referência dos comandos

[English](../en/commands.md) · **Português (Brasil)** · [Español](../es/commands.md)

[Começando](getting-started.md) · [Solução de problemas](troubleshooting.md)

Execute `cerne <comando> --help` para consultar o contrato completo implementado pela sua versão
instalada.

<!-- AUTO-GENERATED: manter sincronizado com cmd/cerne/ e os contratos do CLI. -->

## Instalador standalone

Releases para Linux e macOS publicam `install.sh`, `checksums.txt` e binários para `amd64` e
`arm64`. O instalador aceita `--version <version>`, `--runtime <codex|claude|gemini>` e `--help`. Ele
instala somente `~/.local/bin/cerne`, verifica SHA-256 e a versão reportada pelo binário antes da
promoção, recusa destino como diretório ou symlink, nunca usa `sudo` e nunca edita arquivos de
perfil do shell.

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

## `cerne skill install <codex|claude|gemini> [cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish]`

Sem argumento de skill, instala todo o portfólio compatível no perfil do agente do usuário
atual. Codex e Claude recebem `cerne-context`, `cerne-product-discovery` e
`cerne-git-workflow`; Gemini recebe `cerne-git-workflow`. Todos os agentes também recebem a skill de
terceiros `repo-polish`. Com argumento de skill, instala
exatamente aquela skill. Os destinos são
`~/.codex/skills/<skill>`, `~/.claude/skills/<skill>` ou
`~/.gemini/skills/<skill>`.

`cerne-product-discovery` avalia criticamente ideias de produto e features sem criar arquivos ou
iniciar workflow por padrão. Quando uma ideia está pronta e Spec Kit está configurado, pede uma
autorização nova antes de entregar o resumo mínimo da descoberta ao `speckit-specify`. A skill não
está disponível para Gemini nesta versão porque a ponte Spec Kit do Cerne suporta Codex e Claude.

[`repo-polish`](https://github.com/WilliamSampaio/repo-polish) (versão 0.1.2, MIT) avalia a apresentação de um repositório GitHub. Ela não vem
no binário: o Cerne a baixa com Git, sem usar credenciais, e só instala se o conteúdo corresponder à
revisão e à integridade fixadas nesta versão do Cerne. Nenhum arquivo da skill é executado na
instalação. O Cerne nunca procura versões mais novas; uma nova versão fixada chega com uma nova
release. Para usar a skill é preciso Python 3.11+, Git e internet.

Se você já tem a `repo-polish`, o Cerne compara o `metadata.version` da sua cópia com a versão fixada.
Ele procura no perfil do agente, seguindo links simbólicos, e para Codex e Gemini também em
`~/.agents/skills`, que ambos leem. Com a mesma versão ou uma mais nova, o Cerne usa a sua cópia, não
baixa nada e retorna status `0`. Uma cópia mais antiga, ou sem versão legível, é mantida intacta e
tratada como falha, conforme descrito abaixo. O Cerne não verifica nem atualiza cópias que não
instalou.

Na instalação do portfólio, `repo-polish` é a última. Se o download falhar, a integridade não conferir
ou houver uma cópia existente que não possa ser usada, as skills oficiais permanecem instaladas, um aviso em
stderr explica como tentar de novo e o status é `0`. Pedida pelo nome, as mesmas falhas retornam
status `1`. Depois de instalada e íntegra, repetir o comando não exige rede. Para receber somente
skills oficiais, peça cada uma pelo nome.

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

## `cerne workflow setup [--runtime codex|claude]`

Localiza o workspace ancestral mais próximo e materializa o provider declarado no manifesto. Não
aceita provider, caminho nem opção de força. Com `--runtime`, o workflow declarado deve ser Spec Kit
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

## `cerne completion <bash|zsh>`

Imprime em stdout um script de completion de shell que completa os nomes de subcomando do `cerne`,
além da segunda palavra de `config` (`set`/`get`/`unset`), `skill` (`install`), `workflow` (`setup`),
`git` (`inspect`) e `origin` (`set`/`unset`). Após `origin set` ou `origin unset`, sugere apenas
`source` (o repositório principal). Também completa um terceiro e, quando aplicável, um quarto nível nos demais
pontos de vocabulário fechado: `language` depois de `config set|get|unset`; o runtime
(`codex`/`claude`/`gemini`) depois de `skill install`, e o nome da skill depois disso (dependendo do
runtime escolhido — `cerne-context`, `cerne-product-discovery`, `cerne-git-workflow` e `repo-polish`
para `codex`/`claude`; `cerne-git-workflow` e `repo-polish` para `gemini`); e o runtime depois da flag `--runtime` em
`workflow setup --runtime` e `git inspect --runtime`. Outras flags e argumentos livres (caminhos,
nomes de projeto) não são completados. No zsh, o item destacado na lista de sugestões mostra uma
descrição de uma linha no idioma efetivo da invocação; o bash não tem descrição por item na sua API
de completion. Carregue na sessão atual com `eval "$(cerne completion bash)"` ou
`eval "$(cerne completion zsh)"`; para persistir, anexe a mesma saída ao arquivo de inicialização
do seu shell (`~/.bashrc` ou `~/.zshrc`) por conta própria — o Cerne nunca grava nesse arquivo. Não
exige workspace inicializado. Um shell não suportado ou ausente falha como uso inválido com
status 2.

<!-- END AUTO-GENERATED -->
