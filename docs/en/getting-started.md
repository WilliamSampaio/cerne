# Getting started with Cerne

**English** · [Português (Brasil)](../pt-BR/getting-started.md) ·
[Español](../es/getting-started.md)

For Cerne v0.17.0 (manifest v2). [Suggest a correction](https://github.com/WilliamSampaio/cerne/issues/new).

Cerne manages a software workspace containing two independent Git repositories:

- `knowledge` stores product context, decisions, policies, and execution records. It is normally
  private.
- `source` stores the application source code.

The workspace root connects these repositories but is not itself a Git repository. Cerne does not
commit, push, publish, or deploy your work.

## Before you begin

You need Git in `PATH` and Linux, Windows, or macOS.

On Linux and macOS, install the latest stable standalone binary without Go:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
~/.local/bin/cerne --version
```

To inspect the installer first:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh
```

Install a fixed version:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/download/vX.Y.Z/install.sh |
  sh -s -- --version vX.Y.Z
```

The installer writes only `~/.local/bin/cerne`, never uses `sudo`, and never edits shell profile
files. If `~/.local/bin` is not in `PATH`, add it yourself. Remove Cerne with:

```sh
rm ~/.local/bin/cerne
```

For manual installation, download the matching archive and `checksums.txt` from the GitHub release,
verify the SHA-256 checksum, extract `cerne`, and place it in a directory on `PATH`.

To install Cerne with Go instead:

```sh
go install github.com/WilliamSampaio/cerne-cli/cmd/cerne@latest
cerne --version
```

Go installs the binary in `GOBIN`, or `GOPATH/bin` when `GOBIN` is unset. Add that directory to
`PATH` if the `cerne` command is not found.

## Create your workspace

Choose the command that matches where your source code is now:

| Starting point | Command | What happens |
| --- | --- | --- |
| New project | `cerne init my-project` | Creates empty `knowledge` and `source` repositories. |
| Existing local repository | `cerne init my-project --source ../my-app` | Links the repository without moving or changing it. |
| Existing remote repository | `cerne init my-project --clone git@host:org/my-app.git` | Clones it into the workspace as `source`. |

Then enter the workspace and check it:

```sh
cd my-project
cerne doctor
cerne status
cerne context
```

`doctor` validates the workspace structure and security boundaries. `status` summarizes local Git
state for both repositories and ends with the suggested next command. `context` shows the paths and
optional workflow detected by Cerne. These commands are read-only. CLI messages are in English by
default; see [Language](../../README.md#language) to switch to Brazilian Portuguese.

## Understand the layout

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

Start with `knowledge/README.md`; it uses the effective `en` or `pt-BR` language and explains the
collections, repository boundaries, and safe inspection commands without depending on a workflow or agent.

Work with `knowledge` and `source` as separate repositories: each has its own history, branches,
commits, and remotes. Do not store credentials or secrets in either repository.

## Optional workflow

You can prepare a supported specification workflow while creating the workspace:

```sh
cerne init my-project --workflow speckit
cerne init my-project --workflow openspec
```

Cerne uses an existing local `specify` or `openspec` installation; it never installs or updates
these tools. If the executable is unavailable during creation, install it separately and then run:

```sh
cerne workflow setup
```

To also install the optional Cerne skills for an agent, use the installer with `--runtime`:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh |
  sh -s -- --runtime codex
```

`--runtime codex` and `--runtime claude` install every compatible official skill; `--runtime
antigravity` installs the Git workflow skill. All of them also receive the third-party skill
[`repo-polish`](https://github.com/WilliamSampaio/repo-polish), downloaded in a pinned version. If
Cerne is already installed, run `cerne skill install <codex|claude|antigravity>` instead.

## Restore an existing workspace

If the manifest [declares the origins](commands.md#cerne-origin-setunset-name) of the code repositories,
the knowledge origin is enough. Cerne shows what it will clone and asks for confirmation:

```sh
cerne restore git@host:org/knowledge.git
```

To declare them beforehand, run `cerne origin set source` in the workspace, then commit and push the
knowledge repository. Without a declared origin, provide a source origin or a local source:

```sh
cerne restore git@host:org/knowledge.git --clone git@host:org/source.git
cerne restore ../knowledge.git --source ../existing-source
```

Cerne creates a new destination and refuses to replace an existing one.

## Delegate your first request

From Claude Code or Codex, Cerne can classify what you ask and hand each stage of the work to the agent
you chose. This is optional. You need:

- `cerne` in `PATH`: `cerne --version` must work without the full path;
- the tool you chat in, Claude Code or Codex, and the agent that will do the work, both installed and
  signed in;
- a [workspace](#create-your-workspace) whose `source` already has the code to be corrected.

**Before you start:** the task and the files an agent reads may be sent to the vendor of that agent.
Cerne never commits or pushes; reviewing and committing the result is up to you.

Run the commands in the root of the workspace:

1. Install triage in the tool you chat in. For Codex, use `codex` instead of `claude`:

   ```sh
   cerne triage install claude
   ```

2. Only in Codex, open it, run `/hooks`, and approve the Cerne hook. Codex ignores it until then.

3. Choose who implements, then check:

   ```sh
   cerne runtime set implementer codex
   cerne runtime list
   ```

   The agent must appear as `available`. This means that its command was found, not that you are signed
   in. A role without a runtime is performed by the chat itself. `claude` and `antigravity` can also be
   chosen; Antigravity runs `agy`. Install it and sign in first. It was checked with real `agy` 1.5.31
   on Linux; Windows and macOS follow its documentation. Add `--model` to choose the model and
   `--effort` to choose the effort level.

4. Open a new chat in the root of the workspace and ask for a correction in plain words, for example: "The
   discount is applied twice. Fix it." The chat says which flow it chose and asks for your approval before
   delegating a stage that writes.

5. Check when triage last acted in each chat and who performs each role:

   ```sh
   cerne triage status
   ```

6. To stop, turn triage off in this workspace, or remove it from the chat with `claude` or `codex`:

   ```sh
   cerne triage off
   cerne triage uninstall claude
   ```

On Linux, installing `bwrap` and `socat` adds a sandbox when Claude writes. This additional protection is
optional.

To choose other roles and models or create your own flows, see
[`cerne triage`](commands.md#cerne-triage-install-claudecodexuninstall-claudecodexonoffacceptstatus) and
the commands after it. If something does not work, see
[troubleshooting](troubleshooting.md#triage-is-installed-in-codex-but-has-never-acted).

## Command details

See the [command reference](commands.md),
[exit codes](../../README.md#exit-codes-and-streams), and
[safety and privacy rules](../../README.md#safety-and-privacy). For recovery guidance, see
[troubleshooting](troubleshooting.md).
