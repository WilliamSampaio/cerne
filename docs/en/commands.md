# Command reference

**English** · [Português (Brasil)](../pt-BR/commands.md) · [Español](../es/commands.md)

[Getting started](getting-started.md) · [Troubleshooting](troubleshooting.md)

Cerne supports English and Brazilian Portuguese for human-readable output. Run
`cerne <command> --help` for the complete contract implemented by your installed version.

<!-- AUTO-GENERATED: keep synchronized with cmd/cerne/ and the CLI contracts. -->

## Standalone installer

Linux and macOS releases publish `install.sh`, `checksums.txt`, and binary archives for `amd64` and
`arm64`. The installer accepts `--version <version>`, `--runtime <codex|claude|antigravity>`, and
`--help`. It installs only `~/.local/bin/cerne`, verifies SHA-256 and the binary-reported version
before promotion, refuses directory or symlink destinations, never uses `sudo`, and never edits shell
profile files.

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
```

## Global options

- `cerne --help` prints the available commands and global options.
- `cerne --version` prints the installed version as a stable SemVer identifier.
- `cerne --lang <en|pt-BR> ...` selects the language for one invocation without saving it.

`CERNE_LANG` provides the same temporary override. Language precedence is `--lang`,
`CERNE_LANG`, the saved preference, then `en`. Language selection changes only human-readable text;
commands, flags, JSON fields, identifiers, exit statuses, and `--version` remain stable.

## `cerne config <set language <en|pt-BR>|get language|unset language>`

Manages the language preference stored in `~/.cerne/config.json` for the current user.
`set` persists a supported language, `get` prints the saved value, and `unset` removes the
preference so the default applies. Use a temporary override to repair an invalid
regular configuration, for example:

```sh
cerne --lang en config set language en
```

Cerne refuses symbolic links and unsafe configuration paths instead of following them.

## `cerne`

Without arguments, in a terminal, shows the version and, inside a workspace, what is ready, outdated, or
absent, with a single next step. It only reads local files and returns status `0`. Redirected, it is invalid
usage: the message goes to stderr with status `2`.

## `cerne setup [--plain]`

Completes the nearest workspace, or creates one when there is none. It asks at most five questions (where
the code is, where to create the workspace, which chat you use, who writes the code, and which specification
workflow) and skips those already answered by the workspace or with a single option. Each suggestion is
accepted with Enter.

In an existing workspace it also proposes converting an old manifest, updating outdated Cerne skills in every
connected chat, reinstalling a triage that changed, and preparing a declared workflow. With an old manifest,
there is one extra question: after converting it, everyone in the workspace needs Cerne 0.16.0 or newer.

Before changing anything, it lists every effect with the equivalent command, the files that change in your
home folder, and network access, and asks for one confirmation. It runs the same commands described in this
reference, with their checks and audit records. The choice of who writes the code applies to this workspace.

| Situation | Result |
| --- | --- |
| Refusal, Esc, Ctrl-C, or end of input before confirming | Nothing changes, status `0` |
| A step fails or is interrupted | Completed steps stay, steps that depend on it do not run, status `1`; run it again to continue |
| Nothing is missing | Nothing changes, status `0` |
| stdin or stdout is not a terminal | Refused with the equivalent commands, status `1` |

Choose with the arrow keys, `j`/`k`, or numbers. `--plain`, or `TERM=dumb`, uses numbered lists, which also
suit screen readers. Triage needs `cerne` in `PATH`. The assistant never installs agents or workflow tools,
starts an agent, commits, pushes, or changes your code.

## `cerne init <project-name> [--source <folder> | --clone <origin>] [--workflow ... [--runtime ...]]`

Creates a new workspace below the current directory. The destination must not exist or must be an
empty regular directory; symbolic links and non-empty destinations are rejected. Existing content
is never replaced. If creation fails, Cerne rolls back only artifacts created by that attempt.
Every new knowledge includes a workflow-neutral `README.md` in the effective `en` or `pt-BR`
language, with collection purposes, repository boundaries, and safe inspection commands.

Project names use 1–255 ASCII characters, start with a letter or number, and may continue with
letters, numbers, `.`, `_`, or `-`. Windows reserved names and names ending in `.` are rejected.
Without `--workflow`, behavior is unchanged. With it, Cerne invokes the installed provider only in
knowledge and non-interactively. `--runtime codex|claude` is accepted only with `--workflow speckit`;
it prepares local discovery for that invocation without persisting the agent. A missing executable
is a warning; an executed provider failure keeps the base workspace and returns an operational
error.

Without `--source` or `--clone`, init creates only `knowledge`; register code repositories later with
[`cerne link`](#cerne-link-folder---as-name---replace).

`--source <folder>` links an existing local worktree, under the folder's name, without modifying it.
`--clone <origin>` clones into `<root>/<name>`, where the name is the last segment of the origin without
`.git`. A name that breaks the naming rule, or is `knowledge`, is invalid usage (status `2`) before
anything is created. `--clone` rejects HTTP, `git://`, `ext::`, unknown helpers, option-like inputs,
embedded credentials, queries, and fragments before Git runs. Authentication, redirects, and checkout
filters remain Git behavior; Cerne disables controllable prompts, but external helpers may still fail
or behave outside the CLI's portable control. Clone adds no depth, branch, submodule, LFS, push, or
extra fetch. Either option can be combined with `--workflow`; they remain mutually exclusive.

In both cases, an `origin` remote that is a single `https` or `ssh` URL without credentials is recorded
in the manifest, as `cerne link` does. The output says the origin was recorded and never shows it.

Every started clone first creates a redacted `knowledge/runs/source-clone.json`. A pre-clone failure
rolls back the attempt. A later failure preserves knowledge and the audit, removes only Cerne's
private staging, and reports an incomplete workspace. Promotion never replaces a concurrent folder;
if final audit writing fails after promotion, the valid clone remains.

## `cerne restore <knowledge-origin> [--use-declared-origins]`

Clones knowledge, reads `cerne.json`, then clones every repository that has an `origin` and no `path`
into `<root>/<name>`. Repositories with a `path`, or without an origin, are not cloned: they are listed
at the end with the `cerne link` command that registers them again. Every destination must be absent.
Existing, concurrent, overlapping, symlinked, partial, unknown-workflow, or non-independent layouts are
rejected and never replaced. A declared ready or pending workflow is preserved but never executed.

