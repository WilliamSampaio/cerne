# Cerne

[![Tests](https://github.com/WilliamSampaio/cerne/actions/workflows/test.yml/badge.svg)](https://github.com/WilliamSampaio/cerne/actions/workflows/test.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**English** · [Português (Brasil)](README.pt-BR.md) · [Español](README.es.md)

[User documentation](docs/en/getting-started.md)

Cerne is an open-source CLI that keeps a project's private knowledge (product decisions,
specifications, policies) in one Git repository and its source code in others, so people and AI
coding agents work from the same context without mixing the two. From Claude Code or Codex, it can
also triage what you ask and hand each step to the agent you chose.

A Cerne workspace starts with two independent Git repositories and may register more code
repositories:

- **knowledge** — the project's intent, product information, specifications, decisions, policies,
  and execution records; normally private;
- **source** — the application's source code.

The name *Cerne* means “core”. The project starts with safe local workspace management and is
designed to evolve into a model- and vendor-independent harness for coordinating AI agents across
documentation, product, implementation, validation, and maintenance.

## Why Cerne?

Cerne is built on a few durable rules:

- your knowledge belongs to you and remains accessible as ordinary files and Git history;
- private knowledge and application code stay in separate repositories, and a workspace may
  associate more than one code repository;
- integrations belong behind adapters instead of leaking into the domain;
- automated work must be traceable and receive only the context it needs;
- push, merge, publication, deployment, and destructive operations require explicit approval;
- secrets and credentials must never be stored in managed repositories.

Cerne keeps your files local and does not host, publish, or deploy anything. It starts an AI agent
only through `cerne delegate`, for a role you linked to an agent installed on your machine; the task
and the files that agent reads may be sent to its provider. Only explicit `init --clone`, `restore`,
and `skill install` operations make Cerne itself contact a remote origin.

The first line of output confirms that Cerne created the workspace.

```console
$ cerne --lang en init example
Created workspace "example".
```

A flow lists the stages of a request and who performs each one. Until you choose an agent, the chat
itself does the work:

```console
$ cerne --lang en pipeline show question
Flow: question (built-in)
The user asks something that requires investigating the project to answer.

1. analyze: analyst, reads only, this chat
   An answer with evidence, and whether this is a question, a defect, an improvement or an idea

May propose next: fix, improvement, idea
...
```

## Requirements

- Git available in `PATH`;
- Go 1.26.5 or newer to build from source;
- Linux, Windows, or macOS.

Spec Kit's `specify` or OpenSpec's `openspec` executable is optional and required only when that
workflow is selected. Cerne never installs or updates either tool.
See [step 7 of the quick start](#7-add-a-specification-workflow-and-agent-skills-optional).

## Installation

On Linux and macOS, install the latest stable standalone binary without Go:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
~/.local/bin/cerne --version
```

If `~/.local/bin` is not in your `PATH`, add it before continuing; the next steps call `cerne`
directly.

Inspect the installer first with the same `curl` command without `| sh`. To install a fixed
version, use the release URL for that tag:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/download/vX.Y.Z/install.sh |
  sh -s -- --version vX.Y.Z
```

The installer writes only `~/.local/bin/cerne`, verifies release checksums before replacing a
regular file, refuses directory or symlink destinations, never uses `sudo`, and never edits shell
profiles. Remove it with `rm ~/.local/bin/cerne`. For manual installation, download the matching
archive and `checksums.txt` from the release, verify SHA-256, extract `cerne`, and place it on
`PATH`.

Install directly with Go instead:

```sh
go install github.com/WilliamSampaio/cerne-cli/cmd/cerne@latest
cerne --version
cerne --help
```

Go places the binary in `GOBIN`, or in `GOPATH/bin` when `GOBIN` is unset. Make sure that directory
is in `PATH`.

To build a development copy:

```sh
git clone https://github.com/WilliamSampaio/cerne.git
cd cerne
go build -o cerne ./cmd/cerne
./cerne --version
```

To install the current checkout for host-wide testing without depending on commits or the remote:

```sh
go install ./cmd/cerne
# or
make install-local
```

On Windows, the generated binary is `cerne.exe`.

## Language

Human-readable CLI output is available in English and Brazilian Portuguese. Save a preference or
override it for one invocation:

```sh
cerne config set language en
cerne --lang pt-BR doctor
CERNE_LANG=en cerne status
```

Precedence is `--lang`, `CERNE_LANG`, the saved preference, then `en`. Structured output, commands,
flags, identifiers, exit statuses, and version output are language-neutral.

## Quick start

### 1. Create a workspace

```sh
cerne init my-project
cd my-project
```

Cerne creates:

```text
my-project/
├── knowledge/
│   ├── .git/
│   ├── cerne.json
│   ├── README.md
│   ├── product/
│   ├── specs/
│   ├── decisions/
│   ├── policies/
│   └── runs/
└── source/
    └── .git/
```

Both repositories are local, independent, and initially have no commits or remotes. The workspace
root itself is not a Git repository.

`knowledge/README.md` uses the effective `en` or `pt-BR` language and explains the collections,
repository boundaries, and safe first commands without depending on a selected workflow or agent.

Because Git does not track empty directories, Cerne creates a `.gitkeep` file in each required
`knowledge` directory. You can remove it after adding content to that directory. Cerne does not
create commits automatically.

To start with an existing source, choose exactly one source mode:

```sh
cerne init my-project --source ../existing-application
cerne init my-project --clone https://host/organization/application.git
```

`--source` links a local non-bare Git worktree, resolves relative paths from the invocation
directory, and never creates an internal source or changes the external repository. `--clone`
accepts an existing local path, `file`, HTTPS, or SSH (including SCP-like syntax), performs a full
standard clone into internal `source`, and keeps the remote named `origin`. `--source` and
`--clone` are mutually exclusive.

### 2. Validate it

Run this from the workspace root:

```sh
cerne doctor
```

The report marks each check with `✓` (passed), `!` (warning), or `✗` (blocking error).

### 3. Inspect local Git state

```sh
cerne status
```

The command reports the branch, abbreviated commit, worktree state, staged files, modified files,
and untracked files for both repositories. Pending changes are information, not an error. The
report ends with the suggested next command (`cerne workflow setup` while the declared workflow is
not prepared, `cerne context --json` otherwise); Cerne never runs it for you.

### 4. Evaluate a product idea (optional)

Install `cerne-product-discovery` for Codex or Claude and use it before turning an immature idea
into a specification:

```sh
cerne skill install codex cerne-product-discovery
```

The skill challenges the problem, evidence, scope, and value without creating files by default. If
the idea becomes ready and Spec Kit is configured, it asks for fresh authorization before starting
`speckit-specify` with the discovery summary.

### 5. Coordinate an approved Git step (optional)

Install `cerne-git-workflow` with `cerne skill install <agent>`, then let the skill inspect first
and ask for a separate confirmation before the agent runs any Git effect:

```sh
cerne git inspect --runtime codex --task task-1 --json
```

Branch, commit, push, and Pull Request are separate agent-run steps. Cerne only provides the
sanitized snapshot (`state_id`, repositories, branches, remotes, and changed paths). Unsupported or destructive Git operations are refused by the skill. See
[the command reference](docs/en/commands.md) for the full JSON/audit contract.
The Cerne audit covers inspection only; native effect evidence belongs to the agent or harness.

### 6. Link an existing source repository (optional)

`init` already configures the empty `source` repository. Use `--replace` to point the manifest to
another local repository:

```sh
cerne link ../existing-application --replace
```

Only the manifest reference changes. Cerne never copies, moves, cleans, checks out, commits, or
deletes either source repository.

### 7. Add a specification workflow and agent skills (optional)

Cerne works without choosing a method or an agent: `init`, `status`, and `context` are enough to
keep the context out of the client's code and hand it to any agent. When you also want a
specification workflow or the official Cerne skills for an agent, use the options below.

To bootstrap an optional specification workflow during creation:

```sh
cerne init my-project --workflow speckit
cerne init my-project --workflow speckit --runtime codex
cerne init my-project --workflow openspec
cerne init my-project --clone https://host/organization/application.git --workflow speckit
```

Spec Kit keeps specifications in `knowledge/specs` and owns `knowledge/.specify`. OpenSpec keeps
them in `knowledge/openspec/specs` and owns `knowledge/openspec`; it does not create top-level
`knowledge/specs`. Common product, decision, policy, and run directories remain in both layouts.

If the executable is missing, `init` still succeeds, records the choice, and warns on stderr.
After installing it, run `cerne workflow setup` from anywhere inside the workspace. Setup is
idempotent; a ready layout is unchanged and a partial or nested-Git layout is refused.
When `--runtime codex` or `--runtime claude` is used with Spec Kit, Cerne also asks Spec Kit to create
the matching integration inside `knowledge` and writes small workspace-root bridge files in
`.agents/skills` or `.claude/skills`. Those bridge files point back to `knowledge` and contain no
private knowledge content, remotes, credentials, environment dumps, or absolute paths. For Codex to
discover these local skills, start the session from the Cerne workspace root; a session started
inside `source/` does not walk up to the workspace root because `source` is a separate Git
repository.

`--workflow` can be combined with `--source` or `--clone`.

To install Cerne and the optional skills for an agent in one step:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh |
  sh -s -- --runtime codex
```

`--runtime codex` and `--runtime claude` install every compatible official skill. `--runtime
antigravity` installs the Git workflow skill. All of them also receive the third-party skills
[`repo-polish`](https://github.com/WilliamSampaio/repo-polish) and
[`ponytail`](https://github.com/DietrichGebert/ponytail), downloaded in pinned versions. `ponytail`
changes how the agent writes code in all your projects, not only in Cerne workspaces; say `"stop
ponytail"` to turn it off in a conversation, or delete its folder to remove it (installing the portfolio
again brings it back). If Cerne is already installed, run `cerne skill install
<codex|claude|antigravity>` instead; see [`cerne
skill install`](docs/en/commands.md#cerne-skill-install-codexclaudeantigravity-cerne-contextcerne-product-discoverycerne-git-workflowrepo-polishponytail)
for details.

### 8. Triage requests and delegate to agents (optional)

From Claude Code or Codex, Cerne can classify what you ask and hand each stage of the work to the
agent you chose. With both installed and signed in, run this inside the workspace:

```sh
cerne triage install claude
cerne runtime models
cerne runtime set implementer codex
cerne triage status
```

`cerne runtime models` asks each tool which models it offers (see [`cerne runtime`](docs/en/commands.md#cerne-runtime-listmodelssetunsetaddremoveblockunblock) for details). Then open a new chat in the workspace root and ask for what you need. When the chat has just found a
cause with evidence and you ask for a fix, it goes straight to implementation if the files have not
changed. At the end of a flow, it reports the tokens each delegated stage used (or says usage is
unknown). If an agent reaches its usage limit, the chat reports it and offers to take over that tool's
roles for the rest of the conversation without changing your configuration. To chat in Codex, use
`cerne triage install codex` and approve the hook with `/hooks`. Antigravity can also perform roles
through `agy`. Install it and sign in first. It was checked with real `agy` 1.5.31 on Linux; Windows
and macOS follow its documentation. See [Delegate your first
request](docs/en/getting-started.md#delegate-your-first-request) for the complete steps.

## Manifest

`knowledge/cerne.json` identifies the project and locates its code repositories:

```json
{
  "name": "my-project",
  "version": 2,
  "repositories": [
    { "name": "source", "path": "../source", "primary": true }
  ]
}
```

`"primary": true` marks the main repository, always named `source`; additional repositories are
entries of the same list. Cerne stores a normalized relative path whenever the platforms and
locations allow it. Manifests without `version`, or with version 1, use the previous format: run
[`cerne migrate`](docs/en/commands.md#cerne-migrate) once to convert them.

An entry may also declare an `origin`, recorded only by an explicit `cerne origin set <name>`, so
that `cerne restore` can fetch the repositories on another machine. Anyone with access to the
knowledge repository can see it.

With a selected workflow, the manifest also contains `"workflow":{"provider":"speckit"}` or
`"workflow":{"provider":"openspec"}`. Installation state, tool versions, and local agent choice are
not stored in the manifest.

## Command reference

See the complete [Cerne command reference](docs/en/commands.md).

## Exit codes and streams

| Code | Meaning |
| --- | --- |
| `0` | Success, help, a healthy workspace, warnings only, or successfully collected pending status |
| `1` | Operational failure or a blocking `doctor` finding |
| `2` | Invalid command usage or invalid project name |

Normal output and help use stdout. Usage and operational failures use stderr. `doctor` reports,
including blocking findings, use stdout so the full diagnosis remains one stable stream.

`doctor` and `status` color their severity icon (`✓`/`!`/`✗`) when stdout is an interactive
terminal. Set [`NO_COLOR`](https://no-color.org) (any non-empty value) or redirect the output to
disable color; the icon stays, and `--json` output is never colored.

When stdout is an interactive terminal, `doctor`, `status`, and `context` also add a titled section
rule, a single value column aligned across the whole command, a bold section title, and dimmed
labels/paths; `cerne --version` shows a small "CERNE" banner. `NO_COLOR` only removes color, bold,
and dim — the rules and alignment stay. Redirecting output (a pipe, a file, CI) disables all of it
and keeps the output byte-for-byte identical to a version without this layout.

## Safety and privacy

- `doctor` and `status` are read-only.
- `link` updates only `knowledge/cerne.json` after all validations pass.
- Workflow setup uses fixed arguments, no shell, a reduced environment, a temporary provider
  HOME/profile, and disables OpenSpec telemetry. It receives no source path and does not log raw
  provider output. The provider is still a local executable: use only trusted installations.
- Clone uses fixed shell-free Git arguments, a protocol allowlist, private staging, and
  non-replacing promotion. The origin and raw Git output are excluded from Cerne output and audit,
  and cloning never writes the origin to the manifest; authentication remains external and Git retains the origin as remote `origin`.
- `restore` keeps its audit under the user's private `~/.cerne/audit`, validates both repository
  boundaries, and uses identity-checked rollback with non-replacing promotion. Origins declared in
  the manifest are shown and used only after confirmation or with `--use-declared-origins`.
- `origin set` is the only command that writes an origin to the manifest. It accepts only `https` and
  `ssh` without credentials, query, or fragment, and never prints the URL.
- `skill install` writes only to the authorized agent profile, validates the embedded official
  package before copying, and refuses unknown destination content. The third-party skills
  (`repo-polish` and `ponytail`) are downloaded without credentials and installed only if they match the
  pinned content.
- `triage` and `delegate` keep your choices only on your machine, in `~/.cerne`, never in the managed
  repositories. The task and the files an agent reads may be sent to its provider;
  `cerne runtime block` prevents an agent in a workspace.
- After each delegated stage, Cerne compares knowledge and every registered repository with their
  earlier state and reports what is forbidden, without reverting it. It does not detect changes in
  files ignored by Git or outside those repositories. The audit in `~/.cerne/audit` never contains
  the task or the answer, and no agent starts without it.
- A failed attempt preserves the base workspace and audit, removing only a newly created
  provider-owned root.
- Git inspection disables optional locks and terminal prompts and removes redirecting `GIT_*`
  variables from child processes.
- Only explicit `init --clone`, `restore`, or `skill install` may contact an origin; only the first two
  may use externally configured credentials.
- Do not place tokens, passwords, private keys, or other secrets in either managed repository.

## Technical design

The codebase keeps responsibilities small and explicit:

```text
cmd/cerne/          command parsing, terminal output, and exit codes
internal/workspace/ domain rules and workspace operations
internal/gitexec/   adapter for the local Git executable
internal/filecheck/ cross-platform permission checks
internal/workflowexec/ adapters for optional local workflow executables
internal/skillinstall/ explicit global installation of official skills
internal/delegation/ flows, roles, local choices, checks, and audit of delegated stages
internal/runtimeexec/ adapters that run the agents and apply the limits each one offers
internal/chathook/  triage hook in the Claude Code and Codex configuration
```

The implementation prefers the Go standard library. Platform-specific filesystem behavior is
isolated with build tags. CI runs the test suite on Linux, Windows, and macOS. Domain behavior is
separate from terminal rendering so it can be reused by future interfaces.

## Development

```sh
go build -o cerne ./cmd/cerne
go install ./cmd/cerne
go test ./...
go test -count=1 ./...
go vet ./...
gofmt -w <changed-go-files>
```

Equivalent shortcuts are available through `make build`, `make install-local`, `make test`,
`make test-fresh`, `make vet`, `make fmt`, and `make check`. Use `make install-path` to show where
`make install-local` makes the executable available. To install somewhere else, set `GOBIN`, for
example `GOBIN=/tmp/bin make install-local`.

Tests use Go's `testing` package, temporary directories, and local Git repositories only. They do
not require network access or credentials.

## Contributing

Contributions are welcome:

1. Open an issue or discuss the intended behavior before a large change.
2. Create a focused branch and keep domain rules out of terminal rendering.
3. Add or update a test that fails without the behavior change.
4. Run `gofmt`, `go vet ./...`, and `go test -count=1 ./...`.
5. Open a pull request describing the intent, linked issue, validation
   commands, and any CLI compatibility impact.

Use short Conventional Commit-style subjects such as `feat: add command` or `fix: preserve manifest`.

For questions and bug reports, [open an issue](https://github.com/WilliamSampaio/cerne/issues/new).

Release history is documented in [CHANGELOG.md](CHANGELOG.md).

## Roadmap and scope

The current scope is workspace creation from an empty, linked, or cloned source, optional workflow
bootstrap, validation, local status, source linking, opt-in product discovery for Codex and Claude,
and opt-in triage of requests made in Claude Code or Codex, with each stage delegated to a local
agent. Future work may add broader auditable agent coordination for documentation, implementation,
validation, and maintenance while remaining independent of specific AI models, agents, and
providers.

Cerne never commits, pushes, or opens pull requests itself. Remote hosting management, merge,
publication, deployment, and GUI are not part of the current CLI either.

## License

Cerne is distributed under the [MIT License](LICENSE).
