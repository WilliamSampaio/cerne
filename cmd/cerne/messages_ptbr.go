package main

var portugueseBrazilMessages = map[messageID]string{
	messageSkillHelp: skillHelp,
	messageTriageHelp: `Tria cada mensagem de chat em um workspace Cerne e delega seu fluxo.

Uso:
  cerne triage install <claude|codex>
  cerne triage uninstall <claude|codex>
  cerne triage <on|off|accept|status>
  cerne triage --help

Funcionamento:
  install acrescenta um hook à ferramenta de chat. A cada mensagem enviada
  dentro de um workspace Cerne, o hook entrega ao agente do chat regras curtas
  para classificar o pedido e escolher um fluxo. Fora de um workspace, não faz
  nada. A mensagem nunca é lida nem guardada pelo Cerne.

Arquivos alterados por install:
  claude: ~/.claude/settings.json (ou CLAUDE_CONFIG_DIR)
  codex:  ~/.codex/hooks.json e ~/.codex/rules/cerne.rules (ou CODEX_HOME)
  Passos de leitura rodam sem perguntar; um passo que escreve pede aprovação.
  uninstall remove somente o que foi acrescentado e recusa se foi editado.

Workspace:
  on e off valem para o workspace atual. Depois de install, a triagem vem ligada.
  accept lista os fluxos e papéis guardados no knowledge do workspace atual e
  passa a usá-los nesta máquina. Até lá, eles são ignorados. Mudanças posteriores
  neles também passam a valer.

Saídas:
  Status 0: feito, sem alteração ou ajuda; 1: falha operacional; 2: uso inválido.

Exemplos:
  cerne triage install claude
  cerne triage off
  cerne triage accept
`,
	messagePipelineHelp: `Mostra os fluxos e papéis disponíveis para a triagem.
Show também lista documentos do knowledge para passar com --ref quando se
aplicam.

Uso:
  cerne pipeline list
  cerne pipeline show <fluxo>
  cerne pipeline role <papel>
  cerne pipeline validate
  cerne pipeline --help

Fluxos e papéis próprios:
  Os arquivos são pipelines/<fluxo>.json e agents/<papel>.md, no knowledge do
  workspace ou em ~/.cerne. O workspace prevalece sobre o global, e o global
  sobre o inicial. Os do workspace só são usados depois de cerne triage accept.
  validate confere todos, aceitos ou não.

Diferença para workflow:
  workflow é a ferramenta que produz especificações, como o Spec Kit. pipeline é
  a sequência de passos que atende um pedido.

Saídas:
  Status 0: sucesso ou ajuda; 1: falha operacional; 2: uso inválido.

Exemplo:
  cerne pipeline show question
`,
	messageRuntimeHelp: `Escolhe qual agente executa cada papel.

Uso:
  cerne runtime list
  cerne runtime models [runtime]
  cerne runtime set <papel> <runtime> [--model <modelo>]
                    [--effort <low|medium|high|xhigh|max>] [--workspace]
  cerne runtime unset <papel> [--workspace]
  cerne runtime add <nome> -- <comando> [argumentos]
  cerne runtime remove <nome>
  cerne runtime <block|unblock> <runtime>
  cerne runtime --help

Alcance:
  As escolhas ficam somente nesta máquina, em ~/.cerne/delegation.json.
  --workspace vale para o workspace atual e prevalece. block e unblock valem
  sempre para o workspace atual. Um papel sem runtime é cumprido pelo próprio
  chat.
  Sem --model, o Codex usa gpt-6-sol; os demais usam o próprio padrão.
  Sem --effort, o esforço é medium, exceto em modelos do Antigravity cujo
  nome termina em um nível, como gemini-4-hydrogen-high. O modelo define o nível.
  Comandos declarados sem {effort} não recebem nível de esforço.

Modelos:
  models pede a lista a cada ferramenta, que pode usar a rede. Nenhum prompt é
  enviado. Estar na lista não garante acesso. --model ainda aceita qualquer nome.

Privacidade:
  A tarefa e os arquivos que um agente lê podem ser enviados ao fornecedor dele.

Runtimes declarados:
  add registra um comando que recebe a tarefa e termina sem interação. {model},
  {effort}, {repository} e {task_file} são substituídos nos argumentos. Sem
  {task_file}, a tarefa vai por stdin. O Cerne não consegue limitar o que o
  comando faz. Ele é um nome do PATH ou um caminho absoluto. set exige --model
  quando o comando usa {model}, e o recusa nos demais casos. Só aceita --effort
  quando o comando usa {effort}; sem a opção, {effort} vira medium.

Saídas:
  Status 0: sucesso ou ajuda; 1: falha operacional; 2: uso inválido.

Exemplos:
  cerne runtime set analyst codex
  cerne runtime set reviewer claude --model opus --effort high --workspace
`,
	messageDelegateHelp: `Executa um passo de um fluxo no agente ligado ao papel.

Uso:
  cerne delegate read --pipeline <fluxo> --stage <passo> (--task <texto> | --task-file <arquivo>)
                      [--demand <id>] [--repo <nome>] [--ref <caminho>]... [--timeout <minutos>]
  cerne delegate write --pipeline <fluxo> --stage <passo> --authorized <requested|accepted>
                       (--task <texto> | --task-file <arquivo>) [as mesmas opções]
  cerne delegate --help

Opções:
  --authorized  Só em write: o usuário pediu a alteração (requested) ou aceitou a
                proposta (accepted)
  --demand   Continua um pedido, com o id de um resultado anterior
  --repo     Repositório do passo; source por padrão
  --ref      Arquivo ou diretório do knowledge ou do repositório; pode repetir
  --timeout  De 1 a 240 minutos; 30 por padrão

Efeitos:
  Em read, o agente é proibido de alterar qualquer coisa. Em write, pode alterar
  arquivos somente do repositório do passo. É sempre proibido fazer commit, push,
  trocar de branch ou delegar de novo. Quanto disso é bloqueado depende do
  runtime; por isso, ao final, o Cerne compara o knowledge e todos os repositórios
  registrados. Uma violação encontrada faz o passo falhar e é relatada, sem ser
  revertida. Arquivos ignorados e os de fora dos repositórios não são verificados.
  Um pedido permite no máximo duas escritas, e nenhum outro passo ocorre no
  workspace durante uma escrita.

Auditoria:
  ~/.cerne/audit registra quem executou o quê e o resultado, nunca a tarefa nem a
  resposta. Sem o registro, o agente não é iniciado.

Saídas:
  O resultado é JSON em stdout, inclusive quando o passo falha. Recusas usam
  stderr. Status 0: concluído ou ajuda; 1: recusado ou falhou; 2: uso inválido.

Exemplo:
  cerne delegate read --pipeline question --stage analyze --task 'Por que X acontece?'
  cerne delegate write --pipeline fix --stage implement --authorized requested --task 'Corrija X.'
`,
	messageContextHelp:  contextHelp,
	messageRestoreHelp:  restoreHelp,
	messageInitHelp:     initHelp,
	messageWorkflowHelp: workflowHelp,
	messageDoctorHelp:   doctorHelp,
	messageStatusHelp:   statusHelp,
	messageLinkHelp:     linkHelp,
	messageUnlinkHelp:   unlinkHelp,
	messageMigrateHelp:  migrateHelp,
	messageOriginHelp:   originHelp,
	messageGlobalHelp: `Cerne administra workspaces com repositórios Git independentes de conhecimento e código-fonte.

Uso:
  cerne [--lang <en|pt-BR>] <comando> [argumentos]
  cerne --help
  cerne --version

Para começar:
  setup       Guia a configuração do workspace e do chat
  status      Exibe o estado local dos repositórios
  doctor      Valida a estrutura e a segurança do workspace

Workspace e repositórios:
  init        Cria um workspace Cerne
  restore     Restaura um workspace Cerne existente
  link        Vincula um repositório Git local como source
  unlink      Desvincula um repositório adicional do workspace
  origin      Declara ou remove a origem Git de um repositório
  migrate     Converte o manifesto para o formato atual
  workflow    Inicializa o workflow declarado no workspace

Chat e agentes:
  triage      Tria mensagens do chat e delega o fluxo
  skill       Instala skills do Cerne no workspace ou para o usuário
  pipeline    Mostra os fluxos e papéis usados pela triagem
  runtime     Escolhe qual agente executa cada papel

Usados por agentes e automação:
  context     Exibe o contexto estrutural do workspace
  git         Coordena inspeção Git segura
  delegate    Executa um passo de um fluxo em outro agente

Preferências:
  config      Administra preferências do usuário
  completion  Gera script de completion de shell (bash, zsh)
  uninstall   Remove o Cerne deste computador

Opções:
  --lang       Usa en ou pt-BR somente nesta execução
  --help       Exibe esta ajuda
  --version    Exibe a versão do Cerne

Idioma:
  CERNE_LANG seleciona temporariamente o idioma. A ordem é --lang, CERNE_LANG,
  preferência salva e en. Use "cerne config --help" para persistir a escolha.

Use "cerne <comando> --help" para detalhes de um comando.
`,
	messageConfigHelp: `Administra preferências do usuário do Cerne.

Uso:
  cerne config set language <en|pt-BR>
  cerne config get language
  cerne config unset language
  cerne config --help

Armazenamento:
  A preferência é salva em ~/.cerne/config.json para o usuário atual. O comando
  recusa symlinks e substitui o arquivo de forma atômica.

Precedência:
  --lang, CERNE_LANG, preferência salva e en.
`,
	messageInvalidLanguage:                                    "erro: idioma inválido: %q\ncorreção: use en ou pt-BR\n",
	messageInvalidGlobalOption:                                "erro: opção global inválida\nuso: cerne [--lang <en|pt-BR>] <comando> [argumentos]\n",
	messageConfigUsage:                                        "erro: argumento inválido\nuso: cerne config <set language <en|pt-BR>|get language|unset language>\n",
	messageConfigSet:                                          "Idioma salvo: %s\n",
	messageConfigGet:                                          "Idioma salvo: %s\n",
	messageConfigGetUnset:                                     "Idioma não definido. Padrão atual: en\n",
	messageConfigUnset:                                        "Preferência de idioma removida.\n",
	messageConfigUnsafe:                                       "erro: configuração do usuário insegura\ncorreção: remova symlinks de ~/.cerne ou ~/.cerne/config.json e tente novamente\n",
	messageConfigRead:                                         "erro: não foi possível ler a configuração do usuário\ncorreção: verifique as permissões de ~/.cerne/config.json\n",
	messageConfigInvalid:                                      "erro: configuração de idioma inválida\ncorreção: use cerne --lang pt-BR config set language <en|pt-BR> para repará-la\n",
	messageConfigWrite:                                        "erro: não foi possível atualizar a configuração do usuário\ncorreção: verifique as permissões de ~/.cerne e tente novamente\n",
	messageHomeUnavailable:                                    "erro: não foi possível localizar o diretório pessoal\ncorreção: configure um diretório pessoal acessível\n",
	"skill.usage":                                             "erro: argumento inválido\nuso: cerne skill install <codex|claude|antigravity> [cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish|ponytail] [--global]\n",
	"skill.workspace-required":                                "erro: workspace não encontrado\ncorreção: entre em um workspace Cerne ou use --global para instalar em todos os projetos\n",
	"skill.machine":                                           "Usando skill da máquina: %s\n",
	"skill.failure.machine-outdated-managed":                  "erro: a skill da máquina está desatualizada\ncorreção: execute cerne skill install %s %s --global\n",
	"skill.failure.machine-outdated":                          "erro: a skill da máquina está desatualizada\ncorreção: atualize ou mova a cópia da máquina antes de instalar neste workspace\n",
	"skill.failure.machine-conflict":                          "erro: skill da máquina não reconhecida conflita com a instalação no workspace\ncorreção: mova a cópia da máquina antes de instalar neste workspace\n",
	"skill.installed":                                         "Skill instalada: %s\n",
	"skill.already":                                           "Skill já instalada: %s\n",
	"skill.upgraded":                                          "Skill atualizada: %s\n",
	"skill.result":                                            "Agente: %s\nVersão: %s\nDestino: %s\n",
	"skill.available":                                         "Skill já disponível: %s\n",
	"skill.available.note":                                    "Não instalada pelo Cerne: esta cópia é usada como está, e o Cerne não a verifica nem atualiza\n",
	"skill.failure.existing-outdated":                         "erro: a cópia existente tem a versão %s, mais antiga que a %s: %s\ncorreção: atualize-a com a ferramenta que a instalou ou mova-a para o Cerne instalar a dele\n",
	"skill.third-party.source":                                "Origem de terceiros: %s (%s)\n",
	"skill.third-party.skipped":                               "aviso: %s não foi instalada: %stente novamente: cerne skill install %s %s\n",
	"skill.failure.git-missing":                               "erro: Git não encontrado no PATH\ncorreção: instale o Git e execute o comando novamente\n",
	"skill.failure.origin-unavailable":                        "erro: não foi possível baixar a skill da origem\ncorreção: verifique a conexão e execute o comando novamente\n",
	"skill.failure.integrity-mismatch":                        "erro: o conteúdo baixado difere do fixado pelo Cerne\ncorreção: atualize o Cerne e tente novamente\n",
	"skill.failure.default":                                   "erro: não foi possível instalar a skill\ncorreção: verifique permissões e tente novamente\n",
	"skill.failure.home-unavailable":                          "erro: não foi possível localizar o diretório pessoal\ncorreção: configure um diretório pessoal acessível\n",
	"skill.failure.destination-invalid":                       "erro: destino do agente inválido\ncorreção: configure um diretório pessoal acessível\n",
	"skill.failure.audit-start-failed":                        "erro: não foi possível registrar a tentativa de instalação\ncorreção: verifique a segurança e as permissões de ~/.cerne/audit\n",
	"skill.failure.install-failed":                            "erro: não foi possível instalar a skill\ncorreção: verifique permissões e tente novamente\n",
	"skill.failure.audit-finalization-failed":                 "erro: não foi possível finalizar a auditoria da instalação\ncorreção: verifique ~/.cerne/audit antes de tentar novamente\n",
	"skill.failure.package-unavailable":                       "erro: pacote oficial cerne-skills incorporado está inacessível\ncorreção: verifique o diretório temporário e reinstale o Cerne\n",
	"skill.failure.manifest-invalid":                          "erro: manifesto do pacote cerne-skills inválido\ncorreção: reinstale o Cerne\n",
	"skill.failure.manifest-incompatible":                     "erro: pacote cerne-skills incompatível\ncorreção: atualize ou reinstale o Cerne\n",
	"skill.failure.adapter-missing":                           "erro: adaptador do agente ausente no pacote cerne-skills\ncorreção: atualize ou reinstale o Cerne\n",
	"skill.failure.skill-missing":                             "erro: skill ausente no pacote cerne-skills\ncorreção: use uma skill oficial suportada ou atualize o Cerne\n",
	"skill.failure.unsafe-package":                            "erro: pacote cerne-skills contém conteúdo inseguro\ncorreção: reinstale o Cerne\n",
	"skill.failure.destination-inaccessible":                  "erro: destino do agente inacessível\ncorreção: verifique permissões no perfil do agente\n",
	"skill.failure.unknown-destination":                       "erro: destino existente não é gerenciado pelo Cerne\ncorreção: mova o conteúdo existente antes de instalar ou atualizar\n",
	"skill.failure.promotion-failed":                          "erro: não foi possível promover a instalação\ncorreção: verifique permissões no perfil do agente\n",
	"context.usage":                                           "erro: argumento inválido\nuso: cerne context [--json]\n",
	"context.workspace":                                       "Workspace: %s\n",
	"context.status":                                          "Status: %s\n",
	"context.root":                                            "Root: %s\n",
	"context.knowledge":                                       "\nKnowledge: %s\n",
	"context.source":                                          "\nSource: %s\n",
	"context.location":                                        "Localização: %s\n",
	"context.workflow.not-declared":                           "Workflow: não declarado\n",
	"context.workflow":                                        "Workflow: %s (%s)\n",
	"context.problem":                                         "%s %s: %s\n",
	"context.correction":                                      "  Correção: %s\n",
	"context.label.product":                                   "Product",
	"context.label.specs":                                     "Specs",
	"context.label.decisions":                                 "Decisions",
	"context.label.policies":                                  "Policies",
	"context.label.location":                                  "Localização",
	"context.workflow.unset":                                  "não declarado",
	"context.location.inside":                                 "interno ao workspace",
	"context.location.outside":                                "externo ao workspace",
	"context.status.healthy":                                  "saudável",
	"context.status.warning":                                  "aviso",
	"context.status.invalid":                                  "inválido",
	"context.workflow.pending":                                "pendente",
	"context.workflow.ready":                                  "pronto",
	"context.workflow.invalid":                                "inválido",
	"context.workflow.unknown-provider":                       "provider desconhecido",
	"context.component.workspace":                             "Workspace",
	"context.component.manifest":                              "Manifesto",
	"context.component.knowledge":                             "Knowledge",
	"context.component.source":                                "Source",
	"context.component.workflow":                              "Workflow",
	"context.problem.workspace-not-found.detail":              "não localizado",
	"context.problem.workspace-not-found.correction":          "crie um workspace com cerne init <nome-do-projeto> ou restaure um com cerne restore <origem-knowledge> --clone <origem-source>",
	"context.problem.manifest-invalid.detail":                 "ausente ou inválido",
	"context.problem.manifest-invalid.correction":             "corrija ou restaure knowledge/cerne.json",
	"context.problem.manifest-outdated.detail":                "formato anterior",
	"context.problem.manifest-outdated.correction":            "execute cerne migrate para converter knowledge/cerne.json",
	"context.problem.manifest-version-unsupported.detail":     "versão não suportada",
	"context.problem.manifest-version-unsupported.correction": "use uma versão compatível do Cerne",
	"context.problem.knowledge-invalid.detail":                "ausente ou inseguro",
	"context.problem.knowledge-invalid.correction":            "restaure o diretório knowledge",
	"context.problem.source-invalid.detail":                   "ausente ou inseguro",
	"context.problem.source-invalid.correction":               "corrija o caminho source no manifesto",
	"context.problem.required-directory-invalid.detail":       "diretório obrigatório ausente ou inválido",
	"context.problem.required-directory-invalid.correction":   "restaure o diretório indicado pelo componente",
	"context.problem.workflow-pending.detail":                 "pendente",
	"context.problem.workflow-pending.correction":             "execute cerne workflow setup quando o provider estiver disponível",
	"context.problem.workflow-invalid.detail":                 "estrutura inválida ou parcial",
	"context.problem.workflow-invalid.correction":             "corrija a estrutura antes de continuar",
	"context.problem.workflow-unknown-provider.detail":        "provider não suportado",
	"context.problem.workflow-unknown-provider.correction":    "use speckit ou openspec no manifesto",
	messageGitHelp:                                            gitHelp,
	messageCompletionHelp: `Gera um script de completion de shell para o cerne-cli.

Uso:
  cerne completion <bash|zsh>
  cerne completion --help

Shells suportados: bash, zsh

Carregar na sessão atual:
  eval "$(cerne completion bash)"
  eval "$(cerne completion zsh)"

Para persistir entre sessões, anexe a mesma saída ao arquivo de inicialização
do seu shell (~/.bashrc para bash, ~/.zshrc para zsh) e reinicie o shell. O
Cerne nunca grava nesse arquivo por conta própria.

Saída:
  O script usa stdout; --help usa stdout. Status 0: impresso ou ajuda;
  2: shell inválido ou não suportado.

Efeitos:
  Somente leitura. Não exige workspace inicializado e não lê nem grava
  nenhum arquivo.
`,
	"git.usage":                                         "erro: argumento inválido\nuso: cerne git inspect --runtime <codex|claude|antigravity> --task <task-id> --json\n",
	"git.inspect.usage":                                 "erro: argumento inválido\nuso: cerne git inspect --runtime <codex|claude|antigravity> --task <task-id> --json\n",
	"git.inspect.agent-deprecated":                      "aviso: --agent está depreciada; use --runtime %s\n",
	"git.failure":                                       "erro: não foi possível consultar o Git do workspace\ncorreção: verifique o workspace e tente novamente\n",
	"command.missing":                                   "erro: informe um comando\nuso: cerne <setup|init|restore|doctor|status|link|unlink|origin|migrate|workflow|context|skill|git|triage|pipeline|runtime|delegate|config|completion|uninstall>\n",
	"command.unknown":                                   "erro: comando desconhecido\nuso: cerne <setup|init|restore|doctor|status|link|unlink|origin|migrate|workflow|context|skill|git|triage|pipeline|runtime|delegate|config|completion|uninstall>\n",
	"completion.desc.uninstall":                         "Remove o Cerne deste computador",
	"completion.desc.setup":                             "Guia a configuração do workspace e do chat",
	"completion.desc.setup.plain":                       "Usa escolhas por número",
	"common.cwd":                                        "erro: não foi possível obter o diretório atual\ncorreção: execute o comando em um diretório acessível\n",
	"common.git":                                        "erro: Git indisponível\ncorreção: instale o Git e disponibilize-o no PATH\n",
	"common.home":                                       "erro: não foi possível localizar o diretório pessoal\ncorreção: configure um diretório pessoal acessível\n",
	"restore.usage":                                     "uso: cerne restore <origem-knowledge> [--source <caminho> | --clone <origem-source>] [--use-declared-origins]\n",
	"restore.authorization-required":                    "erro: a entrada não é um terminal e a restauração não foi autorizada\ncorreção: informe --use-declared-origins para usar as origens do manifesto, ou --clone ou --source\n",
	"restore.plan":                                      "Repositórios declarados em %s:\n",
	"restore.confirm":                                   "Clonar estes repositórios? [s/N] ",
	"restore.repository.cloned":                         "Repositório clonado: %s (%s)\n",
	"restore.repository.missing":                        "Repositório não obtido: %s (%s)\n  Correção: obtenha o repositório e execute cerne link <caminho> --as %s --replace\n",
	"migrate.usage":                                     "erro: argumento inválido\nuso: cerne migrate\n",
	"migrate.converted":                                 "Manifesto convertido para o formato 2.\nRevise e faça commit de cerne.json no repositório knowledge.\n",
	"origin.usage":                                      "erro: argumento inválido\nuso: cerne origin <set|unset> <nome>\n",
	"origin.set":                                        "Origem declarada: %s\nAviso: a origem fica visível a quem tiver acesso ao knowledge e permanece no histórico Git após o commit.\n",
	"origin.unset":                                      "Origem removida: %s\nAviso: o histórico Git do knowledge não é reescrito.\n",
	"manifest.failure.default":                          "erro: não foi possível atualizar o manifesto\ncorreção: verifique o workspace e tente novamente\n",
	"link.origin-removed":                               "Origem declarada do repositório anterior removida.\n",
	"completion.desc.origin":                            "Declara ou remove a origem Git de um repositório",
	"completion.desc.origin.set":                        "Declara a origem a partir do remoto origin",
	"completion.desc.origin.unset":                      "Remove a origem declarada",
	"completion.desc.origin.source":                     "Repositório principal",
	"completion.desc.migrate":                           "Converte o manifesto para o formato atual",
	"restore.invalid-argument":                          "erro: argumento inválido\n",
	"restore.invalid-knowledge-origin":                  "erro: origem do knowledge inválida\n",
	"restore.invalid-source-origin":                     "erro: origem de clone do source inválida\n",
	"restore.failure.default":                           "erro: não foi possível restaurar o workspace\ncorreção: verifique a auditoria e tente novamente\n",
	"restore.result":                                    "Workspace %q restaurado.\nKnowledge: %s\n",
	"restore.source.cloned":                             "Source clonado: %s\n",
	"restore.source.linked":                             "Source vinculado: %s\n",
	"restore.manifest.changed":                          "Manifesto: referência de source atualizada.\n",
	"init.usage":                                        "uso: cerne init <project-name> [--source <caminho> | --clone <origem>] [--workflow <speckit|openspec> [--runtime <codex|claude>]]\n",
	"init.agent-deprecated":                             "aviso: --agent está depreciada; use --runtime %s\n",
	"init.invalid-argument":                             "erro: argumento inválido\n",
	"init.invalid-name":                                 "erro: nome de projeto inválido; use de 1 a 255 caracteres ASCII, comece por letra ou número e não use nomes reservados\n",
	"init.invalid-workflow":                             "erro: workflow inválido: use speckit ou openspec\n",
	"init.invalid-clone-origin":                         "erro: origem de clone inválida\n",
	"init.destination-unsafe":                           "erro: destino inseguro\ncorreção: escolha um destino inexistente ou vazio\n",
	"init.failure.default":                              "erro: não foi possível criar o workspace\ncorreção: verifique permissões e tente novamente\n",
	"init.workflow.failure":                             "erro: não foi possível inicializar workflow %s: %s\n",
	"init.workflow.correction":                          "correção: corrija ou atualize %s e execute %q dentro de %s\n",
	"init.result":                                       "Workspace %q criado.\nKnowledge: %s\nSource: %s\n",
	"init.result.knowledge":                             "Workspace %q criado.\nKnowledge: %s\n",
	"init.source.linked":                                "Source vinculado: %s\n",
	"init.source.cloned":                                "Source clonado: %s\n",
	"init.workflow.result":                              "Workflow: %s\nSetup: %s\n",
	"init.result.workflow":                              "Workspace %q criado.\nKnowledge: %s\nSource: %s\nWorkflow: %s\nSetup: %s\n",
	"workflow.state.configured":                         "concluído",
	"workflow.state.pending":                            "pendente",
	"agent.discovery":                                   "Agent: %s\nDescoberta: pronta\n",
	"workflow.pending.warning":                          "aviso: executável %q não encontrado; workflow %s não inicializado\n",
	"workflow.pending.correction":                       "correção: instale %s e execute %q dentro do workspace\n",
	"workflow.switch-unsupported":                       "erro: workflow %q já declarado no manifesto\ncorreção: trocar de provider não é suportado\n",
	"workflow.provider-missing":                         "erro: executável %q não encontrado\ncorreção: instale-o e repita cerne workflow setup --provider %s\n",
	"workflow.manifest-changed":                         "erro: manifesto alterado durante a preparação\ncorreção: preserve a edição e revise a estrutura criada em %s\n",
	"workflow.usage":                                    "erro: argumento inválido\nuso: cerne workflow setup [--runtime <codex|claude>] | cerne workflow setup --provider <speckit|openspec> [--runtime <codex|claude>]\n",
	"workflow.agent-deprecated":                         "aviso: --agent está depreciada; use --runtime %s\n",
	"workflow.failure.default":                          "erro: não foi possível inicializar o workflow\ncorreção: verifique o workspace e tente novamente\n",
	"workflow.executor.missing":                         "erro: executável %q não encontrado\ncorreção: instale %s e execute novamente\n",
	"workflow.result":                                   "Workflow: %s\nKnowledge: %s\n",
	"workflow.unchanged":                                "Nenhuma alteração necessária.\n",
	"workflow.completed":                                "Setup concluído.\n",
	"doctor.usage":                                      "erro: argumento inválido\nuso: cerne doctor\n",
	"diagnosis.line":                                    "%s %s: %s",
	"diagnosis.correction":                              "; correção: %s",
	"diagnosis.invalid":                                 "Workspace inválido\n",
	"diagnosis.warning":                                 "Workspace com avisos\n",
	"diagnosis.healthy":                                 "Workspace saudável\n",
	"status.usage":                                      "erro: argumento inválido\nuso: cerne status\n",
	"status.failure.default":                            "erro: não foi possível consultar o workspace\ncorreção: verifique o workspace e tente novamente\n",
	"status.project":                                    "Projeto: %s\n",
	"status.workspace":                                  "Workspace: %s\n\n",
	"status.path":                                       "  Caminho: %s\n",
	"status.branch":                                     "  Branch: %s\n",
	"status.commit":                                     "  Commit: %s\n",
	"status.state":                                      "  Estado: %s\n",
	"status.modified":                                   "  Modificados: %d\n",
	"status.staged":                                     "  Em stage: %d\n",
	"status.untracked":                                  "  Não rastreados: %d\n",
	"status.next":                                       "Próximo comando: %s\n",
	"status.repository.knowledge":                       "Knowledge",
	"status.repository.source":                          "Source",
	"status.label.path":                                 "Caminho",
	"status.label.branch":                               "Branch",
	"status.label.commit":                               "Commit",
	"status.label.state":                                "Estado",
	"status.label.modified":                             "Modificados",
	"status.label.staged":                               "Em stage",
	"status.label.untracked":                            "Não rastreados",
	"status.state.invalid":                              "vínculo inválido",
	"status.state.clean":                                "limpo",
	"status.state.pending":                              "alterações pendentes",
	"status.branch.detached-head":                       "detached HEAD",
	"status.commit.no-commits":                          "sem commits",
	"unlink.usage":                                      "erro: argumento inválido\nuso: cerne unlink <nome>\n",
	"unlink.failure.default":                            "erro: não foi possível desvincular o repositório\ncorreção: verifique o workspace e tente novamente\n",
	"unlink.removed":                                    "Repositório removido: %s (%s)\n",
	"link.usage":                                        "erro: argumento inválido\nuso: cerne link <caminho> [--as <nome>] [--replace]\n",
	"completion.usage":                                  "erro: shell inválido\nuso: cerne completion <bash|zsh>\n",
	"completion.desc.init":                              "Cria um workspace Cerne",
	"completion.desc.restore":                           "Restaura um workspace Cerne existente",
	"completion.desc.doctor":                            "Valida a estrutura e a segurança do workspace",
	"completion.desc.status":                            "Exibe o estado local dos repositórios",
	"completion.desc.unlink":                            "Desvincula um repositório adicional do workspace",
	"completion.desc.link":                              "Vincula um repositório Git local como source",
	"completion.desc.workflow":                          "Inicializa o workflow declarado no workspace",
	"completion.desc.context":                           "Exibe o contexto estrutural do workspace",
	"completion.desc.skill":                             "Instala skills Cerne no perfil do agente",
	"completion.desc.git":                               "Coordena inspeção Git segura",
	"completion.desc.config":                            "Administra preferências do usuário",
	"completion.desc.completion":                        "Gera script de completion de shell (bash, zsh)",
	"completion.desc.config.set":                        "Salva a preferência de idioma",
	"completion.desc.config.get":                        "Exibe a preferência de idioma salva",
	"completion.desc.config.unset":                      "Remove a preferência de idioma salva",
	"completion.desc.skill.install":                     "Instala uma skill para um runtime de agente",
	"completion.desc.workflow.setup":                    "Executa a preparação do workflow declarado",
	"completion.desc.git.inspect":                       "Relata o estado Git sanitizado para uma tarefa do agente",
	"completion.desc.config.language":                   "A única chave que o config administra",
	"completion.desc.agent.codex":                       "Runtime do agente Codex",
	"completion.desc.agent.claude":                      "Runtime do agente Claude",
	"completion.desc.agent.antigravity":                 "Runtime do agente Antigravity",
	"completion.desc.skillname.cerne-context":           "Skill de contexto estrutural do workspace",
	"completion.desc.skillname.cerne-product-discovery": "Skill de avaliação de ideias de produto e feature",
	"completion.desc.skillname.repo-polish":             "Skill de terceiros que avalia a apresentação de repositórios GitHub",
	"completion.desc.skillname.ponytail":                "Skill de terceiros para código enxuto em todos os projetos",
	"completion.desc.skillname.cerne-git-workflow":      "Skill de inspeção Git segura",
	"completion.desc.triage":                            "Tria mensagens do chat e delega o fluxo",
	"completion.desc.triage.install":                    "Acrescenta o hook de triagem a um chat",
	"completion.desc.triage.uninstall":                  "Remove o que install acrescentou a um chat",
	"completion.desc.triage.on":                         "Liga a triagem neste workspace",
	"completion.desc.triage.off":                        "Desliga a triagem neste workspace",
	"completion.desc.triage.accept":                     "Aceita os fluxos e papéis deste workspace",
	"completion.desc.triage.status":                     "Mostra a situação da triagem",
	"completion.desc.pipeline":                          "Mostra os fluxos e papéis usados pela triagem",
	"completion.desc.pipeline.list":                     "Lista os fluxos e papéis",
	"completion.desc.pipeline.show":                     "Mostra os passos de um fluxo",
	"completion.desc.pipeline.role":                     "Mostra as instruções de um papel",
	"completion.desc.pipeline.validate":                 "Verifica os fluxos e papéis próprios",
	"completion.desc.runtime":                           "Escolhe qual agente executa cada papel",
	"completion.desc.runtime.list":                      "Lista os runtimes e quem cumpre cada papel",
	"completion.desc.runtime.models":                    "Lista os modelos informados por cada ferramenta",
	"completion.desc.runtime.set":                       "Escolhe o runtime de um papel",
	"completion.desc.runtime.unset":                     "Remove a escolha de um papel",
	"completion.desc.runtime.add":                       "Declara um runtime",
	"completion.desc.runtime.remove":                    "Remove um runtime declarado",
	"completion.desc.runtime.block":                     "Impede um runtime neste workspace",
	"completion.desc.runtime.unblock":                   "Libera um runtime neste workspace",
	"completion.desc.delegate":                          "Executa um passo de um fluxo em outro agente",
	"completion.desc.delegate.read":                     "Executa um passo que só lê",
	"completion.desc.delegate.write":                    "Executa um passo que altera arquivos",
	"completion.desc.flow.question":                     "Investiga o projeto para responder",
	"completion.desc.flow.fix":                          "Corrige algo que não funciona",
	"completion.desc.flow.improvement":                  "Muda ou amplia algo que já funciona",
	"completion.desc.flow.idea":                         "Avalia uma ideia ainda vaga",
	"completion.desc.role.advisor":                      "Avalia uma ideia criticamente",
	"completion.desc.role.analyst":                      "Investiga e apresenta evidências",
	"completion.desc.role.implementer":                  "Implementa e verifica uma mudança",
	"completion.desc.role.reviewer":                     "Revisa uma mudança e relata problemas",
	"link.failure.default":                              "erro: não foi possível vincular o source\ncorreção: verifique o workspace e tente novamente\n",
	"repository.current":                                "Repositório %s: %s\n",
	"repository.previous":                               "Caminho anterior: %s\n",
	"repository.new":                                    "Repositório %s: %s\n",
	"link.project":                                      "Projeto: %s\n",
	"link.current":                                      "Source atual: %s\n",
	"link.unchanged":                                    "Nenhuma alteração necessária.\n",
	"link.previous":                                     "Source anterior: %s\n",
	"link.new":                                          "Novo source: %s\n",
	"link.updated":                                      "Manifesto atualizado.\n",
	"failure.cause":                                     "erro: %s\n",
	"failure.cause.path":                                "erro: %s: %s\n",
	"failure.correction":                                "correção: %s\n",
	"failure.operational":                               "falha operacional",
	"failure.check-and-retry":                           "verifique o workspace e tente novamente",
	"delegation.failure":                                "erro: %s: %s\n",
	"delegation.failure.detail":                         "detalhe: %s\n",
	"delegation.failure.path":                           "caminho: %s\n",
	"delegation.failure.default":                        "erro: não foi possível concluir a operação\ncorreção: execute cerne triage status e tente novamente\n",
	"delegation.reason.syntax":                          "conteúdo ilegível",
	"delegation.reason.missing-field":                   "campo ausente",
	"delegation.reason.unknown-field":                   "campo desconhecido",
	"delegation.reason.unsupported-field":               "campo ainda não aceito nesta versão",
	"delegation.reason.invalid-value":                   "valor inválido",
	"delegation.reason.unknown-agent":                   "papel inexistente",
	"delegation.reason.unknown-pipeline":                "fluxo inexistente",
	"delegation.reason.unsafe-file":                     "o arquivo ou diretório é um link simbólico, não é um arquivo ou diretório comum ou não pôde ser lido",
	"delegation.origin.builtin":                         "inicial",
	"delegation.origin.global":                          "global",
	"delegation.origin.workspace":                       "workspace",
	"delegation.invalid":                                "inválido",
	"delegation.pending":                                "aviso: este workspace tem fluxos ou papéis próprios que não foram aceitos nesta máquina e estão sendo ignorados; execute cerne triage accept para listá-los e aceitá-los\n",
	"delegation.executor.chat":                          "este chat",
	"delegation.executor.blocked":                       "este chat; %s está impedido neste workspace",
	"runtime.usage":                                     "erro: argumento inválido\nuso: cerne runtime <list|models|set|unset|add|remove|block|unblock>; veja cerne runtime --help\n",
	"runtime.models.blocked":                            "  %s está impedido neste workspace\n",
	"runtime.models.unsupported":                        "  %s não informa os modelos; --model ainda aceita qualquer nome\n",
	"runtime.models.unavailable":                        "  %s não está instalado\n",
	"runtime.models.timeout":                            "  %s demorou demais para informar os modelos; abra a ferramenta e verifique a autenticação e a conexão\n",
	"runtime.models.interrupted":                        "  consulta dos modelos de %s interrompida\n",
	"runtime.models.failed":                             "  %s não conseguiu informar os modelos; abra a ferramenta e verifique a autenticação e a conexão\n",
	"runtime.models.default":                            "padrão",
	"runtime.models.error":                              "erro: %s\n",
	"runtime.models.note":                               "Estar na lista não garante acesso. --model ainda aceita qualquer nome.\n",
	"runtime.set":                                       "O papel %s será cumprido por %s.\n",
	"runtime.unset":                                     "Escolha removida para o papel %s.\n",
	"runtime.add":                                       "Runtime declarado: %s\n",
	"runtime.remove":                                    "Runtime removido: %s\n",
	"runtime.block":                                     "Runtime impedido neste workspace: %s\n",
	"runtime.unblock":                                   "Runtime liberado neste workspace: %s\n",
	"runtime.sends-content":                             "Aviso: a tarefa e os arquivos lidos podem ser enviados ao fornecedor de %s.\n",
	"runtime.not-available":                             "aviso: ainda não é possível executar %s; instale-o ou use um runtime listado como disponível\n",
	"runtime.limits.unknown":                            "Aviso: o Cerne não consegue limitar o que %s lê ou grava; só verifica os repositórios ao final.\n",
	"runtime.limit.reads-not-contained":                 "Aviso: %s consegue ler arquivos fora do repositório e das referências.\n",
	"runtime.limit.shell-writes-not-contained":          "Aviso: quando %s pode executar comandos, eles podem gravar fora do repositório.\n",
	"runtime.list.runtimes":                             "Runtimes:\n",
	"runtime.list.agents":                               "Papéis:\n",
	"runtime.state.available":                           "disponível",
	"runtime.state.unavailable":                         "indisponível",
	"runtime.state.blocked":                             "impedido neste workspace",
	"pipeline.usage":                                    "erro: argumento inválido\nuso: cerne pipeline <list|show <fluxo>|role <papel>|validate>\n",
	"definition.flow.fix":                               "Corrige algo que falha ou se comporta errado.",
	"definition.flow.idea":                              "Avalia uma ideia vaga ou se vale a pena fazê-la.",
	"definition.flow.improvement":                       "Faz uma mudança ou adição definida no que já funciona.",
	"definition.flow.question":                          "Investiga como ou por que o projeto se comporta assim.",
	"definition.role.advisor":                           "Avalia uma ideia com senso crítico antes de alguém construí-la.",
	"definition.role.analyst":                           "Investiga uma pergunta ou problema e relata as evidências.",
	"definition.role.implementer":                       "Implementa uma mudança definida em um repositório e a verifica.",
	"definition.role.reviewer":                          "Revisa uma mudança em relação ao objetivo e relata problemas reais.",
	"doctor.title":                                      "Verificação do workspace",
	"pipeline.list.title":                               "Fluxos e papéis",
	"runtime.list.title":                                "Agentes e papéis",
	"triage.status.title":                               "Triagem",
	"pipeline.list.pipelines":                           "Fluxos:\n",
	"pipeline.list.agents":                              "Papéis:\n",
	"pipeline.list.invalid":                             "\nHá definições inválidas; execute cerne pipeline validate para ver as causas.\n",
	"pipeline.title":                                    "Fluxo: %s (%s)\n%s\n\n",
	"pipeline.stage":                                    "%d. %s: %s, %s, %s\n   %s\n",
	"pipeline.access.read":                              "só lê",
	"pipeline.access.write":                             "escreve",
	"pipeline.next":                                     "\nPode propor em seguida: %s\n",
	"pipeline.knowledge.heading":                        "Documentos do knowledge (passe com --ref os que se aplicam):\n",
	"pipeline.knowledge.omitted":                        "  %d omitidos; veja %s.\n",
	"pipeline.role":                                     "Papel: %s (%s)\n%s\n\n",
	"pipeline.validate.valid":                           "Definições válidas. Papéis: %d; fluxos: %d.\n",
	"pipeline.validate.none":                            "Nenhuma definição própria para conferir; somente as iniciais estão em uso.\n",
	"delegate.usage":                                    "erro: argumento inválido\nuso: cerne delegate <read|write> --pipeline <fluxo> --stage <passo> [--authorized <requested|accepted>, obrigatório em write] (--task <texto> | --task-file <arquivo>); veja cerne delegate --help\n",
	"triage.usage":                                      "erro: argumento inválido\nuso: cerne triage <install|uninstall> <claude|codex> ou cerne triage <on|off|accept|status>\n",
	"triage.install.files":                              "Alterando a configuração de %s:\n",
	"triage.install.changes":                            "Acrescenta um hook por mensagem, libera cerne delegate read e pergunta antes de cerne delegate write.\n",
	"triage.install.done":                               "Triagem instalada em %s.\n",
	"triage.install.unchanged":                          "A triagem já está instalada em %s.\n",
	"triage.install.codex-approval":                     "O Codex ignora hooks novos até você aprová-los: abra o Codex, execute /hooks e aprove o hook do Cerne.\n",
	"triage.install.next":                               "Abra um chat novo e escolha quem cumpre cada papel com cerne runtime set.\n",
	"triage.uninstall.done":                             "Triagem removida de %s.\n",
	"triage.uninstall.absent":                           "A triagem não está instalada em %s.\n",
	"triage.on":                                         "Triagem ligada em %s\n",
	"triage.off":                                        "Triagem desligada em %s\n",
	"triage.accept.none":                                "Este workspace não tem fluxos nem papéis próprios; nada foi aceito.\n",
	"triage.accept.invalid":                             "Inválidos, sem uso até serem corrigidos; execute cerne pipeline validate para ver as causas:\n",
	"triage.accept.done":                                "\nAceitos nesta máquina. Mudanças posteriores nesses arquivos também passam a valer, porque o aceite é por workspace.\n",
	"triage.accept.unchanged":                           "\nEste workspace já estava aceito nesta máquina; nada mudou.\n",
	"triage.status.chats":                               "Chats:\n",
	"triage.status.no-workspace":                        "Workspace: nenhum aqui; a triagem não age\n",
	"triage.status.on":                                  "Workspace: %s, triagem ligada\n",
	"triage.status.off":                                 "Workspace: %s, triagem desligada\n",
	"triage.definitions.accepted":                       "Fluxos e papéis próprios: aceitos nesta máquina\n",
	"triage.definitions.pending":                        "Fluxos e papéis próprios: não aceitos; execute cerne triage accept\n",
	"triage.definitions.none":                           "Fluxos e papéis próprios: nenhum\n",
	"triage.state.absent":                               "não instalada",
	"triage.state.modified":                             "configuração alterada depois da instalação; execute cerne triage install %s",
	"triage.state.seen":                                 "instalada; agiu pela última vez em %s",
	"triage.state.waiting":                              "instalada; ainda não agiu",
	"triage.state.waiting-approval":                     "instalada; ainda não agiu, aprove o hook com /hooks no Codex",
}
