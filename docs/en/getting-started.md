# Getting started with Cerne

**English** · [Português (Brasil)](../pt-BR/getting-started.md) ·
[Español](../es/getting-started.md)

For Cerne v0.23.0 (manifest v3). [Suggest a correction](https://github.com/WilliamSampaio/cerne/issues/new).

Cerne keeps a project's specs, decisions, and AI instructions in a `knowledge` Git repository,
separate from its code repositories, so people and AI agents work from the same context
without mixing the two. The workspace root connects them and is not itself a Git repository. Cerne
never commits, pushes, publishes, or deploys your work.

## Install

You need Git in `PATH` and Linux, macOS, or Windows (with Go on Windows).

On Linux and macOS, install the latest standalone binary without Go:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
~/.local/bin/cerne --version
```

The installer writes only `~/.local/bin/cerne`, never uses `sudo`, and never edits shell profile
files. If `~/.local/bin` is not in `PATH`, add it yourself. For fixed versions or
manual installation, see [Installation](../../README.md#installation). To remove Cerne, see
[Uninstall](#uninstall).

To install with Go (required on Windows):

```sh
go install github.com/WilliamSampaio/cerne-cli/cmd/cerne@latest
cerne --version
```

Go places the binary in `GOBIN` or `GOPATH/bin`. Add that directory to `PATH` if `cerne` is not
found. CLI messages are in English by default; see [Language](../../README.md#language) to switch
to Brazilian Portuguese.

## Set up with `cerne setup`

Run `cerne setup` inside your project's Git repository (or in any folder for a new project):

```sh
cd my-app
cerne setup
```

The assistant checks what is installed and asks at most five questions, each with a suggestion you
can accept with Enter:

1. **Where the code is** — current repository, another path, clone an origin, or a new project.
2. **Where to create the workspace** — suggested next to your repository (`../my-app-workspace`).
3. **Which chat you talk to** — Claude Code or Codex.
4. **Who writes the code** — this chat, or another installed agent.
5. **Which specification workflow to use** — `Not now`, Spec Kit, or OpenSpec.

Nothing changes before you confirm the summary. Refusing, pressing Esc or Ctrl-C, or closing input
leaves every file untouched.

> **Privacy:** When an agent works on a stage, the task and the files it reads may be sent to its
> vendor. Cerne never commits or pushes; reviewing and committing changes is up to you.

## Open your chat and make your first request

When `cerne setup` finishes, it shows the command to open your chat at the workspace root, for
example:

```sh
cd ../my-app-workspace && claude
```

Always open the chat at the workspace root so it loads the workspace skills and triage.

- **Codex only:** open Codex, run `/hooks`, and approve the Cerne hook before sending a message.
  Codex ignores the hook until you approve it.

Ask for a change in plain words, such as: *"The discount is applied twice. Fix it."* The chat picks
a flow, runs read-only stages without asking, and asks for your approval before delegating a stage
that writes.

To turn triage off in this workspace or remove it from the chat:

```sh
cerne triage off
cerne triage uninstall claude
```

## Understand the layout

```text
my-app-workspace/
├── knowledge/
│   ├── .git/
│   ├── cerne.json
│   ├── README.md
│   ├── product/
│   ├── specs/
│   ├── decisions/
│   ├── policies/
│   └── runs/
└── my-app/
    └── .git/
```

`my-app/` appears with `--clone`, named after the origin. With `--source`, which the assistant uses for
your current repository, the code stays where it is; without either option, only `knowledge` exists.

Start with `knowledge/README.md`; it uses your effective language (`en` or `pt-BR`) and explains
the collections and boundaries. Work with `knowledge` and each code repository as separate Git repositories:
each has its own history, branches, and remotes. Never store credentials or secrets in either.

## Finish or update an existing workspace

Run `cerne setup` inside an existing workspace to see what is ready and only act on what is
missing or outdated:

- recording origins that are missing from the manifest or changed (`cerne link`);
- updating outdated Cerne skills in connected chats;
- reinstalling changed triage hooks;
- preparing a declared workflow, or adopting Spec Kit or OpenSpec when none is declared.

If everything is ready, `cerne setup` changes nothing.

## Step by step without the assistant

For scripts or automation, each step has a standalone command:

```sh
cerne init my-project --source ../my-app
cd my-project
cerne workflow setup --provider speckit --runtime claude
cerne skill install claude
cerne triage install claude
cerne runtime set implementer codex --workspace
```

Use `cerne init my-project` for an empty project, `--source <folder>` to link existing code, or
`--clone <origin>` to clone a remote repository.
Check the workspace anytime with `cerne`, `cerne status`, or `cerne doctor`.

## Restore an existing workspace

`cerne link`, `cerne init --source`, and `cerne init --clone` record each repository's origin in the
manifest, so the `knowledge` origin is enough. Cerne shows what it will clone and asks for
confirmation:

```sh
cerne restore git@host:org/knowledge.git
```

Repositories without an origin, or outside the workspace root, are listed at the end with the
`cerne link` command that registers them again.

Cerne creates a new destination and refuses to replace an existing one.

## Uninstall

```sh
cerne uninstall --dry-run
cerne uninstall
```

The first command only shows what would be removed and kept. The second shows the same list and asks
before changing anything. Cerne then removes, in this order:

1. its hook and permissions in Claude Code and Codex;
2. the skills it installed for all projects;
3. its settings and history in `~/.cerne`;
4. the program itself. On Windows, or if another tool installed it, Cerne shows the file for you to
   delete.

Your projects are never changed: `knowledge`, code, and workspace skills stay where they are. Skills you
changed are kept, and Cerne asks before deleting your own flows and roles. In scripts, use `--yes`,
which keeps them too.

If a step fails, the program stays, so you can fix the cause and run the command again.

Cerne leaves these for you:

- **Shell completion** you added to `~/.bashrc` or `~/.zshrc`.
- **Workspace skills** in `.claude/skills` and `.agents/skills`. You can delete the folders that contain
  `.cerne-install.json`.
- **Codex's record** of your hook approval, in `config.toml`, under `[hooks.state]`.

**Deleted the program by hand?** The chats keep calling a hook that no longer exists. Reinstall Cerne and
run `cerne uninstall`.

## Command details

See the [command reference](commands.md),
[exit codes](../../README.md#exit-codes-and-streams), and
[safety and privacy rules](safety.md). For recovery guidance, see
[troubleshooting](troubleshooting.md).