In a terminal, before the first clone of code, restore prints each repository's name, origin, and
destination on stderr and asks for confirmation. Only `y`, `yes`, `s`, or `sim` authorizes it; any other
answer, end of input, or interruption at the prompt cancels and rolls back. Without a terminal,
`--use-declared-origins` is required; without it the command is invalid usage, status `2`, and no
repository is accessed. The former `--source` and `--clone` options were removed and exit with status `2`
and an explanation.

```sh
cerne restore git@host:org/knowledge.git
cerne restore git@host:org/knowledge.git --use-declared-origins
```

Declared origins must be `https` or `ssh` without credentials, query, or fragment. If any clone fails,
the whole restore is rolled back. Knowledge whose manifest uses a format older than 3 is refused; see
[troubleshooting](troubleshooting.md#the-manifest-uses-an-old-format).

Each valid attempt starts one private, redacted record in `~/.cerne/audit` before Git. Origins,
credentials, Git output, arguments, environment, and absolute repository paths are excluded. Clone
authentication and redirects remain external Git behavior. Failure rolls back only artifacts whose
identity still belongs to the attempt; retrying the command is the supported recovery—there is no
resume mode. Success/help use stdout and status `0`, operational failures, including an invalid origin
in the manifest, use stderr/status `1`, and invalid usage uses stderr/status `2`. Restore authorizes
only the confirmed clones: no workflow setup, agent, push, merge, extra fetch, submodule, install,
publish, or deploy.

## `cerne skill install <codex|claude|antigravity> [cerne-context|repo-polish|ponytail] [--global]`

Without a skill argument, installs the whole compatible portfolio. Codex and Claude receive `cerne-context`.
Every agent also receives the third-party skills `repo-polish` and `ponytail`. With a skill argument, installs exactly
that skill.

| Agent | In the workspace (default) | On the machine (`--global`) |
| --- | --- | --- |
| Claude Code | `.claude/skills` | `~/.claude/skills` |
| Codex | `.agents/skills` | `~/.codex/skills` |
| Antigravity | `.agents/skills` | `~/.gemini/config/skills` |

By default, skills go to the root of the nearest workspace and affect only that project. Open the agent at
that root: it does not look for them from inside a repository. Codex and Antigravity share the same folder.
Outside a workspace, the command is refused unless you use `--global`, which installs for all your projects.

Claude Code always prefers the machine copy of a skill, and Codex shows both. So, before installing in a
workspace, Cerne looks at the machine copy of each skill:

| Machine copy | What happens in the workspace |
| --- | --- |
| Absent | The skill is installed or upgraded |
| Same version or newer | The machine copy is used and nothing is installed |
| Older | That skill is not installed; update it with `--global`, or by hand if Cerne did not install it |
| Not recognized | That skill is not installed; move the copy first |

One official skill that cannot be installed does not stop the others, and the command returns status `1`.

[Delegated stages](#cerne-delegate-readwrite---pipeline-flow---stage-stage---task-text----task-file-file-options)
receive a list of the installed Cerne skills that their agent does not already load, for any role and flow.
Only unmodified copies of this version are offered, and the limits of the stage prevail over any skill.

[`repo-polish`](https://github.com/WilliamSampaio/repo-polish) (version 0.1.2, MIT) reviews how a GitHub
repository presents itself; using it requires Python 3.11+, Git, and internet access.
[`ponytail`](https://github.com/DietrichGebert/ponytail) (version 5.4.0, MIT) changes how the agent writes code: only in this project by default, in all of them with `--global`. Only the main skill and the license are
installed, not the hooks, commands, or other skills of that project. Say `"stop ponytail"` to turn it off
in a conversation; delete its skill folder to remove it, and install the portfolio again to bring it back.

This command does not take either third-party skill from the binary: Cerne downloads them with Git, without using credentials, and
installs them only when the content matches the revision and integrity pinned in this Cerne version. No
file from either skill runs during installation. Cerne never looks for newer versions; a new pinned
version arrives with a new Cerne release.

If you already have `repo-polish` or `ponytail`, Cerne compares the `metadata.version` of your machine copy with the pinned version. It looks in the agent profile, following symbolic links, and for Codex and Antigravity
also in `~/.agents/skills`, which both read. With the same version or a newer one, Cerne uses your copy,
downloads nothing, and returns status `0`. An older copy, or one without a readable version (including
`ponytail`'s origin copy, which has no version), is left untouched and handled as a failure, as described
below. Cerne does not verify or update copies it did not install.

When the whole portfolio is requested, the third-party skills are installed last. If a download fails,
the integrity check fails, or Cerne finds an existing copy it cannot use, the official skills stay
installed, a warning on stderr says how to retry, and the status is `0`. When requested by name, the
same failures return status `1`. Once installed and intact, repeating the command needs no network.
To receive only official skills, request each one by name.

For official skills, the command uses the `cerne-skills` package embedded in the binary, without
network access, validates the manifest, adapter, entrypoint, and `cerne.context.v1` schema before copying, and writes
a private audit record under `~/.cerne/audit` for each installed skill.

Invalid usage, including `generic`, case variants, missing agents, or extra arguments, returns
status `2` without audit or filesystem mutation. Operational failures return stderr/status `1`.
Reinstalling the same version is a no-op; different managed versions are upgraded. `init`,
`restore`, and `workflow setup` never install skills by implication.

## `cerne workflow setup [--provider speckit|openspec] [--runtime codex|claude]`

Locates the nearest ancestor workspace and materializes the provider declared in its manifest. It accepts no
path or force option.

`--provider speckit|openspec` adopts a workflow in a workspace that has none: Cerne prepares the layout,
validates it, and only then declares the provider in the manifest. Existing documents stay as they are. It is
refused when a different workflow is declared, when the tool is not installed, or when the layout is partial;
the manifest then remains unchanged. Cerne does not switch a workspace between providers.

Spec Kit keeps specifications in `knowledge/specs` and owns `knowledge/.specify`. OpenSpec keeps them in
`knowledge/openspec/specs` and owns `knowledge/openspec`.

With `--runtime`, the declared workflow must be
Spec Kit and Cerne prepares or refreshes the workspace-root discovery bridge for the selected local
agent. Each real provider or agent-integration subprocess creates one redacted JSON audit record in
`knowledge/runs`; no audit is created for a missing executable or ready layout without agent setup.
For Codex to discover the bridge in `.agents/skills`, start the session at the Cerne workspace root,
not inside a code repository.

## `cerne context [--json] [--repo <name>]...`

Locates the nearest ancestor workspace and reports canonical paths for workspace, knowledge,
product, specs, decisions, policies, every registered repository, and the declared workflow. `--json` emits stable
schema version 1 for skills and scripts. Healthy and warning reports return `0`; structurally
invalid reports remain valid output and return `1`; invalid usage returns `2` on stderr.

The command reads only structural metadata. It does not read repository content or agent files,
run Git or workflow providers, inspect remotes or executables, access the network, or create audit,
cache, instruction, or manifest changes.

```sh
cerne context
cerne context --json
```


Registered repositories appear under `repositories`, each with `name`, `path`,
`inside_workspace` and `selected`. Listing is not delivering: by default every entry comes with
`"selected": false`. `--repo <name>` is repeatable and marks the repositories that make up the
task's scope. An unregistered name fails the whole report rather than producing a partial context.
The field is omitted when no repository is registered. The `source` field is deprecated: it is filled
only when the workspace has exactly one repository, and is `null` otherwise. Read `repositories`.

## `cerne doctor`

Performs read-only checks from the workspace root: manifest readability and format, Git
independence, versioning isolation, manifest paths, required knowledge directories, Git
availability, permissions, and manifest version, plus one check per registered repository (it
exists, is the root of its own Git, sits at the workspace root under its name or outside the
workspace, and has a portable path). A declared workflow adds a check for ready, pending,
unavailable, unknown, partial, or nested-Git state. It never repairs the workspace.

## `cerne status`

Locates the nearest workspace from the current directory and reads knowledge and every registered
repository. It recognizes
clean and pending worktrees, detached HEAD, and repositories without commits. It does not fetch or
compare with remotes. When a repository's `origin` remote is missing from the manifest or differs from
it, status prints a warning on stderr with the `cerne link` command that records it; the address is
never shown and the manifest is never written.

The report ends with `Next command:` and the suggested command, which is never run:
`cerne workflow setup` when the declared workflow is not prepared yet, and `cerne context --json`
otherwise. It uses the same workflow state that `cerne context --json` reports.

In a terminal, only counts different from zero appear, and the next step is meant for a person: `cerne setup`
while something is pending, or the command that opens the connected chat.

## `cerne link <folder> [--as <name>] [--replace]`

Registers a local non-bare Git repository with a worktree in the workspace. Relative and absolute
paths are accepted, including valid Git worktrees. The name is the folder's name, or the value of
`--as`: unique in the workspace ignoring case, 1 to 255 ASCII characters starting with a letter or
digit (dot, hyphen and underscore allowed), and different from `knowledge`.

Inside the workspace, the folder must sit at the root and carry the repository's name; the manifest
then records only the name. Outside the workspace, the location is recorded in `path`, relative to the
workspace root whenever the platform allows it.

If the `origin` remote is a single `https` or `ssh` URL without credentials, query, or fragment, it is
recorded as `origin`, so that `cerne restore` can clone the repository on another machine. Anyone with
access to the knowledge repository can see it. The output says the origin was recorded and never shows
the URL. A remote with credentials, an unsupported format, or more than one URL prints a warning and
records nothing. Linking the same repository again updates its origin; that is how a changed remote is
recorded.

Registering a different folder under a name already in use requires `--replace`, which keeps the
entry's position in the list. The candidate must not share Git history with knowledge or another
registered repository, which is why a worktree of a registered repository is refused. Only
`knowledge/cerne.json` changes, atomically; the repository is not touched and no remote is accessed.

Status 0: registered, unchanged, or help. Status 1: operational failure. Status 2: invalid usage.

## `cerne unlink <name>`

Removes a repository from the workspace manifest. It changes only `knowledge/cerne.json`: it does not
delete, move or modify the repository on disk, and does not access remotes. It also works on a broken
link — that is how a registration whose directory is gone gets cleaned up. `knowledge` is refused.

Status 0: removed or help. Status 1: unregistered name, reserved name, or write failure.
Status 2: invalid usage.

## Removed commands: `cerne origin` and `cerne migrate`

Both were removed in 0.23.0 and exit with status 2 and an explanation. `cerne link`, `cerne init`, and
`cerne restore` now record the origin; to update it, run `cerne link <folder>` again. To convert an old
manifest, rewrite `knowledge/cerne.json` in format 3 as described in
[troubleshooting](troubleshooting.md#the-manifest-uses-an-old-format).

## `cerne triage <install <claude|codex>|uninstall <claude|codex>|on|off|accept|status>`

Makes the chat you already use classify each request and, when it needs work on the project, follow a
flow whose stages can be performed by other agents. `install` adds a hook to the chat tool. With each
message sent inside a Cerne workspace, the hook gives the chat agent short rules to classify the
request and choose a flow. Outside a workspace, or with triage off, it adds nothing. Cerne discards the
message without reading or storing it.

Under these rules, the agent itself handles follow-ups, questions unrelated to the project, and
requests not to delegate. An explicit command or skill is not triaged either, but its steps that implement or
review code use the roles you configured. A flow that writes starts only if you asked for the change or
accepted the proposal. Questions about how the project behaves, its values, or its rules require investigation
even when the answer looks obvious.

If the chat has just found the cause with evidence and you ask for the correction, it goes straight to
implementation without repeating the analysis, as long as the involved files have not changed; the review
always happens. If a delegated agent reaches its usage limit, the chat shows the cause and the return time
(when the tool reports it) and offers to take over the roles assigned to that tool for the rest of the
conversation. Nothing changes before you accept, and the configuration stays the same; if it stopped while
writing, the chat checks what was left and discards nothing. At the end of a flow, the chat reports token
usage per delegated stage (or says usage is unknown).

| Chat | File changed by `install` | What is added |
| --- | --- | --- |
| `claude` | `~/.claude/settings.json` | The hook; `cerne pipeline` and `cerne delegate read` run without asking; `cerne delegate write` asks for approval |
| `codex` | `~/.codex/hooks.json` | The hook |
| `codex` | `~/.codex/rules/cerne.rules` | `cerne delegate read` runs without asking; `cerne delegate write` asks for approval |

`CLAUDE_CONFIG_DIR` and `CODEX_HOME`, when they hold an absolute path, replace `~/.claude` and
`~/.codex`. Cerne remembers the directory used by `install`, and `uninstall` and `status` use it whatever
the current value is; to install in another directory, uninstall first. `install` requires this same
`cerne` in `PATH`, and repeating it changes nothing. **Codex ignores new hooks until you approve them:**
open Codex, run `/hooks`, and approve the Cerne hook. `uninstall` removes only what Cerne added and refuses
if the hook or the Codex rules file was edited.

`on` and `off` apply to the current workspace on this machine; after `install`, triage is on. `status`
shows whether each chat is installed and when its hook last acted, the state of the current workspace,
and who performs each role.

`accept` lists the flows and roles stored in the knowledge of the current workspace and starts using them.
Review the files first, because they become instructions for agents. Acceptance applies to one workspace
on one machine, so each person accepts on their own. Later changes to these files also take effect,
without a new acceptance, and there is no command that undoes it.

```sh
cerne triage install claude
cerne triage status
cerne triage accept
cerne triage off
cerne triage uninstall claude
```

Status 0: done, unchanged, or help. Status 1: operational failure. Status 2: invalid usage.

## `cerne pipeline <list|show <flow>|role <role>|validate>`

Shows the flows and roles available for triage. A flow is the sequence of stages that carries out a
request; each stage has a role, an access (`read` or `write`), and a goal. It is different from the
workflow, which is the tool that produces specifications, such as Spec Kit.

- `list` shows the flows and roles in use and where each one comes from.
- `show <flow>` shows the stages, who performs each one, the command that delegates it, and the guidance
  followed by the chat agent.
- `role <role>` shows the instructions of a role.
- `validate` checks all your own flows and roles, global and from the workspace, accepted or not.

| Built-in flow | When it applies | Stages (role) |
| --- | --- | --- |
| `question` | Something that requires investigating the project to answer | `analyze` (`analyst`) |
| `fix` | Something that does not work as it should | `investigate` (`analyst`), `implement` (`implementer`), `review` (`reviewer`) |
| `improvement` | A defined change or addition to something that already works | `define` (`analyst`), `implement` (`implementer`), `review` (`reviewer`) |
| `idea` | An idea that is still vague, or doubt about whether it is worth doing | `assess` (`advisor`) |

Only the `implement` stages write. To create your own flows and roles, add `pipelines/<flow>.json` and
`agents/<role>.md` to the workspace knowledge or to `~/.cerne`. The file name identifies the definition and
uses up to 64 lowercase letters, numbers, and hyphens. For the same name, the workspace wins over global,
and global over built-in, always replacing the whole definition. Those of the workspace are ignored until
[`cerne triage accept`](#cerne-triage-install-claudecodexuninstall-claudecodexonoffacceptstatus); global
ones need no acceptance.

A role has only `description` in its header, followed by the instructions. For example,
`agents/security-reviewer.md`:

```markdown
---
description: Looks for security problems in a change.
---

Review the change described in the task. For each problem, give the file, the risk, and a suggested fix.
```

A flow has from 1 to 10 stages and may have `next`, a list of flows to propose afterwards. For example,
`pipelines/security-check.json`:

```json
{
  "version": 1,
  "description": "The user asks whether a change is secure.",
  "stages": [
    { "id": "review", "agent": "security-reviewer", "access": "read", "goal": "Security problems found, or approval" }
  ]
}
```

Unknown fields are refused, and so are fields that name a runtime, model, vendor, tool, or command: who
performs each role is chosen on each machine with `cerne runtime`. An invalid file blocks only its own flow
or role, and the flows that use that role. It does not fall back to the global or built-in one.

```sh
cerne pipeline validate
cerne pipeline list
cerne pipeline show question
cerne pipeline role analyst
```

`pipeline show` lists knowledge documents and specification directories that may apply to the flow.
Before the first stage, pass the relevant paths with `--ref`; knowledge prevails over code comments.

Status 0: success or help. Status 1: operational failure or invalid definition. Status 2: invalid usage.

## `cerne runtime <list|models|set|unset|add|remove|block|unblock>`

Chooses which agent performs each role. Codex, Claude, and Antigravity are supported; other tools can
be declared. A role without a runtime is performed by the chat itself. Choices are stored only on this
machine, in `~/.cerne/delegation.json`, and never go to the knowledge repository.

| Command | Effect |
| --- | --- |
| `list` | Shows whether each runtime is available and who performs each role |
| `models [runtime]` | Lists the models reported by each runtime or by a single named runtime |
| `set <role> <runtime> [--model <model>] [--effort <low\|medium\|high\|xhigh\|max>] [--workspace]` | Chooses the runtime of a role, its model, and its reasoning effort |
| `unset <role> [--workspace]` | Removes the choice |
| `add <name> -- <command> [arguments]` | Declares a runtime |
| `remove <name>` | Removes a declared runtime; refuses while a role uses it |
| `block <runtime>`, `unblock <runtime>` | Prevents or allows a runtime in the current workspace |

Without an argument, `models` asks every built-in and declared runtime; with a name, only that one. It
works outside a workspace too. A runtime blocked in the current workspace is not run. The list comes from
each tool at every execution; Cerne keeps no list of its own. No prompt is sent to a model and no workspace
content is used, but the tool may use the network. Each query has a limit of 15 seconds.

The first column is the name to copy to `cerne runtime set <role> <runtime> --model <name>`. Beside it come
the display name, the version an alias stands for, and the default, when the tool reports them. Models the
tool marks as hidden are not shown. Being listed does not guarantee access to the model, and `runtime set`
still accepts any name without checking the list. Runtimes declared with `cerne runtime add` do not report
their models. When there is no list, the command says why: not installed, blocked, does not list models,
took too long, or failed.

```sh
cerne runtime models claude
```

```text
claude
  default  Default (claude-sonnet-4-6), default
  opus     Opus (claude-opus-5-5)
Being listed does not guarantee access. Any name is accepted in --model.
```

Without `--workspace`, `set` and `unset` apply to every workspace. With it, they apply to the current one
and take precedence. Without `--model`, Codex uses `gpt-6-sol`; the others use their own defaults.

Without `--effort`, Codex and Claude use `medium` regardless of the model. Cerne's level takes
precedence over the one in the Codex `config.toml` and the `CLAUDE_CODE_EFFORT_LEVEL` variable.
Antigravity uses `medium` unless the model name ends in a level, such as `gemini-4-hydrogen-high`; then
it uses that level. `--effort` works with Antigravity. A different level from the model suffix is
refused with `runtime-effort-conflict`. In `runtime list` and `pipeline show`, an Antigravity model
ending in its effort level shows that level only once.

A declared runtime is a command that receives the task, works without interaction in the repository of the
stage, and prints the answer to stdout. `--` is required before the command, which is a name in `PATH` or an
absolute path and runs without a shell. `{model}`, `{effort}`, `{repository}`, and `{task_file}` are
replaced in the arguments; without `{task_file}`, the task is sent to stdin. `set` requires `--model` when the
command uses `{model}` and refuses it otherwise. It accepts `--effort` only when the command uses `{effort}`;
without the option, `{effort}` becomes `medium`. In the example, `my-tool` stands for your tool:

```sh
cerne runtime list
cerne runtime set analyst codex
cerne runtime set reviewer claude --model opus --effort high --workspace
cerne runtime add my-tool -- my-tool run --model '{model}' '{task_file}'
cerne runtime set implementer my-tool --model large
cerne runtime block antigravity
```

Each runtime offers different limits, and `list` does not show them:

| Runtime | Stage that reads | Stage that writes | What is not guaranteed |
| --- | --- | --- | --- |
| Codex | Its sandbox blocks writing; it can read other files on the machine | Its sandbox limits writing to the repository; it can read other files on the machine | `reads-not-contained` |
| Claude | Reads only the repository and the references | Edits are limited to the repository and Git commands that write are denied, but shell commands can reach other files | When writing: `reads-not-contained` and `shell-writes-not-contained` |
| Antigravity | Reads files; the permissions Cerne passes to `agy` deny edits and commands, so a reviewer cannot run `git diff` or tests | Edits stay in the repository. Commands run in the `agy` sandbox and can use the system temporary folder. Direct Git writes are denied; Git options before the verb are caught only by Cerne’s check after the stage. | `reads-not-contained` |
| Declared | No limit guaranteed | No limit guaranteed | `reads-not-contained` and `shell-writes-not-contained` |

`reads-not-contained` means that the agent can read files outside the repository and the references;
`shell-writes-not-contained`, that commands it runs can write outside the repository. On Linux, with
`bwrap` and `socat` installed, a stage that writes with Claude uses an additional sandbox, which reduces
this reach without eliminating it; without them, writing also works.

Antigravity runs `agy`. Install it and sign in first. It was checked with real `agy` 1.5.31 on Linux;
Windows and macOS follow its documentation. Old copies in `~/.gemini/skills` are not used or counted
and can be deleted by you.

**Privacy:** the task and the files an agent reads may be sent to the vendor of its runtime. Use
`block` to prevent a runtime in a workspace. `agy` stores the conversation locally in
`~/.gemini/antigravity-cli`. Cerne found no option to turn this off.

Status 0: success or help (for `models`, at least one runtime reported models, or the requested one did).
Status 1: operational failure (for `models`, no runtime reported models or the runtime does not exist).
Status 2: invalid usage.

## `cerne delegate <read|write> --pipeline <flow> --stage <stage> (--task <text> | --task-file <file>) [options]`

Runs one stage of a flow in the agent chosen for its role, waits for it to finish, and returns the result.
Usually the chat runs this command, but you can also run it. `read` and `write` must match the access of
the stage, shown by `cerne pipeline show`.

| Option | Use |
| --- | --- |
| `--pipeline <flow>`, `--stage <stage>` | Required; the stage to run |
| `--task <text>` or `--task-file <file>` | Exactly one of them, with up to 100,000 bytes |
| `--authorized requested` or `--authorized accepted` | Required for `write` and refused for `read`: you asked for the change, or accepted the proposal |
| `--demand <id>` | Continues a demand, with the id from an earlier result; without it, a new one starts |
| `--repo <name>` | Repository of the stage; optional when the workspace has exactly one, required with two or more (status 2 without it) |
| `--ref <path>` | File or directory from knowledge or the repository of the stage, without symbolic links; may repeat |
| `--timeout <minutes>` | From 1 to 240; 30 by default |

A demand groups the stages of one request and accepts at most two writes: the implementation and one
correction. A write that started and failed also counts. While a stage writes, no other stage runs in the
workspace; stages that only read can run together.

```sh
cerne delegate read --pipeline question --stage analyze --task 'Why does X happen?'
cerne delegate write --pipeline fix --stage implement --authorized requested --task 'Fix X.'
```

The result is JSON on stdout, including when the stage fails. Besides the flow, stage, role, runtime, model,
effort (`effort`, absent when the runtime does not receive it), and repository used, it has `id`, `demand`,
`status`, `duration_ms`, `result` (the answer, with up to 48,000 characters), `result_truncated`, `error`
(only on failure), `usage` (optional object with `input_tokens`, `cached_input_tokens` — part of
`input_tokens` — and `output_tokens`), `changes`, `violations`, and `limits` (what the runtime does not
guarantee). Input includes cached tokens for every tool. When the tool reports nothing — as with commands
added by `cerne runtime add` or a Codex stage interrupted before its end — `usage` is absent, which means
unknown, never zero. Cerne does not calculate price or measure the chat itself.

| `status` | Meaning |
| --- | --- |
| `completed` | The agent answered and the check found nothing forbidden |
| `failed` | The agent ended with an error or without an answer |
| `interrupted` | The command was interrupted |
| `timed-out` | The stage reached its time limit |
| `violation` | The check found something forbidden, whatever the answer |

A refusal uses stderr, with a code and no JSON, and no agent starts: for example, `role-unbound` (the role
has no runtime), `runtime-unavailable`, `runtime-blocked`, `workspace-busy`, or `retry-limit` (third write).
After a refusal or a stage that did not complete, stderr also tells the chat how to continue, for example
after a usage limit. A review stage receives the diff of the repository's uncommitted changes when it has up to
32,000 bytes, including the content of new files that `.gitignore` does not exclude.

After each stage, Cerne compares knowledge and every registered repository with their earlier state.
`changes` lists each file that was `changed`, `deleted`, or `discarded` (uncommitted content that no longer
exists). It is a violation to change files in a stage that only reads or outside the repository of the stage,
to commit, switch branches, stash, or stage files, to change Git references, configuration, or hooks, or to
push in a way that updates the local references. Edits you make during the stage are also compared. A
violation is reported, never reverted. **The check does not detect changes in files ignored by Git or in
files outside the registered repositories.**

**Audit:** each stage has a private record in `~/.cerne/audit`, with the workspace, flow, stage, role, access,
runtime, model, effort, repository, references, authorization, status, usage (when reported), changed files,
violations, the delegate's tool calls (the tool, the file, folder, or glob it touched, and the response size;
search patterns and shell commands are not recorded, and Codex stages record only the kind of each call),
and times. The task and the answer are never recorded. If the record cannot be created, the
agent does not start.

Status 0: completed or help. Status 1: refused, not completed, or with an unfinished audit record. Status 2:
invalid usage.

## `cerne agent` (experimental)

`cerne agent login` starts **Continue with ChatGPT** in a browser on this computer. Eligible requests use
your ChatGPT plan and share its usage limit with your other apps. Use `cerne agent models` to list available
models and the roles that use each one. `cerne agent logout` revokes the connection
when available and removes its tokens.

**The terminal view.** In a terminal, `cerne agent` writes the conversation into the terminal itself, so the mouse
wheel, selection and copy work as usual and the conversation stays when you leave. Your messages have a bar on the
left; each tool call of the main agent shows as `⏺ tool(argument)` with a one-line result under `⎿`; teams and
subagents show when they start and when they finish, with their calls, tokens and time; each answer ends with the
agent, the model, the time and the tokens. While something works, a line above the input says who works, for how long
and how many tokens it spent, with the running subagents and their last calls under it; during a flow the board
shows there too. Questions (tool and site approvals, the plan, flow pauses) open in their own box with numbered
options: `↑`/`↓` or the number, then `Enter`; while one is open, nothing you type reaches the conversation. `Enter`
sends; `Shift-Enter` (in terminals with the kitty keyboard protocol), `Alt-Enter`, `Ctrl-J` or a `\` at the end of
the line followed by `Enter` start a new line; the input grows up to a third of the window. `↑` and `↓` bring back
what you sent since you opened it. `/` lists the commands
and `?` the shortcuts. The commands: `/help`; `/status` (role, model, folder, session); `/usage` (tokens by agent,
cache, budget); `/model` lists the models and `/model SLUG` changes the main agent's model from the next message,
also on `--resume`; `/agents` shows the model and effort of each role and changes them; `/connect` connects ChatGPT or
a provider with an API key; `/teams` and `/flows` list the catalog; `/compact` summarizes the older conversation
before the next message; `/copy` copies the last answer through the terminal's clipboard (OSC 52); `/new` closes the
session and starts another with the next message; `/resume` lists recent sessions and `/resume ID` opens a
conversation (a team or flow session resumes with `cerne agent --resume ID`); `/board`, `/task STEP` and `/stop`
during a flow; `/exit`. `$NAME text` sends the installed skill NAME (`.agents/skills` of the project, then
`~/.agents/skills`, then the built-in `ponytail`) with your message, to any role; `$NAME` alone keeps it for the next message. `$` lists the skills,
and so does `/help`; an unknown `$name` in lower case is an error and does not reach the model. `--prompt '$NAME text'`
works too, in single quotes so the shell keeps the `$`. The session keeps the skill as sent, so `--resume` does not need the file. `Esc` or `Ctrl-C` interrupts the turn or refuses the open question; a second `Ctrl-C` exits.
Colors follow the terminal's theme and `NO_COLOR` turns them off. `--plain`, `--json`, `--prompt`, `TERM=dumb` or a
non-terminal keep the line-by-line text.

**The CEO.** Without `--role`, `--team` or `--flow`, `cerne agent` talks with the CEO, a built-in role that only reads
and proposes. For each request it answers directly, or calls `propose` with a team from the catalog for a bounded
task, or a flow (from the catalog, or composed when none fits) for work in steps, with a goal, checkable criteria
and the reason. A proposal is shown for approval: `[a]` approve, `[e]` adjust (your text goes back to the CEO, up to
5 revisions) or `[r]` reject. A team whose roles only read starts at once; a team that writes asks `[y/N]`. Without a
terminal the session pauses with `pause.reason: plan_approval` (exit 2) and `cerne agent --resume ID --approve-plan`
runs it; work that edits files then needs `--allow edit`, since nobody can approve its edits, or it stops with
`agent-approval-unavailable` and the proposal stays pending. The CEO never gets `edit_file`, `shell` or `delegate`; the approved team or flow does the work, with the
usual approvals. `--budget N` caps the session and the flow gets the smaller of it and the proposal's budget. JSON
results add `mode` (`answer`, `team` or `flow`) and, for team and flow, the `proposal`. Until spec 039 the default
was the single `assistant` agent; use `--role assistant` for it.

**Research, the Council and decisions.** Before proposing, the CEO can call `ask_research`: the built-in
`researcher` reads the code and, with `web_fetch`, public web pages, and returns a dossier of facts with sources,
what goes against them and the gaps, never a recommendation (up to 2 rounds per decision). `ask_council` gives a
dossier to the built-in `council` team (`pragmatist`, `skeptic`, `user-advocate`), one opinion each. `decide`
records the choice with the dossier and opinions it rests on; a proposal cites its decisions and the approved team
or flow receives them. Roles with `web: true` read pages with `web_fetch`; each host is asked once per session, and
without a terminal you allow hosts with `--allow-host HOST` (repeatable) or every host with `--allow-web`.
**Risk of `--allow-web`:** a model may then read any public host, a page can carry instructions written to steer it,
and a URL can carry text from the session to that host. Deliveries reach the CEO as data and nothing starts without
your approval, but prefer `--allow-host` when you know the hosts.

**During and after a flow the CEO proposed.** A composed flow also offers `[s]` approve and save, which writes it to
`~/.cerne/agent/flows/NAME.yaml` and never over an existing file; after three invalid compositions the CEO falls back
to `generic`. While the flow runs, type a message to talk with the CEO; it may propose an amendment to steps that
have not started, applied only if you answer `y`. When a task fails twice or is blocked, the CEO decides first
(retry once per step, or answer from what it read); every other pause is yours, and the CEO recommends an option. At
the end the CEO sums up what was delivered, what is open and what it recommends (`summary` and `decisions` in JSON).
`--resume` rebuilds the conversation, a pending proposal, the decisions and the board; a recorded proposal holds even
if the catalog changed, and a call cut off by a crash comes back to the CEO as interrupted.

`cerne agent` starts a conversation in a terminal. `cerne agent --prompt "task" --model SLUG` runs one task;
add `--json` for a structured result. Use `cerne agent sessions` to list sessions and
`cerne agent --resume ID` to continue one. `--repo NAME` selects a registered repository. Without it, the
repository you are in becomes the working directory; at the workspace root, the only repository, or the
root itself when there are several. Outside a workspace, the current directory is used.

Reading files needs no approval. Editing and shell commands ask in a terminal: `y` approves once, `a`
approves that tool for the session, and Enter or `n` refuses. A task run with `--prompt` cannot ask; use
`--allow edit,shell` to authorize those tools in advance. `--allow shell` permits shell commands that start
in the working directory but can access other paths with your user permissions. Use it only for tasks you trust. `--max-steps N` limits model
requests in a turn for each agent (1–200; default 50).

**Roles and subagents.** A role is a Markdown file with a short header: `description` (required), `access`
(`read`, `run` or `write`; default `read`) and `skills`, followed by the instructions. Cerne looks for roles in `.cerne/roles` (at the workspace root inside a
Cerne workspace), then in `~/.cerne/agent/roles`, then among the built-in `assistant`, `explorer` and
`reviewer`; the first match wins. `cerne agent roles [--json]` lists them and explains invalid files.
`--role NAME` starts the session in a role (default `assistant`); tools above the role's access are not
offered to the model.

**Always-active skills.** `cerne agent skills [--json]` lists the skills with their origin, size and whether they are
always active. `cerne agent skills --always NAME` puts a skill in the instructions of every agent with `access: write`,
in the conversation, in teams and as a subagent, in all projects; `--never NAME` takes it out. The choice is saved in
`~/.cerne/agent/skills.json` and applies from the next session; a resumed conversation keeps what it started with. The
skill goes with every request, so it costs its size in input tokens each time; the session start and `/status` show it.
A skill of the same name in the project wins over yours, and yours over the built-in one. None is always active by
default. The binary includes [`ponytail`](https://github.com/DietrichGebert/ponytail) 5.4.0, by DietrichGebert, unchanged
and with its MIT license; its `/ponytail` commands do not exist here: ask for another level in the conversation.

The agent can hand a task to a subagent with the `delegate` tool. The subagent sees only its role and the
task, never more access than the role, the caller or the request allows, and returns a summary of at most
8 KiB. Calls in one answer run in parallel. Approval questions show the role and level of the agent that
asks; `a` allows a tool only for that agent, while `--allow` applies to all of them. Ctrl-C stops every
agent. Limits per session: `--max-depth` (1–3, default 2), `--max-agents` working at once (1–16, default 4)
and `--subagent-timeout` (1m–2h, default 15m). A resumed session keeps its role and limits and marks
interrupted subagents without running them again.

**Teams.** A team is a YAML file with `description`, `capabilities`, `coordination` and its members:
`leader` (a `leader` role that delegates only to the team's `roles`), `single` (one role in `roles`) or
`script` (`steps`, each a `role` and an `instruction`, run in order, each seeing the previous result). An
optional `skills` list adds skills to every member. Teams come from `.cerne/teams`, then
`~/.cerne/agent/teams`, then the built-in `explore`, `plan`, `implement-review` and `review`; `cerne agent teams [--json]` lists them and explains
invalid files. `cerne agent --team NAME --prompt GOAL` runs a team with repeatable `--criteria` (up to 20) and
`--input` (up to 20). The team cannot change the task. The agent that closes the team calls `deliver` once
with a status (`completed`, `returned`, `blocked` or `failed`), a summary, artifacts, one piece of evidence
per criterion and open items. An invalid delivery is sent back up to two times, then the team fails.
`completed`, `returned` and `blocked` exit 0, `failed` exits 1. An agent can also call a team with
`delegate` and `team` in place of `role`. Resuming a team session shows its delivery, or `failed` if it was
interrupted, and does not run the team again.

Flows chain teams through steps. A flow is YAML (`name`, `version`, `description`, `when_to_use`, optional
`limits` with `returns` and `budget` in tokens, and up to 30 `steps`). Each step `requires` a capability,
names a `deliverable`, and may have `depends_on`, `returns_to` with `max_returns`, and `approval: user`.
Flows come from `.cerne/flows`, then `~/.cerne/agent/flows`, then the built-in `generic` (understand, plan,
execute, verify); `cerne agent flows [--json]` lists them and explains invalid files. A capability uses the
team bound with `cerne agent bind CAPABILITY TEAM`, else the only team that declares it; with several
candidates the terminal asks and saves the choice, and without a terminal the command exits 2 and names the
`bind` command. `bind --unset CAPABILITY` removes a choice and `bind --list [--json]` shows them; they are
kept in `~/.cerne/agent/bindings.json`.

`cerne agent --flow NAME --prompt GOAL` runs the flow: steps start when their dependencies are done, a step
may send work back to an earlier one, and the board is redrawn on stderr (one line per change without a
terminal). While it runs, `/board` shows the board, `/task STEP` shows a step's latest task, and `/stop`
stops the flow. The flow pauses when returns reach the limit, a step fails twice, a team is blocked, the
budget runs out, or a step waits for approval; the terminal asks with numbered options. Without a terminal
the flow ends `paused` and exits 2; `--resume ID` continues it, and `--approve STEP` and
`--retry-interrupted` answer approvals and interrupted writing steps ahead of time. `--budget N` sets the
token budget; the flow warns at 80%. Exit codes: 0 `completed` or stopped, 1 `failed`, 2 `paused`, 130
interrupted.

**Connecting in the conversation.** `/connect` lists ChatGPT, the providers with an API key and their state, and lets you
add another by name and URL. ChatGPT opens the browser and also shows the address; `Esc` stops the wait. A key you type
shows only as dots and is saved only when the provider accepts it; a refused key is asked
for again. The open conversation can use the new models at once.
Choosing a
connected provider lets you replace the key (or log in again) or remove the connection: Cerne first names the roles that
use it, and keeps their choices for when you connect it again. A key from an environment variable must be unset in your
shell. In a terminal with nothing connected, `cerne agent` starts in this menu, and after the first connection it asks for the
models of the roles. With `--plain` the same questions are numbered text. Outside a terminal, nothing connected still
ends with exit 4.

**API keys.** Besides ChatGPT, the agent can use providers reached with an API key.
`cerne agent connect nvidia` connects NVIDIA's OpenAI-compatible API; `cerne agent connect anthropic` connects the
Anthropic API (if the Anthropic SDK already finds credentials, such as `ANTHROPIC_AUTH_TOKEN` or an `ant auth login`
profile, they are used and no key is asked). `cerne agent connect NAME --base-url URL` adds any other
OpenAI-compatible provider; the URL must use `https`, except on `localhost` or `127.0.0.1`. The key is read without
echo in a terminal, or from one line of standard input, never from an argument; it is checked against the
provider's model list, or with a one-token request when that list is public, and saved in `~/.cerne/agent/keys/NAME` only when accepted. `NVIDIA_API_KEY`,
`ANTHROPIC_API_KEY` and `CERNE_<NAME>_API_KEY` (upper case, `-` as `_`), when set, win over the saved key. Keys never
reach the `shell` tool, the session log or the output. `cerne agent disconnect NAME` deletes what Cerne saved.

Choose a key provider's model as `PROVIDER:SLUG`, for example `--model nvidia:nvidia/nemotron-…` or
`cerne agent models --set anthropic:claude-sonnet-5-6 --role explorer`; a slug without a prefix is ChatGPT.
`cerne agent models` lists every connected provider and warns about one that fails without hiding the others.
ChatGPT is needed only when a model in use belongs to it. Anthropic requests use prompt caching, adaptive
reasoning when the model offers it, and the role's effort; `--json` results add `cache_read_input_tokens` and `cache_creation_input_tokens`, and `usage_known: false`
when a provider did not report usage. A refusal by the model ends with `agent-model-refused` (exit 1).

**A model per role.** Each role uses the model and effort you choose, in `/agents` or with
`cerne agent models --set SLUG --role NAME [--effort low|medium|high|default]`. `default` leaves the effort to the
provider; a model that does not take effort refuses the others. Cerne may recommend an effort, but never chooses for you.
A role without a model is asked for when it is needed; a script stops with `agent-role-without-model` (exit 2) and the
command to run. `--model SLUG [--effort LEVEL]` is for this session only: it serves the main agent and the roles without
a model. In `/agents`, the last option of the model list leaves the role without one, and the last option of the role list asks a model of your choice to recommend one for every role, from the providers you allow: a single request that
spends tokens and sends only the roles' names and descriptions and the list of models. You accept all, some or none.

Credentials and session logs are private files in `~/.cerne/agent`; they are removed by `cerne uninstall`.
Manage ChatGPT plan usage at https://chatgpt.com/settings/usage.

## `cerne uninstall [--dry-run|--yes]`

Removes Cerne from this computer: the hook and permissions in the chats, the skills installed for all
projects, `~/.cerne`, and the program, in this order. It shows the list and asks first; refusing exits with
status 0. `--dry-run` only shows the list, and `--yes` does not ask. Outside a terminal, one of them is
required.

Always kept: projects, skills Cerne did not install, skills you changed, and files in `~/.cerne` that Cerne
did not create. Your own flows and roles, and skills from another version of Cerne, are removed only if you
accept in the terminal. On Windows, or when `cerne` in `PATH` is a symbolic link, the program is left for
you. A failure exits with status 1 and keeps the program. A delegated stage cannot run this command.

## `cerne completion <bash|zsh>`

Prints a shell completion script to stdout that completes `cerne` 's subcommand names, plus the second
word of `config` (`set`/`get`/`unset`), `skill` (`install`), `workflow` (`setup`),
`triage` (`install`/`uninstall`/`on`/`off`/`accept`/`status`), `pipeline`
(`list`/`show`/`role`/`validate`), `runtime` (`list`/`models`/`set`/`unset`/`add`/`remove`/`block`/`unblock`),
and `delegate` (`read`/`write`). It also completes a third and, where applicable, fourth level at the remaining
closed-vocabulary points: `language` after `config set|get|unset`; the runtime
(`codex`/`claude`/`antigravity`) after `skill install`, and the skill name after that (depending on the
chosen runtime — `cerne-context`, `repo-polish`, and
`ponytail` for `codex`/`claude`; `repo-polish` and `ponytail` for `antigravity`);
and the runtime after
the `--runtime` flag in `workflow setup --runtime`. For triage, it suggests
`codex` and `claude` after `triage install|uninstall`; the built-in flows after `pipeline show`; the
built-in roles after `pipeline role` and `runtime set|unset`; and `codex`, `claude`, and `antigravity`
after `runtime models`, `runtime block|unblock`, and `runtime set <role>`. Your own flows and roles and declared runtimes
are not suggested, because completion does not read files. Other flags and free-form arguments (paths,
project names) are not completed. In zsh, the highlighted item in the suggestion menu shows a one-line
description in the invocation's effective language; bash has no per-item description in its completion
API. Load it for the current session with `eval "$(cerne completion bash)"` or `eval "$(cerne
completion zsh)"`; to persist it, append the same output to your shell's startup file (`~/.bashrc` or
`~/.zshrc`) yourself — Cerne never writes to that file. Does not require an initialized workspace. An
unsupported or missing shell fails as invalid usage with status 2.

<!-- END AUTO-GENERATED -->
