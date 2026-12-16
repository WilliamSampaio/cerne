package main

var englishMessages = map[messageID]string{
	messageSkillHelp: `Installs the Cerne skill portfolio in the nearest Cerne workspace by default.

Usage:
  cerne skill install <codex|claude|antigravity> [--global]
  cerne skill install <codex|claude|antigravity> <cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish|ponytail> [--global]
  cerne skill install --help
  cerne skill --help

Destinations:
  By default, Claude Code uses <workspace>/.claude/skills; Codex and Antigravity
  use <workspace>/.agents/skills. These skills affect only this project.
  --global installs for all projects: Claude Code uses ~/.claude/skills,
  Codex ~/.codex/skills, and Antigravity ~/.gemini/config/skills.
  If the agent already loads a machine copy of the same or newer version,
  Cerne uses it. Older or unrecognized machine copies block that skill.

Package:
  Uses the official cerne-skills package embedded in the binary, without network
  access. The manifest, requested skill, agent adapter, and cerne.context.v1
  schema are validated before the destination is changed.

Third-party skill:
  repo-polish 0.1.2 (MIT) reviews how GitHub repositories present themselves.
  Origin: https://github.com/WilliamSampaio/repo-polish
  It is not embedded: Cerne downloads it with Git, without credentials, and
  checks the revision and integrity pinned in this version before installing.
  Nothing in it runs during installation. Using it requires Python 3.11+, Git,
  and internet access. If you already have the same version or a newer one in
  the agent profile, or in ~/.agents/skills for codex and antigravity, Cerne uses your
  copy and downloads nothing. Without a skill name, it is installed after the official
  skills; if it fails, they stay installed and the command warns on stderr with
  status 0. When requested by name, failure returns status 1.
  ponytail 5.4.0 (MIT) changes how the agent writes code in this project by default;
  with --global it changes all your projects.
  Origin: https://github.com/DietrichGebert/ponytail
  "stop ponytail" turns it off in a conversation. Delete its skill folder to
  remove it; installing the portfolio again brings it back. It follows the
  same pinned download, integrity, and existing-copy rules.

Output:
  Success and help use stdout. Failures use stderr.
  Status 0: installed, already installed, or upgraded; 1: operational failure;
  2: invalid usage.

Effects:
  Creates a private audit in ~/.cerne/audit. Refuses unknown destinations,
  symlinks, and incompatible packages; reinstalling the same version is a no-op.

Examples:
  cerne skill install codex
  cerne skill install claude cerne-product-discovery
  cerne skill install antigravity cerne-git-workflow
  cerne skill install claude repo-polish
  cerne skill install claude ponytail --global
`,
	messageTriageHelp: `Triages each chat message in a Cerne workspace and delegates its flow.

Usage:
  cerne triage install <claude|codex>
  cerne triage uninstall <claude|codex>
  cerne triage <on|off|accept|status>
  cerne triage --help

How it works:
  install adds a hook to the chat tool. With each message sent inside a Cerne
  workspace, the hook gives the chat agent short rules to classify the request
  and choose a flow. Outside a workspace it does nothing. The message is never
  read or stored by Cerne.

Files changed by install:
  claude: ~/.claude/settings.json (or CLAUDE_CONFIG_DIR)
  codex:  ~/.codex/hooks.json and ~/.codex/rules/cerne.rules (or CODEX_HOME)
  Reading stages run without asking; a stage that writes asks for approval.
  uninstall removes only what was added and refuses if it was edited.

Workspace:
  on and off apply to the current workspace. After install, triage is on.
  accept lists the flows and roles in the knowledge of the current workspace and
  starts using them on this machine. Until then they are ignored. Later changes
  to them also take effect.

Output:
  Status 0: done, unchanged, or help; 1: operational failure; 2: invalid usage.

Examples:
  cerne triage install claude
  cerne triage off
  cerne triage accept
`,
	messagePipelineHelp: `Shows the flows and roles available for triage.
Show also lists knowledge documents to pass with --ref when they apply.

Usage:
  cerne pipeline list
  cerne pipeline show <flow>
  cerne pipeline role <role>
  cerne pipeline validate
  cerne pipeline --help

Your own flows and roles:
  Files are pipelines/<flow>.json and agents/<role>.md, in the workspace
  knowledge or in ~/.cerne. The workspace wins over global, and global over
  built-in. Those of the workspace are used only after cerne triage accept.
  validate checks all of them, accepted or not.

Difference from workflow:
  workflow is the tool that produces specifications, such as Spec Kit. pipeline
  is the sequence of stages that carries out a request.

Output:
  Status 0: success or help; 1: operational failure; 2: invalid usage.

Example:
  cerne pipeline show question
`,
	messageRuntimeHelp: `Chooses which agent runs each role.

Usage:
  cerne runtime list
  cerne runtime models [runtime]
  cerne runtime set <role> <runtime> [--model <model>]
                    [--effort <low|medium|high|xhigh|max>] [--workspace]
  cerne runtime unset <role> [--workspace]
  cerne runtime add <name> -- <command> [arguments]
  cerne runtime remove <name>
  cerne runtime <block|unblock> <runtime>
  cerne runtime --help

Scope:
  Choices are stored only on this machine, in ~/.cerne/delegation.json.
  --workspace applies to the current workspace and takes precedence. block and
  unblock always apply to the current workspace. A role without a runtime is
  performed by the chat itself.
  Without --model, Codex uses gpt-6-sol; others use their own defaults.
  Without --effort, the reasoning effort is medium, except for Antigravity
  models ending in a level, such as gemini-4-hydrogen-high. The model sets it.
  Declared commands without {effort} do not receive an effort level.

Models:
  models asks each tool for its list, which may use the network. No prompt is
  sent. Being listed does not guarantee access. Any name is accepted in --model.

Privacy:
  The task and the files an agent reads may be sent to its vendor.

Declared runtimes:
  add registers a command that receives the task and ends without interaction.
  {model}, {effort}, {repository} and {task_file} are replaced in the arguments.
  Without {task_file}, the task is sent to stdin. Cerne cannot limit what the
  command does. It is a name in PATH or an absolute path. set requires --model
  when the command uses {model}, and refuses it otherwise. set accepts --effort
  only when the command uses {effort}; without it, {effort} becomes medium.

Output:
  Status 0: success or help; 1: operational failure; 2: invalid usage.

Examples:
  cerne runtime set analyst codex
  cerne runtime set reviewer claude --model opus --effort high --workspace
`,
	messageDelegateHelp: `Runs one stage of a flow in the agent bound to its role.

Usage:
  cerne delegate read --pipeline <flow> --stage <stage> (--task <text> | --task-file <file>)
                      [--demand <id>] [--repo <name>] [--ref <path>]... [--timeout <minutes>]
  cerne delegate write --pipeline <flow> --stage <stage> --authorized <requested|accepted>
                       (--task <text> | --task-file <file>) [the same options]
  cerne delegate --help

Options:
  --authorized  Only for write: the user asked for the change (requested) or
                accepted the proposal (accepted)
  --demand   Continues a request, using the id from an earlier result
  --repo     Repository of the stage; source by default
  --ref      File or directory from knowledge or the repository; may repeat
  --timeout  From 1 to 240 minutes; 30 by default

Effects:
  With read, the agent is forbidden to change anything. With write, it may change
  files only in the repository of the stage. It is always forbidden to commit,
  push, switch branches or delegate again. How much of this is blocked depends on
  the runtime, so afterwards Cerne compares the knowledge and every registered
  repository. A violation it finds makes the stage fail and is reported, without
  being reverted. Ignored files and files outside the repositories are not checked.
  A request allows at most two writes, and no other stage runs in the workspace
  during a write.

Audit:
  ~/.cerne/audit records who ran what and the outcome, never the task or the
  answer. Without the record, the agent does not start.

Output:
  The result is JSON on stdout, including when the stage fails. Refusals use
  stderr. Status 0: completed or help; 1: refused or failed; 2: invalid usage.

Example:
  cerne delegate read --pipeline question --stage analyze --task 'Why does X happen?'
  cerne delegate write --pipeline fix --stage implement --authorized requested --task 'Fix X.'
`,
	messageContextHelp: `Shows the verified structural context of a Cerne workspace.

Usage:
  cerne context
  cerne context --json
  cerne context --help

Location:
  Finds the nearest ancestor workspace. An external source does not perform
  reverse workspace discovery.

Report:
  Reports workspace, knowledge, collections, source, and workflow without reading
  content. --json uses stable schema_version 1 for automation.

Output:
  Reports and help use stdout. Invalid usage uses stderr.
  Status 0: healthy, warnings, or help; 1: invalid context; 2: invalid usage.

Effects:
  Structural read only. Does not run Git, providers, or agents; does not access
  the network, environment, or credentials; creates no audit, cache, or instructions.

Examples:
  cerne context
  cerne context --json
`,
	messageRestoreHelp: `Restores a Cerne workspace from a knowledge repository.

Usage:
  cerne restore <knowledge-origin> [--use-declared-origins]
  cerne restore <knowledge-origin> --clone <source-origin> [--use-declared-origins]
  cerne restore <knowledge-origin> --source <local-path> [--use-declared-origins]
  cerne restore --help

Behavior:
  Knowledge is always cloned. --clone also clones source; --source links the root
  of an existing local Git working tree without copying or changing it. The name
  and portable source path are read from knowledge/cerne.json.

Declared origins:
  Without --clone or --source, uses the origins declared in the manifest with
  cerne origin set. Shows each repository's name, origin, and destination and
  asks for confirmation before cloning. Answer y or yes (s or sim) to authorize;
  any other answer cancels and rolls back the restore.
  --use-declared-origins authorizes these origins in advance, without a prompt.
  Without --clone or --source, the flag is required when the input is not a
  terminal. With --clone or --source, the given choice applies to source, and
  the flag authorizes only the other repositories. Repositories that were not
  obtained are listed at the end.

Safety:
  The destination must be absent and is never replaced. Restore uses private
  staging, validates independent repositories, and does not run workflow setup.
  Every valid attempt creates a redacted record in ~/.cerne/audit before Git runs.

Output:
  Success and help use stdout. Failures, plan, and prompt use stderr.
  Status 0: success or help; 1: operational failure, including an invalid origin
  in the manifest; 2: invalid usage or an invalid origin in the arguments.

Effects:
  Does not push, merge, perform an additional fetch, install, deploy, or run a
  provider. Authentication and redirects follow external Git configuration.

Examples:
  cerne restore git@host:org/knowledge.git
  cerne restore git@host:org/knowledge.git --clone git@host:org/source.git
  cerne restore ../knowledge.git --source ../existing-source
`,
	messageInitHelp: `Initializes a Cerne workspace with independent Git repositories.

Usage:
  cerne init <project-name>
  cerne init <project-name> --source <path>
  cerne init <project-name> --clone <origin>
  cerne init <project-name> --workflow <speckit|openspec>
  cerne init <project-name> --workflow speckit --runtime <codex|claude>
  cerne init <project-name> --source <path> --workflow <speckit|openspec>
  cerne init <project-name> --clone <origin> --workflow <speckit|openspec>

Name:
  1 to 255 ASCII characters; starts with a letter or number and continues with
  letters, numbers, dot, hyphen, or underscore. Reserved names and a trailing dot
  are rejected.

Knowledge:
  Creates README.md with collection purposes, repository boundaries, and the
  first safe commands for inspecting the workspace, using the invocation's
  effective language.

Source:
  Without a flag, creates source as an empty Git repository. --source links the
  root of a local non-bare working tree. --clone accepts local paths, file, HTTPS,
  SSH, and SCP-like origins and creates remote origin. --source and --clone are
  mutually exclusive; --workflow may be used with any mode.

Clone:
  HTTP, git://, ext::, unknown helpers, options, embedded credentials, queries,
  and fragments are refused. Clone is complete, without submodules, and uses the
  default checkout. Git-controlled prompts are disabled.

Workflow:
  Without the option, keeps knowledge/specs. Spec Kit uses specs and .specify.
  OpenSpec uses openspec/specs and openspec. --runtime codex|claude is accepted only
  with Spec Kit and creates local discovery without changing the manifest.
  Cerne uses existing local installations and does not install agents or providers.
  Use cerne skill install <agent> --global to install the global skill.

Effects:
  Always creates knowledge as an independent Git repository. The destination must
  be absent or empty and is never replaced. Clone attempts are audited before Git.
  No mode authorizes push, merge, or publication.

Output:
  Success and help use stdout. Errors use stderr.
  Status 0: success or help; 1: operational failure; 2: invalid usage or name.

Errors:
  A status 1 after clone can preserve a promoted source if final audit fails.
  Inspect the displayed correction and knowledge/runs/source-clone.json before
  removing or linking source.

Examples:
  cerne init example
  cerne init example --source ../application
  cerne init example --clone https://host/organization/application.git
  cerne init example --workflow speckit
  cerne init example --workflow speckit --runtime codex
`,
	messageWorkflowHelp: `Initializes the workflow already declared in the workspace manifest.

Usage:
  cerne workflow setup
  cerne workflow setup --runtime <codex|claude>
  cerne workflow setup --provider <speckit|openspec> [--runtime <codex|claude>]
  cerne workflow --help

Location:
  Finds the nearest ancestor workspace through knowledge/cerne.json.

Behavior:
  Runs the declared provider, or declares one with --provider. A ready
  layout is unchanged and a partial layout is refused. --runtime prepares local
  Spec Kit discovery without persisting the agent in the manifest.

Output:
  Success and help use stdout. Failures use stderr.
  Status 0: completed, already ready, or help; 1: operational failure; 2: invalid usage.

Effects:
  Records attempts in knowledge/runs. Does not install agents or switch providers,
  alter source, or authorize network, remote Git, or credentials.

Examples:
  cerne workflow setup
  cerne workflow setup --runtime claude
  cerne workflow setup --provider speckit --runtime codex
`,
	messageDoctorHelp: `Analyzes the current Cerne workspace without modifying files or repositories.

Usage:
  cerne doctor
  cerne doctor --help

Root:
  The current directory is treated as the workspace root.

Checks:
  Manifest; knowledge and source repositories; Git independence; versioning
  isolation; manifest paths; required directories; Git; permissions; manifest
  version; and, when declared, workflow provider, layout, and availability.

Manifest:
  Only format 2 is accepted. A manifest without version, or with version 1, uses
  the previous format: run cerne migrate. A valid name that differs from the root
  name is a warning.

Symbols and summaries:
  ✓ passed
  ✗ blocking error
  ! non-blocking warning

Output:
  Reports, summaries, and help use stdout. Invalid usage or pre-report failures
  use stderr. Status 0: healthy, warnings, or help; 1: blocking or operational
  failure; 2: invalid usage.

Effects:
  Read only. Does not create, repair, modify, remove, use network or remote Git,
  access credentials, or invoke AI agents.

Example:
  cerne doctor
`,
	messageStatusHelp: `Shows the current state of a Cerne workspace without modifying files.

Usage:
  cerne status
  cerne status --help

Location:
  Finds the nearest ancestor workspace identified by knowledge/cerne.json.

Report:
  Shows project, absolute workspace path, and each repository's path, branch,
  commit, state, and modified, staged, and untracked counts.

Next command:
  The report ends with the suggested next command, without running it:
  cerne workflow setup when the declared workflow is not prepared yet;
  cerne context --json otherwise.

Output:
  Report and help use stdout. Invalid usage and failures use stderr.
  Status 0: report or help; 1: operational failure; 2: invalid usage.

Effects:
  Read only. Does not stage, commit, checkout, reset, fetch, pull, access remotes,
  credentials, or AI agents.

Example:
  cerne status
`,
	messageMigrateHelp: `Converts the current workspace manifest to format 2.

Usage:
  cerne migrate
  cerne migrate --help

Format 2:
  Every code repository lives in repositories. The former source field becomes
  the entry named source, marked with "primary": true.

Behavior:
  Finds the nearest ancestor workspace through knowledge/cerne.json. Preserves
  paths, order, and unknown fields. Code repositories do not need to exist on
  disk. A manifest that is already converted is not changed.

Effects:
  Changes only knowledge/cerne.json, atomically. Does not use Git or the network
  and creates no commit. Review and commit it in the knowledge repository.

Compatibility:
  Cerne versions up to 0.15.1 cannot read format 2.

Output:
  Success and help use stdout. Invalid usage and failures use stderr.
  Status 0: converted, unchanged, or help; 1: operational failure;
  2: invalid usage.

Example:
  cerne migrate
`,
	messageOriginHelp: `Declares or removes a repository's Git origin in the manifest.

Usage:
  cerne origin set <name>
  cerne origin unset <name>
  cerne origin --help

Name:
  source, for the primary repository, or the name of an additional repository
  listed by cerne status.

Origin:
  set reads the URL of the origin remote from the repository's local Git
  configuration and stores it in knowledge/cerne.json for cerne restore. Accepts
  https and ssh without credentials, query, or fragment. Local paths are refused.

Privacy:
  The origin is visible to anyone with access to the knowledge repository and,
  once committed, stays in its Git history even after unset. The command output
  never shows the URL.

Effects:
  Changes only knowledge/cerne.json. Does not access the network, change the
  repository, or create a commit.

Output:
  Success and help use stdout. Invalid usage and failures use stderr.
  Status 0: updated, unchanged, or help; 1: operational failure;
  2: invalid usage.

Examples:
  cerne origin set source
  cerne origin unset frontend
`,
	messageUnlinkHelp: `Removes an additional repository from the current Cerne workspace.

Usage:
  cerne unlink <name>
  cerne unlink --help

Name:
  The name of a registered additional repository, as listed by cerne status,
  cerne doctor and cerne context. source and knowledge are not accepted: they
  are workspace-owned repositories.

Effects:
  Changes only knowledge/cerne.json. Does not delete, move or modify the
  repository on disk, and does not access remotes. Also works on a broken link,
  which is how a registration whose directory is gone is cleaned up.

Output:
  Success and help use stdout. Invalid usage and failures use stderr.
  Status 0: removed or help; 1: operational failure; 2: invalid usage.

Example:
  cerne unlink frontend
`,
	messageLinkHelp: `Links an existing local Git repository as the current Cerne workspace source.

Usage:
  cerne link <path>
  cerne link <path> --replace
  cerne link <path> --as <name>
  cerne link <path> --as <name> --replace
  cerne link --help

Path:
  May be relative or absolute and must identify the root of a local Git working
  tree. Valid worktrees are accepted as long as they share no Git history with
  another workspace repository; bare repositories are not.

Additional repositories:
  With --as <name>, the repository is registered as an additional workspace
  repository alongside the source; it does not replace the source. The name is
  unique in the workspace, cannot be source or knowledge, and is used by status,
  doctor, context and cerne unlink.

Replacement:
  Replacing an existing source requires --replace. Cerne changes only
  knowledge/cerne.json and does not alter either repository. Switching to another
  repository removes the declared origin of the previous one.

Output:
  Success and help use stdout. Invalid usage and failures use stderr.
  Status 0: updated, unchanged, or help; 1: operational failure; 2: invalid usage.

Effects:
  Reads local workspace and Git metadata. Does not copy, move, delete, checkout,
  reset, add, commit, clean, fetch, pull, push, access remotes or credentials.

Examples:
  cerne link ../existing-application --replace
  cerne link ../app-frontend --as frontend
`,
	messageGlobalHelp: `Cerne manages workspaces with independent Git repositories for knowledge and source code.

Usage:
  cerne [--lang <en|pt-BR>] <command> [arguments]
  cerne --help
  cerne --version

Getting started:
  setup       Guides workspace and chat setup
  status      Shows the local repository state
  doctor      Validates workspace structure and safety

Workspace and repositories:
  init        Creates a Cerne workspace
  restore     Restores an existing Cerne workspace
  link        Links a local Git repository as source
  unlink      Removes an additional repository from the workspace
  origin      Declares or removes a repository's Git origin
  migrate     Converts the manifest to the current format
  workflow    Initializes the workflow declared by the workspace

Chat and agents:
  triage      Triages chat messages and delegates their flow
  skill       Installs Cerne skills in the workspace or for the user
  pipeline    Shows the flows and roles used by triage
  runtime     Chooses which agent runs each role

Used by agents and automation:
  context     Shows the workspace structural context
  git         Coordinates safe Git inspection
  delegate    Runs one stage of a flow in another agent

Preferences:
  config      Manages user preferences
  completion  Generates a shell completion script (bash, zsh)
  uninstall   Removes Cerne from this computer

Options:
  --lang       Uses en or pt-BR for this invocation only
  --help       Shows this help
  --version    Shows the Cerne version

Language:
  CERNE_LANG temporarily selects the language. Precedence is --lang, CERNE_LANG,
  saved preference, then en. Use "cerne config --help" to persist the choice.

Use "cerne <command> --help" for command details.
`,
	messageConfigHelp: `Manages Cerne user preferences.

Usage:
  cerne config set language <en|pt-BR>
  cerne config get language
  cerne config unset language
  cerne config --help

Storage:
  The preference is saved in ~/.cerne/config.json for the current user. The
  command refuses symlinks and replaces the file atomically.

Precedence:
  --lang, CERNE_LANG, saved preference, then en.
`,
	messageInvalidLanguage:                                    "error: invalid language: %q\ncorrection: use en or pt-BR\n",
	messageInvalidGlobalOption:                                "error: invalid global option\nusage: cerne [--lang <en|pt-BR>] <command> [arguments]\n",
	messageConfigUsage:                                        "error: invalid argument\nusage: cerne config <set language <en|pt-BR>|get language|unset language>\n",
	messageConfigSet:                                          "Saved language: %s\n",
	messageConfigGet:                                          "Saved language: %s\n",
	messageConfigGetUnset:                                     "Language is not set. Current default: en\n",
	messageConfigUnset:                                        "Language preference removed.\n",
	messageConfigUnsafe:                                       "error: unsafe user configuration\ncorrection: remove symlinks from ~/.cerne or ~/.cerne/config.json and try again\n",
	messageConfigRead:                                         "error: could not read the user configuration\ncorrection: check the permissions of ~/.cerne/config.json\n",
	messageConfigInvalid:                                      "error: invalid language configuration\ncorrection: use cerne --lang en config set language <en|pt-BR> to repair it\n",
	messageConfigWrite:                                        "error: could not update the user configuration\ncorrection: check the permissions of ~/.cerne and try again\n",
	messageHomeUnavailable:                                    "error: could not locate the home directory\ncorrection: configure an accessible home directory\n",
	"skill.usage":                                             "error: invalid argument\nusage: cerne skill install <codex|claude|antigravity> [cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish|ponytail] [--global]\n",
	"skill.workspace-required":                                "error: no workspace found\ncorrection: enter a Cerne workspace or use --global to install for all projects\n",
	"skill.machine":                                           "Using machine skill: %s\n",
	"skill.failure.machine-outdated-managed":                  "error: the machine skill is outdated\ncorrection: run cerne skill install %s %s --global\n",
	"skill.failure.machine-outdated":                          "error: the machine skill is outdated\ncorrection: update or move the machine copy before installing in this workspace\n",
	"skill.failure.machine-conflict":                          "error: unrecognized machine skill conflicts with the workspace installation\ncorrection: move the machine copy before installing in this workspace\n",
	"skill.installed":                                         "Installed skill: %s\n",
	"skill.already":                                           "Skill already installed: %s\n",
	"skill.upgraded":                                          "Upgraded skill: %s\n",
	"skill.result":                                            "Agent: %s\nVersion: %s\nDestination: %s\n",
	"skill.available":                                         "Skill already available: %s\n",
	"skill.available.note":                                    "Not installed by Cerne: this copy is used as is, and Cerne does not verify or update it\n",
	"skill.failure.existing-outdated":                         "error: the existing copy has version %s, older than %s: %s\ncorrection: update it with the tool that installed it, or move it so Cerne can install its own\n",
	"skill.third-party.source":                                "Third-party origin: %s (%s)\n",
	"skill.third-party.skipped":                               "warning: %s was not installed: %sretry: cerne skill install %s %s\n",
	"skill.failure.git-missing":                               "error: Git was not found in PATH\ncorrection: install Git and run the command again\n",
	"skill.failure.origin-unavailable":                        "error: could not download the skill from its origin\ncorrection: check the connection and run the command again\n",
	"skill.failure.integrity-mismatch":                        "error: the downloaded content differs from the content pinned by Cerne\ncorrection: update Cerne and try again\n",
	"skill.failure.default":                                   "error: could not install the skill\ncorrection: check permissions and try again\n",
	"skill.failure.home-unavailable":                          "error: could not locate the home directory\ncorrection: configure an accessible home directory\n",
	"skill.failure.destination-invalid":                       "error: invalid agent destination\ncorrection: configure an accessible home directory\n",
	"skill.failure.audit-start-failed":                        "error: could not record the installation attempt\ncorrection: check the safety and permissions of ~/.cerne/audit\n",
	"skill.failure.install-failed":                            "error: could not install the skill\ncorrection: check permissions and try again\n",
	"skill.failure.audit-finalization-failed":                 "error: could not finalize the installation audit\ncorrection: inspect ~/.cerne/audit before trying again\n",
	"skill.failure.package-unavailable":                       "error: the embedded official cerne-skills package is unavailable\ncorrection: check the temporary directory and reinstall Cerne\n",
	"skill.failure.manifest-invalid":                          "error: invalid cerne-skills package manifest\ncorrection: reinstall Cerne\n",
	"skill.failure.manifest-incompatible":                     "error: incompatible cerne-skills package\ncorrection: update or reinstall Cerne\n",
	"skill.failure.adapter-missing":                           "error: the agent adapter is missing from cerne-skills\ncorrection: update or reinstall Cerne\n",
	"skill.failure.skill-missing":                             "error: the skill is missing from cerne-skills\ncorrection: use a supported official skill or update Cerne\n",
	"skill.failure.unsafe-package":                            "error: cerne-skills contains unsafe content\ncorrection: reinstall Cerne\n",
	"skill.failure.destination-inaccessible":                  "error: the agent destination is inaccessible\ncorrection: check permissions in the agent profile\n",
	"skill.failure.unknown-destination":                       "error: the existing destination is not managed by Cerne\ncorrection: move the existing content before installing or upgrading\n",
	"skill.failure.promotion-failed":                          "error: could not promote the installation\ncorrection: check permissions in the agent profile\n",
	"context.usage":                                           "error: invalid argument\nusage: cerne context [--json]\n",
	"context.workspace":                                       "Workspace: %s\n",
	"context.status":                                          "Status: %s\n",
	"context.root":                                            "Root: %s\n",
	"context.knowledge":                                       "\nKnowledge: %s\n",
	"context.source":                                          "\nSource: %s\n",
	"context.location":                                        "Location: %s\n",
	"context.workflow.not-declared":                           "Workflow: not declared\n",
	"context.workflow":                                        "Workflow: %s (%s)\n",
	"context.problem":                                         "%s %s: %s\n",
	"context.correction":                                      "  Correction: %s\n",
	"context.label.product":                                   "Product",
	"context.label.specs":                                     "Specs",
	"context.label.decisions":                                 "Decisions",
	"context.label.policies":                                  "Policies",
	"context.label.location":                                  "Location",
	"context.workflow.unset":                                  "not declared",
	"context.location.inside":                                 "inside the workspace",
	"context.location.outside":                                "outside the workspace",
	"context.status.healthy":                                  "healthy",
	"context.status.warning":                                  "warning",
	"context.status.invalid":                                  "invalid",
	"context.workflow.pending":                                "pending",
	"context.workflow.ready":                                  "ready",
	"context.workflow.invalid":                                "invalid",
	"context.workflow.unknown-provider":                       "unknown provider",
	"context.component.workspace":                             "Workspace",
	"context.component.manifest":                              "Manifest",
	"context.component.knowledge":                             "Knowledge",
	"context.component.source":                                "Source",
	"context.component.workflow":                              "Workflow",
	"context.problem.workspace-not-found.detail":              "not found",
	"context.problem.workspace-not-found.correction":          "create a workspace with cerne init <project-name> or restore one with cerne restore <knowledge-origin> --clone <source-origin>",
	"context.problem.manifest-invalid.detail":                 "missing or invalid",
	"context.problem.manifest-invalid.correction":             "repair or restore knowledge/cerne.json",
	"context.problem.manifest-outdated.detail":                "previous format",
	"context.problem.manifest-outdated.correction":            "run cerne migrate to convert knowledge/cerne.json",
	"context.problem.manifest-version-unsupported.detail":     "unsupported version",
	"context.problem.manifest-version-unsupported.correction": "use a compatible Cerne version",
	"context.problem.knowledge-invalid.detail":                "missing or unsafe",
	"context.problem.knowledge-invalid.correction":            "restore the knowledge directory",
	"context.problem.source-invalid.detail":                   "missing or unsafe",
	"context.problem.source-invalid.correction":               "correct the source path in the manifest",
	"context.problem.required-directory-invalid.detail":       "required directory missing or invalid",
	"context.problem.required-directory-invalid.correction":   "restore the directory identified by the component",
	"context.problem.workflow-pending.detail":                 "pending",
	"context.problem.workflow-pending.correction":             "run cerne workflow setup when the provider is available",
	"context.problem.workflow-invalid.detail":                 "invalid or partial layout",
	"context.problem.workflow-invalid.correction":             "repair the layout before continuing",
	"context.problem.workflow-unknown-provider.detail":        "unsupported provider",
	"context.problem.workflow-unknown-provider.correction":    "use speckit or openspec in the manifest",
	messageGitHelp:                                            gitHelp,
	messageCompletionHelp: `Generates a shell completion script for cerne-cli.

Usage:
  cerne completion <bash|zsh>
  cerne completion --help

Supported shells: bash, zsh

Load it for the current session:
  eval "$(cerne completion bash)"
  eval "$(cerne completion zsh)"

Persist it across sessions by appending the same output to your shell's
startup file (~/.bashrc for bash, ~/.zshrc for zsh), then restart the shell.
Cerne never writes to that file itself.

Output:
  The script uses stdout; --help uses stdout. Status 0: printed or help;
  2: invalid or unsupported shell.

Effects:
  Read-only. Does not require an initialized workspace and does not read or
  write any file.
`,
	"git.usage":                                         "error: invalid argument\nusage: cerne git inspect --runtime <codex|claude|antigravity> --task <task-id> --json\n",
	"git.inspect.usage":                                 "error: invalid argument\nusage: cerne git inspect --runtime <codex|claude|antigravity> --task <task-id> --json\n",
	"git.inspect.agent-deprecated":                      "warning: --agent is deprecated; use --runtime %s instead\n",
	"git.failure":                                       "error: could not inspect workspace Git\ncorrection: check the workspace and try again\n",
	"command.missing":                                   "error: provide a command\nusage: cerne <setup|init|restore|doctor|status|link|unlink|origin|migrate|workflow|context|skill|git|triage|pipeline|runtime|delegate|config|completion|uninstall>\n",
	"command.unknown":                                   "error: unknown command\nusage: cerne <setup|init|restore|doctor|status|link|unlink|origin|migrate|workflow|context|skill|git|triage|pipeline|runtime|delegate|config|completion|uninstall>\n",
	"completion.desc.uninstall":                         "Removes Cerne from this computer",
	"completion.desc.setup":                             "Guides workspace and chat setup",
	"completion.desc.setup.plain":                       "Uses numbered choices",
	"common.cwd":                                        "error: could not get the current directory\ncorrection: run the command in an accessible directory\n",
	"common.git":                                        "error: Git is unavailable\ncorrection: install Git and make it available in PATH\n",
	"common.home":                                       "error: could not locate the home directory\ncorrection: configure an accessible home directory\n",
	"restore.usage":                                     "usage: cerne restore <knowledge-origin> [--source <path> | --clone <source-origin>] [--use-declared-origins]\n",
	"restore.authorization-required":                    "error: the input is not a terminal and the restore was not authorized\ncorrection: provide --use-declared-origins to use the manifest origins, or --clone or --source\n",
	"restore.plan":                                      "Repositories declared in %s:\n",
	"restore.confirm":                                   "Clone these repositories? [y/N] ",
	"restore.repository.cloned":                         "Cloned repository: %s (%s)\n",
	"restore.repository.missing":                        "Repository not obtained: %s (%s)\n  Correction: obtain the repository and run cerne link <path> --as %s --replace\n",
	"migrate.usage":                                     "error: invalid argument\nusage: cerne migrate\n",
	"migrate.converted":                                 "Manifest converted to format 2.\nReview and commit cerne.json in the knowledge repository.\n",
	"origin.usage":                                      "error: invalid argument\nusage: cerne origin <set|unset> <name>\n",
	"origin.set":                                        "Declared origin: %s\nWarning: the origin is visible to anyone with access to knowledge and stays in its Git history once committed.\n",
	"origin.unset":                                      "Removed origin: %s\nWarning: the knowledge Git history is not rewritten.\n",
	"manifest.failure.default":                          "error: could not update the manifest\ncorrection: check the workspace and try again\n",
	"link.origin-removed":                               "Declared origin of the previous repository removed.\n",
	"completion.desc.origin":                            "Declares or removes a repository's Git origin",
	"completion.desc.origin.set":                        "Declares the origin from the origin remote",
	"completion.desc.origin.unset":                      "Removes the declared origin",
	"completion.desc.origin.source":                     "Main repository",
	"completion.desc.migrate":                           "Converts the manifest to the current format",
	"restore.invalid-argument":                          "error: invalid argument\n",
	"restore.invalid-knowledge-origin":                  "error: invalid knowledge origin\n",
	"restore.invalid-source-origin":                     "error: invalid source clone origin\n",
	"restore.failure.default":                           "error: could not restore the workspace\ncorrection: inspect the audit and try again\n",
	"restore.result":                                    "Restored workspace %q.\nKnowledge: %s\n",
	"restore.source.cloned":                             "Cloned source: %s\n",
	"restore.source.linked":                             "Linked source: %s\n",
	"restore.manifest.changed":                          "Manifest: source reference updated.\n",
	"init.usage":                                        "usage: cerne init <project-name> [--source <path> | --clone <origin>] [--workflow <speckit|openspec> [--runtime <codex|claude>]]\n",
	"init.agent-deprecated":                             "warning: --agent is deprecated; use --runtime %s instead\n",
	"init.invalid-argument":                             "error: invalid argument\n",
	"init.invalid-name":                                 "error: invalid project name; use 1 to 255 ASCII characters, start with a letter or number, and avoid reserved names\n",
	"init.invalid-workflow":                             "error: invalid workflow: use speckit or openspec\n",
	"init.invalid-clone-origin":                         "error: invalid clone origin\n",
	"init.destination-unsafe":                           "error: unsafe destination\ncorrection: choose an absent or empty destination\n",
	"init.failure.default":                              "error: could not create the workspace\ncorrection: check permissions and try again\n",
	"init.workflow.failure":                             "error: could not initialize workflow %s: %s\n",
	"init.workflow.correction":                          "correction: repair or update %s and run %q inside %s\n",
	"init.result":                                       "Created workspace %q.\nKnowledge: %s\nSource: %s\n",
	"init.result.knowledge":                             "Created workspace %q.\nKnowledge: %s\n",
	"init.source.linked":                                "Linked source: %s\n",
	"init.source.cloned":                                "Cloned source: %s\n",
	"init.workflow.result":                              "Workflow: %s\nSetup: %s\n",
	"init.result.workflow":                              "Created workspace %q.\nKnowledge: %s\nSource: %s\nWorkflow: %s\nSetup: %s\n",
	"workflow.state.configured":                         "completed",
	"workflow.state.pending":                            "pending",
	"agent.discovery":                                   "Agent: %s\nDiscovery: ready\n",
	"workflow.pending.warning":                          "warning: executable %q was not found; workflow %s was not initialized\n",
	"workflow.pending.correction":                       "correction: install %s and run %q inside the workspace\n",
	"workflow.switch-unsupported":                       "error: workflow %q is already declared\ncorrection: switching providers is not supported\n",
	"workflow.provider-missing":                         "error: executable %q was not found\ncorrection: install it and repeat cerne workflow setup --provider %s\n",
	"workflow.manifest-changed":                         "error: manifest changed during workflow setup\ncorrection: keep the edit and review the workflow folder created in %s\n",
	"workflow.usage":                                    "error: invalid argument\nusage: cerne workflow setup [--runtime <codex|claude>] | cerne workflow setup --provider <speckit|openspec> [--runtime <codex|claude>]\n",
	"workflow.agent-deprecated":                         "warning: --agent is deprecated; use --runtime %s instead\n",
	"workflow.failure.default":                          "error: could not initialize the workflow\ncorrection: inspect the workspace and try again\n",
	"workflow.executor.missing":                         "error: executable %q was not found\ncorrection: install %s and run the command again\n",
	"workflow.result":                                   "Workflow: %s\nKnowledge: %s\n",
	"workflow.unchanged":                                "No changes required.\n",
	"workflow.completed":                                "Setup completed.\n",
	"doctor.usage":                                      "error: invalid argument\nusage: cerne doctor\n",
	"diagnosis.line":                                    "%s %s: %s",
	"diagnosis.correction":                              "; correction: %s",
	"diagnosis.invalid":                                 "Invalid workspace\n",
	"diagnosis.warning":                                 "Workspace has warnings\n",
	"diagnosis.healthy":                                 "Healthy workspace\n",
	"status.usage":                                      "error: invalid argument\nusage: cerne status\n",
	"status.failure.default":                            "error: could not inspect the workspace\ncorrection: inspect the workspace and try again\n",
	"status.project":                                    "Project: %s\n",
	"status.workspace":                                  "Workspace: %s\n\n",
	"status.path":                                       "  Path: %s\n",
	"status.branch":                                     "  Branch: %s\n",
	"status.commit":                                     "  Commit: %s\n",
	"status.state":                                      "  State: %s\n",
	"status.modified":                                   "  Modified: %d\n",
	"status.staged":                                     "  Staged: %d\n",
	"status.untracked":                                  "  Untracked: %d\n",
	"status.next":                                       "Next command: %s\n",
	"status.repository.knowledge":                       "Knowledge",
	"status.repository.source":                          "Source",
	"status.label.path":                                 "Path",
	"status.label.branch":                               "Branch",
	"status.label.commit":                               "Commit",
	"status.label.state":                                "State",
	"status.label.modified":                             "Modified",
	"status.label.staged":                               "Staged",
	"status.label.untracked":                            "Untracked",
	"status.state.invalid":                              "invalid link",
	"status.state.clean":                                "clean",
	"status.state.pending":                              "pending changes",
	"status.branch.detached-head":                       "detached HEAD",
	"status.commit.no-commits":                          "no commits",
	"unlink.usage":                                      "error: invalid argument\nusage: cerne unlink <name>\n",
	"unlink.failure.default":                            "error: could not unlink the repository\ncorrection: check the workspace and try again\n",
	"unlink.removed":                                    "Repository removed: %s (%s)\n",
	"link.usage":                                        "error: invalid argument\nusage: cerne link <path> [--as <name>] [--replace]\n",
	"completion.usage":                                  "error: invalid shell\nusage: cerne completion <bash|zsh>\n",
	"completion.desc.init":                              "Creates a Cerne workspace",
	"completion.desc.restore":                           "Restores an existing Cerne workspace",
	"completion.desc.doctor":                            "Validates workspace structure and safety",
	"completion.desc.status":                            "Shows the local repository state",
	"completion.desc.unlink":                            "Removes an additional repository from the workspace",
	"completion.desc.link":                              "Links a local Git repository as source",
	"completion.desc.workflow":                          "Initializes the workflow declared by the workspace",
	"completion.desc.context":                           "Shows the workspace structural context",
	"completion.desc.skill":                             "Installs Cerne skills in an agent profile",
	"completion.desc.git":                               "Coordinates safe Git inspection",
	"completion.desc.config":                            "Manages user preferences",
	"completion.desc.completion":                        "Generates a shell completion script (bash, zsh)",
	"completion.desc.config.set":                        "Saves the language preference",
	"completion.desc.config.get":                        "Shows the saved language preference",
	"completion.desc.config.unset":                      "Removes the saved language preference",
	"completion.desc.skill.install":                     "Installs a skill for an agent runtime",
	"completion.desc.workflow.setup":                    "Runs the declared workflow setup",
	"completion.desc.git.inspect":                       "Reports sanitized Git state for an agent task",
	"completion.desc.config.language":                   "The only key config manages",
	"completion.desc.agent.codex":                       "Codex agent runtime",
	"completion.desc.agent.claude":                      "Claude agent runtime",
	"completion.desc.agent.antigravity":                 "Antigravity agent runtime",
	"completion.desc.skillname.cerne-context":           "Structural workspace context skill",
	"completion.desc.skillname.cerne-product-discovery": "Product and feature idea evaluation skill",
	"completion.desc.skillname.repo-polish":             "Third-party GitHub repository presentation review skill",
	"completion.desc.skillname.ponytail":                "Third-party skill for concise code in all projects",
	"completion.desc.skillname.cerne-git-workflow":      "Safe Git inspection skill",
	"completion.desc.triage":                            "Triages chat messages and delegates their flow",
	"completion.desc.triage.install":                    "Adds the triage hook to a chat",
	"completion.desc.triage.uninstall":                  "Removes what install added to a chat",
	"completion.desc.triage.on":                         "Turns triage on in this workspace",
	"completion.desc.triage.off":                        "Turns triage off in this workspace",
	"completion.desc.triage.accept":                     "Accepts the flows and roles of this workspace",
	"completion.desc.triage.status":                     "Shows the state of triage",
	"completion.desc.pipeline":                          "Shows the flows and roles used by triage",
	"completion.desc.pipeline.list":                     "Lists flows and roles",
	"completion.desc.pipeline.show":                     "Shows the stages of a flow",
	"completion.desc.pipeline.role":                     "Shows the instructions of a role",
	"completion.desc.pipeline.validate":                 "Checks your own flows and roles",
	"completion.desc.runtime":                           "Chooses which agent runs each role",
	"completion.desc.runtime.list":                      "Lists runtimes and who performs each role",
	"completion.desc.runtime.models":                    "Lists models reported by each tool",
	"completion.desc.runtime.set":                       "Chooses the runtime of a role",
	"completion.desc.runtime.unset":                     "Removes the choice for a role",
	"completion.desc.runtime.add":                       "Declares a runtime",
	"completion.desc.runtime.remove":                    "Removes a declared runtime",
	"completion.desc.runtime.block":                     "Blocks a runtime in this workspace",
	"completion.desc.runtime.unblock":                   "Allows a runtime in this workspace",
	"completion.desc.delegate":                          "Runs one stage of a flow in another agent",
	"completion.desc.delegate.read":                     "Runs a stage that only reads",
	"completion.desc.delegate.write":                    "Runs a stage that changes files",
	"completion.desc.flow.question":                     "Investigates the project to answer",
	"completion.desc.flow.fix":                          "Corrects something that does not work",
	"completion.desc.flow.improvement":                  "Changes or adds to something that works",
	"completion.desc.flow.idea":                         "Evaluates a vague idea",
	"completion.desc.role.advisor":                      "Evaluates an idea critically",
	"completion.desc.role.analyst":                      "Investigates and reports the evidence",
	"completion.desc.role.implementer":                  "Implements and verifies a change",
	"completion.desc.role.reviewer":                     "Reviews a change and reports problems",
	"link.failure.default":                              "error: could not link source\ncorrection: inspect the workspace and try again\n",
	"repository.current":                                "Repository %s: %s\n",
	"repository.previous":                               "Previous path: %s\n",
	"repository.new":                                    "Repository %s: %s\n",
	"link.project":                                      "Project: %s\n",
	"link.current":                                      "Current source: %s\n",
	"link.unchanged":                                    "No changes required.\n",
	"link.previous":                                     "Previous source: %s\n",
	"link.new":                                          "New source: %s\n",
	"link.updated":                                      "Manifest updated.\n",
	"failure.cause":                                     "error: %s\n",
	"failure.cause.path":                                "error: %s: %s\n",
	"failure.correction":                                "correction: %s\n",
	"failure.operational":                               "operational failure",
	"failure.check-and-retry":                           "inspect the workspace and try again",
	"delegation.failure":                                "error: %s: %s\n",
	"delegation.failure.detail":                         "detail: %s\n",
	"delegation.failure.path":                           "path: %s\n",
	"delegation.failure.default":                        "error: could not complete the operation\ncorrection: run cerne triage status and try again\n",
	"delegation.reason.syntax":                          "unreadable content",
	"delegation.reason.missing-field":                   "missing field",
	"delegation.reason.unknown-field":                   "unknown field",
	"delegation.reason.unsupported-field":               "field not supported in this version",
	"delegation.reason.invalid-value":                   "invalid value",
	"delegation.reason.unknown-agent":                   "unknown role",
	"delegation.reason.unknown-pipeline":                "unknown flow",
	"delegation.reason.unsafe-file":                     "the file or directory is a symbolic link, is not a regular file or directory, or could not be read",
	"delegation.origin.builtin":                         "built-in",
	"delegation.origin.global":                          "global",
	"delegation.origin.workspace":                       "workspace",
	"delegation.invalid":                                "invalid",
	"delegation.pending":                                "warning: this workspace has its own flows or roles that are not accepted on this machine and are being ignored; run cerne triage accept to list and accept them\n",
	"delegation.executor.chat":                          "this chat",
	"delegation.executor.blocked":                       "this chat; %s is blocked in this workspace",
	"runtime.usage":                                     "error: invalid argument\nusage: cerne runtime <list|models|set|unset|add|remove|block|unblock>; see cerne runtime --help\n",
	"runtime.models.blocked":                            "  %s is blocked in this workspace\n",
	"runtime.models.unsupported":                        "  %s does not list models; any name is still accepted in --model\n",
	"runtime.models.unavailable":                        "  %s is not installed\n",
	"runtime.models.timeout":                            "  %s took too long to list models; open it to check that it is signed in and online\n",
	"runtime.models.interrupted":                        "  %s model query was interrupted\n",
	"runtime.models.failed":                             "  %s could not list models; open it to check that it is signed in and online\n",
	"runtime.models.default":                            "default",
	"runtime.models.error":                              "error: %s\n",
	"runtime.models.note":                               "Being listed does not guarantee access. Any name is accepted in --model.\n",
	"runtime.set":                                       "Role %s will be performed by %s.\n",
	"runtime.unset":                                     "Removed the choice for role %s.\n",
	"runtime.add":                                       "Declared runtime: %s\n",
	"runtime.remove":                                    "Removed runtime: %s\n",
	"runtime.block":                                     "Runtime blocked in this workspace: %s\n",
	"runtime.unblock":                                   "Runtime allowed in this workspace: %s\n",
	"runtime.sends-content":                             "Notice: the task and the files it reads may be sent to the vendor of %s.\n",
	"runtime.not-available":                             "warning: %s cannot be run yet; install it or use a runtime listed as available\n",
	"runtime.limits.unknown":                            "Notice: Cerne cannot limit what %s reads or writes; it only checks the repositories afterwards.\n",
	"runtime.limit.reads-not-contained":                 "Notice: %s can read files outside the repository and the references.\n",
	"runtime.limit.shell-writes-not-contained":          "Notice: when %s can run commands, they can write outside the repository.\n",
	"runtime.list.runtimes":                             "Runtimes:\n",
	"runtime.list.agents":                               "Roles:\n",
	"runtime.state.available":                           "available",
	"runtime.state.unavailable":                         "unavailable",
	"runtime.state.blocked":                             "blocked in this workspace",
	"pipeline.usage":                                    "error: invalid argument\nusage: cerne pipeline <list|show <flow>|role <role>|validate>\n",
	"definition.flow.fix":                               "Correct something that fails or behaves incorrectly.",
	"definition.flow.idea":                              "Assess a vague idea or whether it is worth doing.",
	"definition.flow.improvement":                       "Make a defined change or addition to working behavior.",
	"definition.flow.question":                          "Investigate how or why the project behaves.",
	"definition.role.advisor":                           "Evaluates an idea critically before anyone builds it.",
	"definition.role.analyst":                           "Investigates a question or problem and reports the evidence.",
	"definition.role.implementer":                       "Implements a defined change in one repository and verifies it.",
	"definition.role.reviewer":                          "Reviews a change against its goal and reports real problems.",
	"doctor.title":                                      "Workspace check",
	"pipeline.list.title":                               "Flows and roles",
	"runtime.list.title":                                "Agents and roles",
	"triage.status.title":                               "Triage",
	"pipeline.list.pipelines":                           "Flows:\n",
	"pipeline.list.agents":                              "Roles:\n",
	"pipeline.list.invalid":                             "\nThere are invalid definitions; run cerne pipeline validate to see the causes.\n",
	"pipeline.title":                                    "Flow: %s (%s)\n%s\n\n",
	"pipeline.stage":                                    "%d. %s: %s, %s, %s\n   %s\n",
	"pipeline.access.read":                              "reads only",
	"pipeline.access.write":                             "writes",
	"pipeline.next":                                     "\nMay propose next: %s\n",
	"pipeline.knowledge.heading":                        "Knowledge documents (pass with --ref those that apply):\n",
	"pipeline.knowledge.omitted":                        "  %d omitted; see %s.\n",
	"pipeline.role":                                     "Role: %s (%s)\n%s\n\n",
	"pipeline.validate.valid":                           "Valid definitions. Roles: %d; flows: %d.\n",
	"pipeline.validate.none":                            "No definitions of your own to check; only the built-in ones are in use.\n",
	"delegate.usage":                                    "error: invalid argument\nusage: cerne delegate <read|write> --pipeline <flow> --stage <stage> [--authorized <requested|accepted>, required for write] (--task <text> | --task-file <file>); see cerne delegate --help\n",
	"triage.usage":                                      "error: invalid argument\nusage: cerne triage <install|uninstall> <claude|codex> or cerne triage <on|off|accept|status>\n",
	"triage.install.files":                              "Changing the configuration of %s:\n",
	"triage.install.changes":                            "Adds a hook for each message, allows cerne delegate read, and asks before cerne delegate write.\n",
	"triage.install.done":                               "Triage installed in %s.\n",
	"triage.install.unchanged":                          "Triage is already installed in %s.\n",
	"triage.install.codex-approval":                     "Codex ignores new hooks until you approve them: open Codex, run /hooks and approve the Cerne hook.\n",
	"triage.install.next":                               "Open a new chat and choose who performs each role with cerne runtime set.\n",
	"triage.uninstall.done":                             "Triage removed from %s.\n",
	"triage.uninstall.absent":                           "Triage is not installed in %s.\n",
	"triage.on":                                         "Triage on in %s\n",
	"triage.off":                                        "Triage off in %s\n",
	"triage.accept.none":                                "This workspace has no flows or roles of its own; nothing was accepted.\n",
	"triage.accept.invalid":                             "Invalid, unusable until fixed; run cerne pipeline validate to see the causes:\n",
	"triage.accept.done":                                "\nAccepted on this machine. Later changes to these files also take effect, because acceptance is per workspace.\n",
	"triage.accept.unchanged":                           "\nThis workspace was already accepted on this machine; nothing changed.\n",
	"triage.status.chats":                               "Chats:\n",
	"triage.status.no-workspace":                        "Workspace: none here; triage does not act\n",
	"triage.status.on":                                  "Workspace: %s, triage on\n",
	"triage.status.off":                                 "Workspace: %s, triage off\n",
	"triage.definitions.accepted":                       "Own flows and roles: accepted on this machine\n",
	"triage.definitions.pending":                        "Own flows and roles: not accepted; run cerne triage accept\n",
	"triage.definitions.none":                           "Own flows and roles: none\n",
	"triage.state.absent":                               "not installed",
	"triage.state.modified":                             "configuration changed after installation; run cerne triage install %s",
	"triage.state.seen":                                 "installed; last acted at %s",
	"triage.state.waiting":                              "installed; has not acted yet",
	"triage.state.waiting-approval":                     "installed; has not acted yet, approve the hook with /hooks in Codex",
}
