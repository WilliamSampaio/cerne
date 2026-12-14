# Command reference

**English** · [Português (Brasil)](../pt-BR/commands.md) · [Español](../es/commands.md)

[Getting started](getting-started.md) · [Troubleshooting](troubleshooting.md)

Cerne supports English and Brazilian Portuguese for human-readable output. Run
`cerne <command> --help` for the complete contract implemented by your installed version.

<!-- AUTO-GENERATED: keep synchronized with cmd/cerne/ and the CLI contracts. -->

## Standalone installer

Linux and macOS releases publish `install.sh`, `checksums.txt`, and binary archives for `amd64` and
`arm64`. The installer accepts `--version <version>`, `--runtime <codex|claude|gemini>`, and `--help`.
It installs only `~/.local/bin/cerne`, verifies SHA-256 and the binary-reported version before
promotion, refuses directory or symlink destinations, never uses `sudo`, and never edits shell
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

## `cerne init <project-name> [--source ... | --clone ...] [--workflow ... [--runtime ...]]`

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

`--source` validates and links an existing local worktree without modifying it. `--clone` rejects
HTTP, `git://`, `ext::`, unknown helpers, option-like inputs, embedded credentials, queries, and
fragments before Git runs. Authentication, redirects, and checkout filters remain Git behavior;
Cerne disables controllable prompts, but external helpers may still fail or behave outside the
CLI's portable control. Clone adds no depth, branch, submodule, LFS, push, or extra fetch. Either
source option can be combined with `--workflow`; source and clone remain mutually exclusive.

Every started clone first creates a redacted `knowledge/runs/source-clone.json`. A pre-clone failure
rolls back the attempt. A later failure preserves knowledge and the audit, removes only Cerne's
private staging, and reports an incomplete workspace. Promotion never replaces a concurrent source;
if final audit writing fails after promotion, the valid source remains.

## `cerne restore <knowledge-origin> [--source <path> | --clone <source-origin>] [--use-declared-origins]`

Clones knowledge, reads the workspace name from `cerne.json`, then either clones source to the
manifest's portable path or links an existing local non-bare Git root without modifying it. The
destination must be absent. Existing, concurrent, overlapping, symlinked, partial, unknown-workflow,
or non-independent layouts are rejected and never replaced. A declared ready or pending workflow is
preserved but never executed.

Each valid attempt starts one private, redacted record in `~/.cerne/audit` before Git. Origins,
credentials, Git output, arguments, environment, and absolute repository paths are excluded. Clone
authentication and redirects remain external Git behavior. Failure rolls back only artifacts whose
identity still belongs to the attempt; retrying the command is the supported recovery—there is no
resume mode. Success/help use stdout and status `0`, operational failures, including
an invalid origin in the manifest, use stderr/status `1`, and invalid usage or an invalid origin in the
arguments uses stderr/status `2`. Restore authorizes only the stated or confirmed clone(s)
or local inspection: no workflow setup, agent, push, merge, extra fetch, submodule, install, publish, or deploy.

```sh
cerne restore git@host:org/knowledge.git
cerne restore git@host:org/knowledge.git --use-declared-origins
cerne restore ../knowledge.git --clone ../source.git
cerne restore git@host:org/knowledge.git --source ../existing-source
```

