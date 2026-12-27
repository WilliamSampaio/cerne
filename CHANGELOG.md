# Changelog

All notable changes to Cerne are documented in this file. This project follows
[Semantic Versioning](https://semver.org/).

## Unreleased

### Added

- Experimental `cerne agent`: ChatGPT login, model selection, interactive and one-task conversations,
  confined file and shell tools, session resume, workspace context, and structured JSON results.
- `cerne agent` roles and subagents: Markdown roles from `.cerne/roles`, `~/.cerne/agent/roles` or the
  built-in `assistant`, `explorer` and `reviewer`; `cerne agent roles`; `--role`; a `delegate` tool with
  parallel subagents limited by depth, concurrency, steps and time; per-agent access and approvals; skills
  loaded on demand.
- `cerne agent` models per role: `/agents`, or `cerne agent models --set SLUG --role NAME [--effort LEVEL]`, gives each
  role its model and effort; `--model` with `--effort` serves one session. Cerne recommends and the person chooses: a
  role without a model is asked for in the conversation, and stops a script with `agent-role-without-model` (exit 2).
  `/agents` can also take a role's model away, and ask a model of your choice for a recommendation, which you accept in full, in part or not at all.
- `cerne agent` connects from the conversation with `/connect`: ChatGPT, NVIDIA, Anthropic or another provider, with the
  key hidden while typed. It also replaces a key and removes a connection, naming the roles that
  use it. In a terminal with nothing connected the conversation starts there.
- `cerne agent` teams: YAML teams in `leader`, `single` or `script` mode from `.cerne/teams`,
  `~/.cerne/agent/teams` or the built-in `implement-review`; `cerne agent teams`; `--team` with `--criteria`
  and `--input`; a `deliver` tool whose delivery is checked against the criteria; `delegate` with `team`.
- `cerne agent` flows: YAML flows of steps bound to team capabilities from `.cerne/flows`,
  `~/.cerne/agent/flows` or the built-in `generic`; `cerne agent flows`; `cerne agent bind`; `--flow` with a
  live board, `/board`, `/task` and `/stop`, returns to earlier steps, pauses answered in the terminal or with
  `--approve` and `--retry-interrupted` on resume, and a token `--budget`. New built-in `planner` role and
  `explore`, `plan` and `review` teams.
- `cerne agent` CEO: without `--role`, `--team` or `--flow` the conversation is with the CEO, which answers or
  proposes a team or a flow (from the catalog or composed) to approve, adjust or reject; a read-only team starts at
  once; without a terminal the session pauses for `plan_approval` and `--resume ID --approve-plan` runs it.
  Before proposing, the CEO can research (`ask_research`, with `web_fetch` on public pages), consult the built-in
  `council` team (`ask_council`) and record a decision (`decide`); proposals cite their decisions. A composed flow
  can be approved and saved with `[s]`. During a flow it proposed, the CEO talks with the person, may amend steps not
  started (with the person's `y`), decides first on a task that failed twice or is blocked, recommends on every other
  pause and sums up at the end. New `--allow-host HOST` and `--allow-web` for `web_fetch` without a terminal.
- `cerne agent` API-key providers: `cerne agent connect nvidia | anthropic | NAME --base-url URL` and
  `cerne agent disconnect NAME`; models as `PROVIDER:SLUG` in `--model`, `models --set`, so one session
  can mix ChatGPT, NVIDIA and Claude; ChatGPT is needed only for its own models. Keys are read without echo or from
  standard input, checked before saving, and never reach the `shell` tool, logs or output. Anthropic requests use
  prompt caching, adaptive reasoning and an effort per role; `--json` usage reports cache tokens and
  `usage_known: false`; a model refusal ends with `agent-model-refused`.
- `cerne agent` terminal view: the conversation goes to the terminal's own scrollback, with tool calls, subagents
  and teams summarized in it and colors that follow the terminal's theme; a working line with time and tokens;
  questions in their own box with numbered options that typed text cannot reach from the conversation; an input that
  grows with the text; `/` and `?` menus; `Esc` interrupts; `--plain` keeps the line-by-line text.
- `cerne agent` conversation commands: `/help`, `/status`, `/usage`, `/model [SLUG]` (logged as `model_changed`, kept
  on `--resume`), `/agents`, `/teams`, `/flows`, `/compact`, `/copy`, `/new` and `/resume [ID]`. New dependencies:
  Bubble Tea v2, Bubbles v2 and Lip Gloss v2.
- `cerne agent` skills with `$`: `$NAME text` sends an installed skill with the message, to any role, also with
  `--prompt`; `$NAME` alone keeps it for the next message; the `$` menu and `/help` list the skills.
- `cerne agent` comes with the [ponytail](https://github.com/DietrichGebert/ponytail) 5.4.0 skill (MIT), so `$ponytail`
  works with nothing installed. `cerne agent skills` lists the skills; `--always NAME` puts one in the instructions of
  every agent that writes, `--never NAME` takes it out. None is always active by default.
- `cerne agent` started inside a registered repository works in that repository, as with `--repo`; from the
  workspace root it keeps using the only repository, or the root when there are several.

### Changed

- **`cerne agent` talks with the CEO by default.** Until now it used the single `assistant` agent; to keep that, add
  `--role assistant`. `--budget` now also works in a conversation with the CEO.

- New dependency `go.yaml.in/yaml/v3` (MIT and Apache-2.0, no further dependencies) to read agent teams and,
  later, flows: they are YAML with nested lists and must refuse unknown keys, which a hand-written reader would
  do poorly. Role headers keep their small built-in reader.
- New dependency `github.com/anthropics/anthropic-sdk-go/v2` v2.27.0 (Apache-2.0), the official Anthropic SDK, for
  the Anthropic connection: it handles streaming, prompt caching and reasoning blocks that must be sent back
  unchanged. It adds about 4 MB to the binary. NVIDIA and other OpenAI-compatible providers use a small
  hand-written Chat Completions client.
- Extracted `internal/filelock` and `internal/proctree` for reuse by the harness. Existing delegation
  and runtime contracts remain unchanged.

### Fixed

- `cerne agent` counts the cached input tokens that the ChatGPT connection reports; `/usage` and `--json` showed none.
- `cerne agent` refuses a file, search, shell, web or skill call without a required argument and names what was sent.
  Until now `edit_file` with a misnamed `new_text` deleted the text and reported success.
- `edit_file` creates the missing folders of a new file.
- In the `cerne agent` terminal view, a number highlights an option and `Enter` answers, as the box says. Until now the
  number already answered, and the `Enter` went to the next question.
- `cerne agent connect` refuses a wrong key also when the provider lists its models to anyone, as NVIDIA does: it asks a
  model for one token. Until now any text was accepted.
- In the `cerne agent` terminal view, `↑` and `↓` bring back the messages and commands sent in this run, and commands
  that wait for a provider show it and hold the input.
- `Esc` never closes the `cerne agent` conversation, and interrupting two answers no longer does: only two `Ctrl-C` in the
  same work do. The view no longer shows an agent working when nothing is, as after resuming a session that was cut.
- The `cerne agent` file tools take an absolute path inside the project, and the session log records a request sent again.
- A failed model request no longer closes the `cerne agent` conversation: send the message again or change the model.
- `cerne agent` sends a model request again, up to twice, when the network or the service fails before any part of the
  answer arrives. Until now one failure ended the whole task.
- `cerne agent` sends ChatGPT's encrypted reasoning back with the tool results, as it already did with Claude. Until now
  the model lost its plan at every step.

## 0.23.0 - 2026-12-23

### Changed

- **Manifest format 3.** `knowledge/cerne.json` lists every code repository in `repositories` as
  `{name, origin?, path?}`. `name` is the folder `<root>/<name>`, unique ignoring case and different from
  `knowledge`; `source` is no longer special. `path` is only for folders outside the workspace root.
  `primary` and unknown fields are refused, and the error names the field.
- **The origin is recorded automatically.** `cerne link`, `cerne init --source`, and `cerne init --clone`
  record the `origin` remote when it is a single `https` or `ssh` URL without credentials. The output says
  the origin was recorded and never shows it. A remote with credentials prints a warning and records
  nothing. Linking the same repository again updates the origin.
- `cerne status`, `cerne`, and `cerne setup` warn when a repository's origin is missing from the manifest or
  differs from it, and `cerne setup` offers the `cerne link` step that records it. Nothing is written
  without that step.
- `cerne init` without `--source` or `--clone` creates only `knowledge`. `--clone` clones into
  `<root>/<name>`, with the name taken from the origin; an invalid name, or `knowledge`, returns status 2
  before anything is created.
- `cerne restore` has a single mode: it clones every repository with an origin and no `path`, after
  confirmation in a terminal or with `--use-declared-origins` outside one. The others are listed at the end
  with the `cerne link` command that registers them.
- `cerne link` inside the workspace requires the folder to sit at the root and carry the repository's name.
  `cerne unlink` accepts any registered repository.
- `cerne delegate` without `--repo` uses the only repository of the workspace; with two or more it returns
  status 2 and lists their names.
- `cerne context --json` lists every repository in `repositories`. `source` is deprecated: it is filled only
  when the workspace has exactly one repository, and is `null` otherwise. The `cerne-context` skill reads
  `repositories`; the official skills package is now 0.6.1.
- `cerne doctor` runs one check per registered repository instead of separate source checks.

### Removed

- **`cerne origin` and `cerne migrate`.** Both return status 2 and point to the replacement.
- **`cerne restore --source` and `--clone`.** They return status 2 with an explanation.
- This change ships without the usual notice in an earlier MINOR release. The maintainer waived it
  because Cerne has no known users besides the maintainer.
- **Migration:** every command refuses manifests in formats 1 and 2. Rewrite `knowledge/cerne.json` by hand
  in format 3, as the troubleshooting guide shows, run `cerne doctor`, and commit it in the knowledge
  repository.

## 0.22.0 - 2026-12-23

### Removed

- **The `cerne-git-workflow` and `cerne-product-discovery` skills.** The agents already do Git work and
  question an idea well without them. `cerne skill install <agent> cerne-git-workflow` and
  `cerne skill install <agent> cerne-product-discovery` now return status 2 and say where each went: ask
  the agent for Git operations directly, and evaluate ideas with the council or with `speckit-clarify`.
  The official skills package is now 0.6.0 and holds only `cerne-context`. Installing the portfolio for
  Antigravity now installs only the third-party skills.
- **`cerne git inspect`**, which only served `cerne-git-workflow`. `cerne git` is now an unknown command
  and returns status 2.
- This change ships without the usual notice in an earlier MINOR release. The maintainer waived it
  because Cerne has no known users besides the maintainer.
- **Migration:** Cerne does not remove copies already installed. Delete these folders by hand, where they
  exist:
  - in each workspace: `.claude/skills/cerne-git-workflow`, `.claude/skills/cerne-product-discovery`,
    `.agents/skills/cerne-git-workflow`, and `.agents/skills/cerne-product-discovery`;
  - on the machine: the same two folders under `~/.claude/skills`, `~/.codex/skills`, and
    `~/.gemini/config/skills`.

## 0.21.1 - 2026-12-20

### Changed

- Delegating costs fewer tokens. In measurements with small Go tasks and the same accuracy, a fix through Cerne
  used 58% less input and 62% less time than in 0.21.0:
  - A change of a few lines in at most two files, with its cause already confirmed, is made by the chat itself
    when you asked for it, and only the review is delegated. If the chat only proposed the change, it asks first.
  - A review stage receives the diff of the uncommitted changes, including new files that `.gitignore` does not
    exclude, and every stage receives the files changed earlier in the demand, so the delegate reads less. In the measurements, the review no longer rejected a
    correct change.
  - Claude stages that only read use a short system prompt instead of Claude Code's, about 3,300 fewer tokens
    per step. Stages that write keep Claude Code's prompt: a short one did not save tokens there.
  - `cerne pipeline show` lists only the rules of the flow shown. What to do after a refusal, a failure, or a
    usage limit comes with the stage that stopped, on stderr.
  - The chat runs a stage in the foreground with its longest time limit and no longer waits for it with
    `sleep`, which cost minutes and tokens.

### Added

- The audit of each stage records the delegate's tool calls: the tool, the file, folder, or glob it touched, and
  the size of the response. Search patterns and shell commands are not recorded, Codex stages record only the
  kind of each call, and the calls stay out of the result the chat reads.

## 0.21.0 - 2026-12-16

### Added

- `cerne uninstall` removes Cerne from the computer. It shows what will be removed and kept, asks first, and
  removes the chat hooks, the skills installed for all projects, `~/.cerne`, and the program, in this order.
  Projects, skills you changed, and skills Cerne did not install are kept. `--dry-run` only shows the list; `--yes` is
  for scripts.

### Fixed

- The README suggested removing only the program, which left the chats calling a missing hook. The guides now
  explain how to uninstall completely.

## 0.20.0 - 2026-12-16

### Changed

- **`cerne skill install` now installs in the workspace by default**, in `.claude/skills` for Claude Code and
  `.agents/skills` for Codex and Antigravity, so skills such as `ponytail` no longer affect your other
  projects. Use `--global` to keep installing in the agent profile, as before; `install.sh --runtime` still
  does that. A machine copy of the same or a newer version is used instead of a new one; an older or
  unrecognized one blocks that skill, and the command says how to fix it. Outside a workspace, the command is
  refused without `--global`.
- Every command has the same look in a terminal: the same symbols, headings, columns, and errors followed by
  their correction. `cerne status` shows only counts different from zero and suggests the next step for a
  person. Redirected and `--json` output keep their format.
- `cerne --help` groups the commands by goal, and the descriptions of the built-in flows and roles follow the
  selected language.

### Added

- `cerne setup` guides the whole configuration: it asks at most five questions, shows every change, and asks
  for one confirmation before creating the workspace, connecting Claude Code or Codex, installing the skills,
  choosing who writes the code, and preparing a workflow. In an existing workspace, it proposes only what is
  missing or outdated, including an old manifest. Failed steps can be resumed by running it again. `--plain`
  uses numbered choices.
- `cerne` without arguments, in a terminal, shows the situation of the workspace and the next step. `init`,
  `restore`, and the installer also suggest `cerne setup`.
- `cerne workflow setup --provider <speckit|openspec>` adopts a workflow in a workspace that has none, keeping
  the existing documents.
- Delegated stages, in any flow and role, receive the list of installed Cerne skills their agent does not
  already load. Only unmodified copies are offered, and the limits of the stage prevail.

### Fixed

- The command lists in usage errors now include every command.
- The `cerne-git-workflow` skill uses `--runtime` instead of the deprecated `--agent`.

## 0.19.0 - 2026-12-15

### Added

- `cerne runtime models [runtime]` lists the models reported by each built-in tool (`codex`, `claude`,
  `antigravity`), or by a single named runtime, without sending prompts to a model or using workspace
  content. The list comes from each tool at every execution (with a 15-second limit per query), hides
  models the tool marks as hidden, and shows the name to pass to `cerne runtime set --model`, alongside the
  display name, resolved version, and default when reported. Being listed does not guarantee access, and
  `runtime set` still accepts any name. Runtimes declared with `cerne runtime add` do not report models;
  blocked runtimes are not run, and when no list is available Cerne reports why. Bash and zsh completion
  now also suggest `models` after `cerne runtime` and the built-in runtime names after `cerne runtime models`.

## 0.18.0 - 2026-12-15

### Added

- `cerne skill install <codex|claude|antigravity>` now also installs the third-party
  [`ponytail`](https://github.com/DietrichGebert/ponytail) skill (version 5.4.0, MIT) for all three
  agents, or alone by name. Only the main skill and its license are installed, not the hooks, commands, or
  other skills of that project. It changes how the agent writes code in all your projects, not only in
  Cerne workspaces; saying `"stop ponytail"` turns it off in a conversation, deleting its skill folder
  removes it, and installing the portfolio again brings it back. It follows the same pinned download,
  integrity, existing-copy, and failure rules as `repo-polish`; because the origin copy has no version, a
  copy you installed yourself is not replaced and the command warns.
- `cerne delegate` and its audit record in `~/.cerne/audit` now include an optional `usage` object
  (`input_tokens`, `cached_input_tokens`, and `output_tokens`, where input includes cached tokens for every
  tool) when the agent reports it. When a tool reports nothing — such as commands declared with
  `cerne runtime add` or a Codex stage interrupted before its end — `usage` is absent (meaning unknown,
  never zero). Cerne does not calculate price or measure the chat itself. At the end of a flow, the chat
  reports usage per stage.

### Changed

- When the chat has just found the cause with evidence and you ask for the correction, triage goes straight
  to implementation without repeating the analysis, as long as the involved files have not changed. The
  review always happens.
- When an agent reaches its usage limit, the chat shows the cause and the return time (when the tool reports
  it) and offers to take over the roles assigned to that tool for the rest of the conversation. Nothing
  changes before you accept, and the configuration stays the same. If the agent stopped while writing, the
  chat checks what was left and discards nothing.
- The triage rules added to each message are shorter: at most 1,300 characters with the built-in flows
  (down from about 1,900), and at most 1,700 with flows of your own.

## 0.17.0 - 2026-12-15

### Added

- Bash and zsh completion now suggest `source` after `cerne origin set` and `cerne origin unset`.
- Bash and zsh completion also cover `triage`, `pipeline`, `runtime`, and `delegate`: their actions, the chats
  with triage, the built-in flows and roles, and the supported runtimes.
- `cerne triage install <claude|codex>` adds a hook with which the chat triages each message sent inside a
  Cerne workspace and chooses a flow. Codex ignores the hook until you approve it with `/hooks`.
  `cerne triage on` and `off` apply to the current workspace, `status` shows when each chat last acted, and
  `uninstall` removes only what Cerne added.
- Four built-in flows: `question`, `fix`, `improvement`, and `idea`. `cerne pipeline list`, `show`, and
  `role` show their stages, roles, and instructions. `show` also lists relevant knowledge paths to
  pass with `--ref` before a stage.
- `cerne delegate <read|write>` runs one stage in the agent chosen for its role, with the limits that agent
  offers. Afterwards, Cerne compares knowledge and every registered repository, reports anything forbidden
  without reverting it, and keeps a private record in `~/.cerne/audit`, without the task or the answer. The
  task and the files the agent reads may be sent to its vendor.
- `cerne runtime` chooses the agent, model, and reasoning effort of each role, for every workspace or only the
  current one, and blocks an agent in a workspace. The effort is `medium` unless you choose another level with
  `--effort`. For Antigravity, a level at the end of a model name sets that effort. Codex, Claude, and
  Antigravity are supported; other commands can be declared with `cerne runtime add`.
- Your own flows and roles, in `pipelines/<flow>.json` and `agents/<role>.md`, in the workspace knowledge or
  in `~/.cerne`. `cerne pipeline validate` checks them. Those of the workspace are used only after
  `cerne triage accept` on each machine.
- `cerne context --json` reports the optional `agents/` and `pipelines/` directories of knowledge as
  `agents_path` and `pipelines_path` when they exist.

### Changed

- **Incompatible:** Antigravity replaces Gemini in `cerne skill install`, `cerne git inspect`, and
  `install.sh --runtime`. Run `cerne skill install antigravity` and use `--runtime antigravity` now. Old
  copies in `~/.gemini/skills` are no longer used and can be deleted.

- The official skills package is now 0.5.2: `cerne-context` describes the optional `agents/` and `pipelines/`
  paths. Run `cerne skill install <codex|claude|antigravity>` again to update installed copies.

### Fixed

- `cerne restore --help` now states that `--use-declared-origins` is required without a terminal only
  when neither `--clone` nor `--source` is given.
- `cerne restore --help` and the command reference now state that an invalid origin exits with status `2`
  when given as an argument and with status `1` when declared in the manifest.

## 0.16.0 - 2026-12-14

### Changed

- **Incompatible manifest format:** `knowledge/cerne.json` now uses format 2. All code repositories are
  entries of `repositories`, the main one is marked with `"primary": true`, and the top-level `source`
  field no longer exists. `cerne init` writes the new format.
  - **Migration:** run `cerne migrate` once in each workspace, then review and commit `cerne.json` in the
    knowledge repository. Until then, the other commands refuse the manifest and point to `cerne migrate`.
  - Update Cerne on every machine that uses the workspace: 0.15.1 and earlier cannot read format 2.
  - To restore from knowledge that still uses the previous format, convert it first in a temporary clone,
    as described in the troubleshooting guide.
  - This change ships without the usual notice in an earlier MINOR release. The maintainer waived it
    because Cerne has no known users besides the maintainer, so supporting both formats during a notice
    period would add code without protecting anyone.
- Without `--clone` or `--source`, `cerne restore` now uses the origins declared in the manifest instead
  of reporting invalid usage. Without a terminal, it still returns status 2 unless
  `--use-declared-origins` is given.

- The official skills package is now 0.5.1: `cerne-context` explains what to do when the manifest uses the
  previous format. Run `cerne skill install <codex|claude|gemini>` again to update installed copies.

### Added

- `cerne migrate` converts the manifest to format 2, preserving paths, order, and unknown fields.
- `cerne origin set <name>` records a repository's `origin` remote in the manifest, and
  `cerne origin unset <name>` removes it. Origins are never recorded without this command. They are
  visible to anyone with access to the knowledge repository and stay in its Git history.
- `cerne restore <knowledge-origin>` shows the declared origins and destinations and asks for
  confirmation before cloning the main and additional repositories. `--use-declared-origins` authorizes
  them in advance. Repositories that were not obtained are listed with the command that links them.

### Fixed

- `cerne link --as` and `cerne unlink` no longer drop unknown fields from the entries of `repositories`.
- A `cerne restore` that fails after reading the manifest no longer leaves a `.cerne-restore-*`
  directory behind, and an existing destination is now reported as such instead of as a cleanup failure.

## 0.15.1 - 2026-12-13

### Changed

- `repo-polish` is now pinned to 0.1.2. Copies installed by Cerne 0.15.0 are upgraded when
  `cerne skill install` runs again.

### Fixed

- `cerne skill install` now uses a copy of `repo-polish` you already have when its version is the same as
  the pinned one or newer, without downloading anything. Cerne 0.15.0 reported that copy as a problem and
  suggested moving it, which could replace it with an older version.
- For Codex and Gemini, copies in `~/.agents/skills` are also recognized, so Cerne no longer adds a
  second one to the agent profile.
- An older copy is still left untouched. The message now shows both versions and how to update.

## 0.15.0 - 2026-12-13

### Changed

- **Network use:** `cerne skill install <codex|claude|gemini>`, and the standalone installer with
  `--runtime`, now also install the third-party skill
  [`repo-polish`](https://github.com/WilliamSampaio/repo-polish) 0.1.1 (MIT), which reviews how a GitHub
  repository presents itself. It is not embedded in the binary: Cerne downloads the pinned revision
  with Git, without credentials, and checks its integrity before installing.
  - This change ships without the usual notice in an earlier MINOR release, by maintainer decision, so
    the skill is available with the portfolio right away.
  - Official skills are still installed first and offline. If `repo-polish` cannot be installed, the
    command warns on stderr and still returns status 0.
  - To receive only official skills, request each one by name, for example
    `cerne skill install claude cerne-context`.
  - A copy of `repo-polish` that Cerne did not install is left untouched.

### Added

- `cerne skill install <codex|claude|gemini> repo-polish` installs only that skill and returns status 1
  on failure. Audit records for it include the origin and revision.

### Fixed

- `cerne doctor` in English now reports the knowledge and source repository checks as `found` or
  `not found as a regular directory`. Both previously showed `operational failure`, even when the
  check passed. Severities and exit statuses are unchanged.

## 0.14.0 - 2026-12-02

### Changed

- `cerne status` now ends with the suggested next command, never running it: `cerne workflow setup`
  when the declared workflow is not prepared yet, and `cerne context --json` otherwise (same workflow
  state as `cerne context --json`).
- When a command runs outside a Cerne workspace, the correction now names the commands that fix it:
  `cerne init <project-name>` or `cerne restore <knowledge-origin> --clone <source-origin>`. This
  applies to `status`, `link`, `unlink`, `workflow setup`, and the human output of `context`.
- Agent integration failures in `cerne workflow setup --runtime` now tell you to run
  `cerne workflow setup --runtime <claude|codex>` again after updating the provider.
- JSON output and exit statuses are unchanged.

## 0.13.2 - 2026-12-01

### Fixed

- `cerne init --workflow speckit --runtime claude|codex` and `cerne workflow setup --runtime ...`
  work again with Spec Kit 1.x. Spec Kit 1.x no longer installs `speckit-taskstoissues`, and Cerne
  required it, so agent setup failed with "agent integration is incomplete". That skill is now
  optional: Cerne bridges it only when the installed Spec Kit provides it.

## 0.13.1 - 2026-12-01

### Changed

- Internal maintenance: the CLI entry point and its integration tests are now split into one file
  per command under `cmd/cerne/`. There is no change to commands, flags, output, exit statuses,
  manifests, or any other public contract.

## 0.13.0 - 2026-09-28

### Added

- **Multi-repository workspaces.** A workspace can now register additional local Git repositories
  beyond `source`, and every change is additive: a workspace without the new manifest field behaves
  exactly as before and needs no migration.
  - `cerne link <path> --as <name>` registers an additional repository. Names are unique in the
    workspace, follow the project-name rule, and cannot be `source` or `knowledge`. `--replace`
    swaps the path of an existing name and preserves its position in the list.
  - `cerne unlink <name>` removes a registration. It touches only `knowledge/cerne.json` and never
    the repository on disk, so it also clears a broken link.
  - `cerne context` gains `--repo <name>` (repeatable) and a `repositories` array in `--json`, with
    `name`, `path`, `inside_workspace` and `selected`. Registered repositories are *listed* by
    default but never `selected` without an explicit `--repo`; an unregistered name fails the whole
    report instead of emitting a partial context.
  - `cerne git inspect` gains the same `--repo <name>`. Without it the inspected scope stays
    `knowledge` + `source` exactly as before, so registering a repository never widens what an agent
    receives. The audit record names only the selected repositories.
  - `cerne status` lists registered repositories after `knowledge` and `source`, in manifest order,
    and gains a new `State` value `invalid` for a registration that can no longer be inspected.
    `knowledge` and `source` never produce it, so existing consumers of `clean`/`pending` are
    unaffected; a broken entry no longer aborts the report of the others.
  - `cerne doctor` emits one check per registered repository, naming the entry, and reports the
    workspace as invalid when a registration is broken.
  - New manifest field `repositories`: an optional array of `{name, path}`. Absent means no
    additional repositories. Paths are stored relative to `knowledge/` when portable.
  - Two repositories that share Git history are not independent, so a worktree of an
    already-registered repository is refused. This rule now also covers `cerne link` for the
    `source`, which previously compared only against `knowledge`.

- `cerne doctor` and `cerne status` color their severity icon (`✓`/`!`/`✗`) when stdout is an
  interactive terminal. Color is disabled by [`NO_COLOR`](https://no-color.org) or a non-interactive
  stdout; the icon itself is always shown, matching the existing `doctor` output. `--json` output is
  unaffected.
- `cerne doctor`, `cerne status`, and `cerne context` add a titled section rule, a single value
  column aligned across the whole command output, a bold section title, and dimmed labels/paths,
  when stdout is an interactive terminal. `cerne --version` shows a small "CERNE" banner under the
  same condition. [`NO_COLOR`](https://no-color.org) removes only color/bold/dim, not the rule or
  the alignment — those two conditions are now independent. A non-interactive stdout (pipe, file,
  CI) keeps the output of `doctor` and `--version` byte-for-byte identical to before this change;
  `status`'s severity icon (added in the previous entry) and `context`'s output are unaffected by
  this change outside a terminal. `--json` output is unaffected.
- New `cerne completion <bash|zsh>` prints a shell completion script to stdout that completes
  `cerne`'s subcommand names (`init`, `restore`, `doctor`, `status`, `link`, `workflow`, `context`,
  `skill`, `git`, `config`, `completion`), plus the second word of `config` (`set`/`get`/`unset`),
  `skill` (`install`), `workflow` (`setup`), and `git` (`inspect`), plus a third and, where
  applicable, fourth level at the remaining closed-vocabulary points: `language` after
  `config set|get|unset`; the runtime (`codex`/`claude`/`gemini`) after `skill install`, and the
  skill name after that (depending on the chosen runtime); and the runtime after `--runtime` in
  `workflow setup` and `git inspect`. Other flags and free-form arguments (paths, project names) are
  not completed. In zsh, the highlighted suggestion shows a one-line description in the invocation's
  effective language; bash has no per-item description in its completion API. Load it with
  `eval "$(cerne completion bash)"` or `eval "$(cerne completion zsh)"`; Cerne never writes to any
  shell configuration file. Does not require an initialized workspace.

### Changed

- `cerne init`, `cerne workflow setup`, `cerne git inspect`, and the standalone installer now
  accept `--runtime <codex|claude|gemini>` in place of `--agent`. `--agent` is deprecated but still
  accepted with the same effect and values through this MINOR release; it now emits a deprecation
  warning on stderr naming `--runtime`, and using both options together is rejected as invalid
  usage. Help text, documentation, and failure messages present only `--runtime`. Git-inspection and
  skill-installation audit records now use the `runtime` field and `schema_version: 2`; records
  written by older Cerne versions remain readable and are never rewritten. Stored workspace
  manifests are unaffected and require no migration.

  **Migration**: replace `--agent` with `--runtime` in scripts and CI. `--agent` will be removed in
  a future MINOR release; until then both options accept the same values and produce the same
  effect.

## 0.12.0 - 2026-08-14

### Added

- `cerne-product-discovery` for Codex and Claude evaluates product and feature ideas before
  specification and hands mature ideas to Spec Kit only after fresh authorization.
- New workspaces include a workflow-neutral `knowledge/README.md` in the effective `en` or `pt-BR`
  language, with collection guidance, repository boundaries, and safe first commands.

## 0.11.0 - 2026-08-13

### Changed

- Official skills now respond in the active conversation language, falling back to the effective
  Cerne language when available.
- The Git workflow contract is now explicitly inspect-only in Cerne: agents execute confirmed Git
  and GitHub effects with native tooling and must not attribute those effects or their audit to the
  Cerne CLI.

### Fixed

- Standalone installation now validates all Linux/macOS `amd64`/`arm64` release combinations,
  keeps default installs on stable releases, and preserves an existing binary when promotion fails.
- Git and workspace rollback paths now preserve replaced targets consistently across supported
  operating systems.

### Security

- Installer test overrides now require an explicit test mode; production downloads remain pinned
  to the official HTTPS release source, and hardlink or special-file archives are rejected.
- Skill installation now validates managed ownership metadata, package versions, package-contained
  paths, and private audit permissions before modifying an agent profile.

## 0.10.0 - 2026-08-09

### Added

- `cerne skill install <agent>` now installs every compatible official skill for Codex, Claude, and
  Gemini, including the new `cerne-git-workflow` skill.
- `cerne skill install <agent> <skill>` installs one explicit supported skill.
- `cerne git inspect` for the `cerne-git-workflow` skill; branch, commit, push, and Pull Request
  effects are delegated to the agent's native Git and GitHub tooling.

### Security

- Every `cerne git inspect` requires `--agent` and `--task`, creates a private redacted audit, and
  performs no Git mutation, network request, credential access, or agent-native effect.
- Pull Request creation and validation remain entirely in the agent's native capability, preventing
  Cerne from handling GitHub tokens or claiming a preparation result.

## 0.9.0 - 2026-08-09

### Added

- Standalone Linux/macOS installer published with release assets, including checksum-verified
  binary archives for `amd64` and `arm64`.
- Optional `install.sh --agent <codex|claude>` flow that delegates skill installation to the
  installed `cerne skill install` command.

### Security

- The installer writes only `~/.local/bin/cerne`, refuses directory and symlink destinations,
  verifies SHA-256 before promotion, never uses `sudo`, and never edits shell profile files.

## 0.8.1 - 2026-08-09

### Fixed

- `cerne restore --clone` now repairs non-portable restored source paths to `../source` instead
  of rejecting workspaces whose manifest points to a source location from another machine.

## 0.8.0 - 2026-08-08

### Added

- English and Brazilian Portuguese human-readable CLI output, selectable for one invocation with
  `--lang` or `CERNE_LANG`.
- `cerne config set|get|unset language` to manage the current user's preference in
  `~/.cerne/config.json`.

### Changed

- The official `cerne-skills` package is embedded in the CLI binary, so `go install` supports
  `cerne skill install <codex|claude>` without a separately distributed companion directory.
- English is now the default language. Commands, flags, structured output, identifiers, exit
  statuses, and version output are unchanged by language selection.

## 0.7.0 - 2026-08-07

### Added

- `cerne skill install <codex|claude>` to explicitly install the official `cerne-context` skill
  from the local companion `cerne-skills` package into the current user's agent profile.
- `--agent codex|claude` for Spec Kit workspaces during `cerne init` and `cerne workflow setup`,
  making Spec Kit commands discoverable from the workspace root while keeping `knowledge` as the
  real Spec Kit project root.
- Local Codex and Claude discovery bridges through workspace-root `.agents/skills` and
  `.claude/skills`, with the agent choice kept out of `knowledge/cerne.json`.

### Security

- Skill installation validates the companion manifest and adapter before copying, refuses unknown
  destinations, is idempotent for the same managed version, and writes redacted private audit
  records under `~/.cerne/audit`.
- Agent integration subprocesses are audited in `knowledge/runs`, and bridge files avoid symlinks,
  absolute paths, provider output, environment dumps, remotes, credentials, and private knowledge
  content.

## 0.6.0 - 2026-08-06

### Added

- `cerne context` human report and stable `cerne context --json` schema version 1 for structural
  workspace discovery by people and external skills.

### Security

- Context inspection is strictly read-only and does not read repository content or agent files,
  execute Git/providers, access the network, expose credentials/remotes, or require workspace
  migration.

## 0.5.0 - 2026-08-05

### Added

- `cerne restore` to clone knowledge and either clone or link source in one transactional command.
- Private global restore audits with redacted phase transitions and cross-platform access controls.

### Security

- Restore validates portable manifest paths, independent Git roots, absent destinations and
  workflow state before non-replacing promotion, with identity-checked rollback on failure.

## 0.4.0 - 2026-08-05

### Added

- `--workflow` can be combined with either `--source` or `--clone` during initialization.

## 0.3.0 - 2026-08-05

### Added

- `cerne init --source` to atomically link an existing local Git worktree without modifying it.
- `cerne init --clone` to securely clone allowed local, file, HTTPS, or SSH origins into source.
- Redacted pre-execution clone audits with private staging and non-replacing promotion.

### Security

- Clone rejects unsafe transports and embedded credentials, disables Git prompts, uses fixed
  shell-free arguments, and preserves only owned artifacts across failure boundaries.

## 0.2.0 - 2026-08-05

### Added

- Optional Spec Kit or OpenSpec bootstrap through `cerne init --workflow`.
- Idempotent `cerne workflow setup` recovery for pending workspaces.
- Redacted workflow audit records and workflow-aware `cerne doctor` diagnostics.

### Security

- Workflow providers run without a shell, with fixed arguments, a minimal environment, and no
  inherited credentials; OpenSpec telemetry is disabled.

## 0.1.0 - 2026-08-03

### Added

- `cerne init` to create workspaces with independent knowledge and source repositories.
- `cerne doctor` to validate workspace structure, safety, permissions, and manifest compatibility.
- `cerne status` to report local Git state for both repositories without modifying them.
- `cerne link` to atomically link an existing local Git worktree as source.
- Global `--help` and `--version` options.
- English, Brazilian Portuguese, and Spanish documentation.
- Automated tests on Linux, Windows, and macOS.

### Security

- Git inspection disables prompts and optional locks and sanitizes redirecting `GIT_*` variables.
- Workspace operations reject unsafe repository overlap and preserve existing files by default.
- Build baseline updated to Go 1.26.5 and `golang.org/x/sys` v0.47.0.
