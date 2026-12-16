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
Investigate how or why the project behaves.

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
`cerne setup` shows where to get them.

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
profiles. To remove Cerne completely, see
[Uninstall](docs/en/getting-started.md#uninstall). For manual installation, download the matching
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

Run this inside your project's Git repository, or in any folder for a new project:

```sh
cerne setup
```

The assistant asks at most five questions, each with a suggestion you accept with Enter: where the code
is, where to create the workspace, which chat you use, who writes the code, and whether to use a
specification workflow. It shows every change before asking for one confirmation, and ends with the
command that opens your chat. Your code repository is linked, not moved or changed.
[Getting started](docs/en/getting-started.md) goes from installation to your first request.

Run `cerne setup` again in an existing workspace to finish it or to update it after installing a new
Cerne version. `cerne` by itself shows the situation and the next step.

### What it creates

```text
my-app-workspace/
├── knowledge/        private Git repository
│   ├── cerne.json    identifies the project and its repositories
│   ├── product/  specs/  decisions/  policies/  runs/
│   └── README.md
└── source/           only without --source; otherwise your repository stays where it is
```

The repositories are independent, and the workspace root is not one. `knowledge/README.md` explains the
collections. Cerne does not create commits or remotes, and places a `.gitkeep` in each required directory
because Git does not track empty ones; you can remove it after adding content.

### Without the assistant

Each step is a command of its own, which also works in scripts:

```sh
cerne init my-project --source ../my-app     # or --clone <origin>, or neither for a new project
cd my-project
cerne workflow setup --provider speckit      # optional; or openspec
cerne skill install claude                   # or codex, antigravity
cerne triage install claude                  # or codex
cerne runtime set implementer codex --workspace
cerne doctor
```

See the [command reference](docs/en/commands.md) for the details of each one.

### Skills

Cerne installs its skills in the workspace, so they do not affect your other projects. With `--global`,
they apply to the whole machine. Beyond project context, `cerne-product-discovery` challenges an immature
idea before you specify it, and `cerne-git-workflow` inspects the repositories and asks for a separate
confirmation before the agent runs each branch, commit, push, or Pull Request. Two third-party skills come
along in pinned versions: [`repo-polish`](https://github.com/WilliamSampaio/repo-polish) and
[`ponytail`](https://github.com/DietrichGebert/ponytail), which changes how the agent writes code. See
[`cerne skill install`](docs/en/commands.md#cerne-skill-install-codexclaudeantigravity-cerne-contextcerne-product-discoverycerne-git-workflowrepo-polishponytail---global).

### Triage and delegation

In Claude Code or Codex, Cerne can classify what you ask and hand each stage of the work to the agent you
chose. `cerne setup` connects the chat; `cerne runtime set` changes who performs each role, and
`cerne triage status` shows the result.

`cerne runtime models` asks each tool which models it offers (see [`cerne runtime`](docs/en/commands.md#cerne-runtime-listmodelssetunsetaddremoveblockunblock) for details). When the chat has just found a
cause with evidence and you ask for a fix, it goes straight to implementation if the files have not
changed. At the end of a flow, it reports the tokens each delegated stage used (or says usage is
unknown). If an agent reaches its usage limit, the chat reports it and offers to take over that tool's
roles for the rest of the conversation without changing your configuration. To chat in Codex, use
`cerne triage install codex` and approve the hook with `/hooks`. Antigravity can also perform roles
through `agy`. Install it and sign in first. It was checked with real `agy` 1.5.31 on Linux; Windows
and macOS follow its documentation. See [your first
request](docs/en/getting-started.md#open-your-chat-and-make-your-first-request) for the complete steps.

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

In a terminal, every command uses the same symbols: `✓` ready, `!` attention, `✗` error, `–` absent, and `›`
for the next step. Color is never the only sign, and [`NO_COLOR`](https://no-color.org) (any non-empty
value) removes it. Redirected output (a pipe, a file, CI) has no styling and keeps a stable format, and
`--json` is never styled.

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
- `skill install` writes only to the nearest workspace or, with `--global`, to the agent profile. It validates the embedded official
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
internal/skillinstall/ installation of the Cerne skills in the workspace or on the machine
internal/prompt/    terminal questions with arrow keys or numbers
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

The current scope is guided setup, workspace creation from an empty, linked, or cloned source, optional workflow
bootstrap, validation, local status, source linking, opt-in product discovery for Codex and Claude,
and opt-in triage of requests made in Claude Code or Codex, with each stage delegated to a local
agent. Future work may add broader auditable agent coordination for documentation, implementation,
validation, and maintenance while remaining independent of specific AI models, agents, and
providers.

Cerne never commits, pushes, or opens pull requests itself. Remote hosting management, merge,
publication, deployment, and GUI are not part of the current CLI either.

## License

Cerne is distributed under the [MIT License](LICENSE).