Without `--source` or `--clone`, restore uses the origins declared in the manifest with
[`cerne origin set`](#cerne-origin-setunset-name). Before the first clone of code it prints each
repository's name, origin, and destination on stderr and asks for confirmation. Only `y`, `yes`, `s`,
or `sim` authorizes it; any other answer, end of input, or interruption at the prompt cancels and rolls back.

| Options | `source` | Additional repositories with an origin |
| --- | --- | --- |
| None, in a terminal | Declared origin, after confirmation | Cloned after the same confirmation |
| None, without a terminal | Invalid usage, status `2` | Not accessed |
| `--use-declared-origins` | Declared origin, no prompt | Cloned |
| `--source` or `--clone` | The given choice | Not cloned |
| `--source` or `--clone`, with `--use-declared-origins` | The given choice | Cloned |

Declared origins must be `https` or `ssh` without credentials, query, or fragment. If any clone fails,
the whole restore is rolled back. Additional repositories that were not obtained are listed at the end
with the `cerne link` command that registers them again. Knowledge whose manifest still uses the
previous format is refused; see [troubleshooting](troubleshooting.md#the-manifest-uses-the-previous-format).

## `cerne skill install <codex|claude|gemini> [cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish]`

Without a skill argument, installs the whole compatible portfolio for the current user's agent
profile. Codex and Claude receive `cerne-context`, `cerne-product-discovery`, and
`cerne-git-workflow`; Gemini receives `cerne-git-workflow`. Every agent also receives the
third-party skill `repo-polish`. With a skill argument, installs exactly that skill. Destinations are
`~/.codex/skills/<skill>`, `~/.claude/skills/<skill>`, or `~/.gemini/skills/<skill>`.

`cerne-product-discovery` critically evaluates product and feature ideas without creating files or
starting a workflow by default. When an idea is ready and Spec Kit is configured, it asks for fresh
authorization before handing the minimum discovery summary to `speckit-specify`. The skill is not
available for Gemini in this version because the Cerne Spec Kit bridge supports Codex and Claude.

[`repo-polish`](https://github.com/WilliamSampaio/repo-polish) (version 0.1.2, MIT) reviews how a GitHub repository presents itself. It is not
embedded: Cerne downloads it with Git, without using credentials, and installs it only when the
content matches the revision and integrity pinned in this Cerne version. No file from the skill runs
during installation. Cerne never looks for newer versions; a new pinned version arrives with a new
Cerne release. Using the skill requires Python 3.11+, Git, and internet access.

If you already have `repo-polish`, Cerne compares the `metadata.version` of your copy with the pinned
version. It looks in the agent profile, following symbolic links, and for Codex and Gemini also in
`~/.agents/skills`, which both read. With the same version or a newer one, Cerne uses your copy,
downloads nothing, and returns status `0`. An older copy, or one without a readable version, is left
untouched and handled as a failure, as described below. Cerne does not verify or update copies it did
not install.

When the whole portfolio is requested, `repo-polish` is installed last. If it cannot be downloaded,
fails the integrity check, or finds an existing copy it cannot use, the official skills stay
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

## `cerne git inspect`

Provides the safe Git inspection surface used by `cerne-git-workflow`. Cerne does not execute Git
effects; the agent uses the inspected data and asks for confirmation before branch, commit, push,
or Pull Request work.

```sh
cerne git inspect --runtime codex --task task-1 --json
```

`inspect` is read-only and returns schema version 1 with a deterministic `state_id`, sanitized
remotes, local branches, changed literal paths, and a private audit id. Branch, commit, push, and
Pull Request commands are intentionally not available through Cerne; unsupported or destructive Git
operations remain out of scope for the skill.

JSON success returns stdout/status `0`; an invalid workspace snapshot returns stdout/status `1`;
invalid usage returns stderr/status `2`. Private audit records under `~/.cerne/audit` cover only
`inspect` and exclude conversations, Git output, remote URLs, tokens, file contents, PR body, and
raw errors. Execution evidence belongs to the agent or harness, not to the Cerne audit.

## `cerne workflow setup [--runtime codex|claude]`

Locates the nearest ancestor workspace and materializes the provider declared in its manifest. It
does not accept a provider, path, or force option. With `--runtime`, the declared workflow must be
Spec Kit and Cerne prepares or refreshes the workspace-root discovery bridge for the selected local
agent. Each real provider or agent-integration subprocess creates one redacted JSON audit record in
`knowledge/runs`; no audit is created for a missing executable or ready layout without agent setup.
For Codex to discover the bridge in `.agents/skills`, start the session at the Cerne workspace root,
not inside `source/`.

## `cerne context [--json] [--repo <name>]...`

Locates the nearest ancestor workspace and reports canonical paths for workspace, knowledge,
product, specs, decisions, policies, source, and the declared workflow. `--json` emits stable
schema version 1 for skills and scripts. Healthy and warning reports return `0`; structurally
invalid reports remain valid output and return `1`; invalid usage returns `2` on stderr.

The command reads only structural metadata. It does not read repository content or agent files,
run Git or workflow providers, inspect remotes or executables, access the network, or create audit,
cache, instruction, or manifest changes.

```sh
cerne context
cerne context --json
```


Registered additional repositories appear under `repositories`, each with `name`, `path`,
`inside_workspace` and `selected`. Listing is not delivering: by default every entry comes with
`"selected": false`. `--repo <name>` is repeatable and marks the repositories that make up the
task's scope. An unregistered name fails the whole report rather than producing a partial context.
The field is omitted when no repository is registered.

## `cerne doctor`

Performs ten read-only checks from the workspace root: manifest readability, both repository
directories, Git independence, versioning isolation, manifest paths, required knowledge
directories, Git availability, permissions, and manifest version. A declared workflow adds a check
for ready, pending, unavailable, unknown, partial, or nested-Git state. It never repairs the workspace.

## `cerne status`

Locates the nearest workspace from the current directory and reads both repositories. It recognizes
clean and pending worktrees, detached HEAD, and repositories without commits. It does not fetch or
compare with remotes.

The report ends with `Next command:` and the suggested command, which is never run:
`cerne workflow setup` when the declared workflow is not prepared yet, and `cerne context --json`
otherwise. It uses the same workflow state that `cerne context --json` reports.

## `cerne link <path> [--as <name>] [--replace]`

Links a local non-bare Git repository with a worktree as `source`. Relative and absolute paths are
accepted, including valid Git worktrees. Knowledge and source must be distinct and must not be
dangerously nested. Replacing a different configured source requires `--replace`; linking the same
source succeeds without rewriting the manifest. Manifest replacement is atomic.
Switching the source, or an additional repository, to another repository removes the declared origin of
the previous one.


With `--as <name>`, the repository is registered as an **additional repository** of the workspace,
alongside the `source`, instead of replacing it. The name is unique in the workspace, follows the
same rule as the project name (1 to 255 ASCII characters, starting with a letter or digit, allowing
dot, hyphen and underscore), and cannot be `source` or `knowledge`. Registering the same name with
the same path completes without rewriting the manifest; a different path requires `--replace`, which
preserves the entry's position in the list. The candidate must not share Git history with knowledge,
with the `source`, or with another registered repository — which is why a worktree of an already
registered repository is refused. No file in the linked repository is created, changed or removed,
and no remote is accessed.

Status 0: registered, unchanged, or help. Status 1: operational failure. Status 2: invalid usage.

## `cerne unlink <name>`

Removes an additional repository from the workspace manifest. It changes only
`knowledge/cerne.json`: it does not delete, move or modify the repository on disk, and does not
access remotes. It also works on a broken link — that is how a registration whose directory is gone
gets cleaned up. `source` and `knowledge` are refused, being workspace-owned repositories; use
`cerne link` to change the source.

Status 0: removed or help. Status 1: unregistered name, reserved name, or write failure.
Status 2: invalid usage.

## `cerne origin <set|unset> <name>`

Declares or removes the Git origin of a registered repository in `knowledge/cerne.json`, so that
`cerne restore` can clone it on another machine. Use `source` for the main repository or the name of an
additional one. `set` reads the URL of the `origin` remote from the repository's local Git
configuration; it must be a single `https` or `ssh` URL without credentials, query, or fragment, and
local paths are refused. `unset` does not require the repository to exist on disk.

The origin is visible to anyone with access to the knowledge repository and, once committed, stays in
its Git history even after `unset`. The command never prints the URL, accesses the network, changes the
repository, or creates a commit.

```sh
cerne origin set source
cerne origin unset frontend
```

Status 0: updated, unchanged, or help. Status 1: operational failure. Status 2: invalid usage.

## `cerne migrate`

Converts the manifest of the current workspace from the previous format, with a separate `source`
field, to format 2, where every code repository is an entry of `repositories`. It changes only
`knowledge/cerne.json`, atomically, preserving paths, order, and unknown fields. The code repositories
do not need to exist on disk, and Git and the network are not used. Running it again changes nothing.
Review and commit the result in the knowledge repository. Cerne 0.15.1 and earlier cannot read format 2.

Every other command that reads the manifest refuses the previous format and points to `cerne migrate`.

Status 0: converted, unchanged, or help. Status 1: operational failure. Status 2: invalid usage.

## `cerne completion <bash|zsh>`

Prints a shell completion script to stdout that completes `cerne`'s subcommand names, plus the
second word of `config` (`set`/`get`/`unset`), `skill` (`install`), `workflow` (`setup`), `git`
(`inspect`), and `origin` (`set`/`unset`). After `origin set` or `origin unset`, it suggests only
`source` (the main repository). It also completes a third and, where applicable, fourth level at the remaining
closed-vocabulary points: `language` after `config set|get|unset`; the runtime
(`codex`/`claude`/`gemini`) after `skill install`, and the skill name after that (depending on the
chosen runtime — `cerne-context`, `cerne-product-discovery`, `cerne-git-workflow`, and `repo-polish`
for `codex`/`claude`; `cerne-git-workflow` and `repo-polish` for `gemini`); and the runtime after the `--runtime`
flag in `workflow setup --runtime` and `git inspect --runtime`. Other flags and free-form arguments
(paths, project names) are not completed. In zsh, the highlighted item in the suggestion menu shows
a one-line description in the invocation's effective language; bash has no per-item description in
its completion API. Load it for the current session with `eval "$(cerne completion bash)"` or
`eval "$(cerne completion zsh)"`; to persist it, append the same output to your shell's startup
file (`~/.bashrc` or `~/.zshrc`) yourself — Cerne never writes to that file. Does not require an
initialized workspace. An unsupported or missing shell fails as invalid usage with status 2.

<!-- END AUTO-GENERATED -->
