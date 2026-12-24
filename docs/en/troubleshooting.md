# Troubleshooting

**English** · [Português (Brasil)](../pt-BR/troubleshooting.md) ·
[Español](../es/troubleshooting.md)

[Getting started](getting-started.md) · [Commands](commands.md)

Cerne prints errors and their suggested `correction:` to stderr. Follow that correction first.
Messages are quoted below in English, the default language; in Brazilian Portuguese they start with
`erro:` and `correção:`.

## `cerne` or Git is not found

If your shell cannot find `cerne`, add Go's `GOBIN` or `GOPATH/bin` directory to `PATH`. Confirm the
installation with:

```sh
cerne --version
```

For `error: Git is unavailable`, install Git and make sure `git --version` works in the same shell.

## `cerne setup` needs a terminal

The assistant asks questions, so it is refused in scripts, pipes, and CI. Use the commands listed in the
message, described in [step by step without the assistant](getting-started.md#step-by-step-without-the-assistant).

## `cerne setup` says that cerne is not in `PATH`

The chat calls `cerne` on every message, so triage needs it in `PATH`. Add the folder shown in the message to
your shell startup file, open a new terminal, and run `cerne setup` again.

## Workspace not found

`error: Cerne workspace not found` means the current directory is not inside a workspace that
contains `knowledge/cerne.json`. Enter the workspace before running `status`, `context`, `link`, or
`workflow setup`. If you do not have one yet, the correction shows how to get it: create it with
`cerne init <project-name>` or restore it on this machine with
`cerne restore <knowledge-origin>`.

`cerne doctor` is different: run it from the workspace root.

```sh
cd my-project
cerne doctor
cerne context
```

If `knowledge/cerne.json` was removed or damaged, restore it from the knowledge repository before
continuing.

## `init` refuses the destination

Cerne never replaces existing content. Use a project name whose destination does not exist or is an
empty regular directory. Inspect the directory yourself before removing anything.

An existing local application should be linked instead of used as the destination:

```sh
cerne init my-project --source ../existing-application
```

## A local repository is rejected

The path passed to `--source` or `link` must be the root of an existing, non-bare Git repository
with a working tree. It must be independent from `knowledge` and must not overlap protected
workspace paths.

```sh
git -C ../existing-application status
cerne link ../existing-application
```

Inside the workspace, the folder must sit at the root and carry the repository's name. Use `--replace`
only when another folder is already registered under the same name. It replaces the manifest entry,
not either repository.

## Workflow setup is pending or fails

If `init` reports a missing `specify` or `openspec` executable, the workspace was still created.
Install the selected provider separately and run this inside the workspace:

```sh
cerne workflow setup
```

For `invalid or partial workflow layout`, do not rerun setup repeatedly. Inspect and repair
the partial provider-owned directory, then run `cerne doctor` before trying again.

## A clone leaves an incomplete workspace

A failure after cloning starts may preserve `knowledge` and its redacted audit while leaving the
workspace incomplete. Inspect the record first:

```text
knowledge/runs/source-clone.json
```

Then either link a valid local repository with `cerne link` or remove the incomplete workspace manually after
confirming it contains nothing you need. `init` has no resume mode.

## Updating projects from an older version

Install the new version, then run this at the root of each project:

```sh
cerne setup
```

It shows what is outdated and updates it after you confirm. If the manifest still uses an old format, `cerne setup`
says so and points to the section below; it does not convert it.

## The manifest uses an old format

Commands that report `manifest uses a format older than 3` need `knowledge/cerne.json` rewritten by
hand, once. Cerne 0.23.0 no longer converts it. Format 3 lists every code repository in
`repositories`, with `version` set to `3`:

```json
{
  "name": "my-project",
  "version": 3,
  "repositories": [
    { "name": "api", "origin": "git@host:org/api.git" },
    { "name": "docs", "path": "../../shared/docs" }
  ]
}
```

- `name` is the folder `<root>/<name>`. Move or rename the folder of the former `source` to match, or
  keep it where it is and declare `path`.
- `path` exists only for folders outside the workspace root.
- `origin` is optional; `cerne link <folder>` records it from the `origin` remote.
- Remove `primary` and the top-level `source` field; Cerne refuses unknown fields and names the one it found.

Then run `cerne doctor`, and review and commit `cerne.json` in the knowledge repository. Everyone in
that workspace needs Cerne 0.23.0 or newer from then on.

`cerne restore` refuses knowledge in an old format too. Rewrite it in a temporary clone and restore
again after the push.

## `restore` fails

The destination derived from the restored manifest must not already exist. Authentication and
remote access are handled by Git, so verify that the origins work with your normal Git setup.

Only repositories with an `origin` and no `path` are cloned; the others are listed at the end with the
`cerne link` command that registers them again. Without a terminal, such as in a script, provide
`--use-declared-origins`.

Restore has no resume mode. Read the displayed correction and the private record under
`~/.cerne/audit`, fix the cause, and retry. Cerne does not overwrite an existing destination during
recovery.

## The agent skill package is unavailable

`error: the embedded official cerne-skills package is unavailable` means the embedded package could not
be materialized or validated. Check access to the system temporary directory and reinstall Cerne before
retrying `cerne skill install <codex|claude|antigravity>`.

## The machine skill is outdated

`cerne skill install` installs in the workspace, but Claude Code would keep using the older copy of your home
folder. Update that copy with the command shown in the correction, or let `cerne setup` do it:

```sh
cerne skill install claude cerne-context --global
```

If Cerne did not install that copy, update or move it yourself.

## Triage is installed in Codex but has never acted

`cerne triage status` shows `installed; has not acted yet, approve the hook with /hooks in Codex`. Check
these causes in order:

- The hook was not approved: open Codex, run `/hooks`, and approve the Cerne hook.
- The chat was opened before installing: open a new one.
- The chat was opened outside the workspace: open it in the workspace root. A repository linked from
  another directory with `--source` or `link` is outside the workspace.

Then send a message and run `cerne triage status` again.

## Codex refuses a stage that writes without asking

A stage that writes needs your approval. If the Codex session cannot show the request, the stage is
refused. Start Codex so that it can ask:

```sh
codex -a on-request
```

## A stage is refused

`error: role-unbound`, `error: runtime-unavailable`, and `error: runtime-blocked` mean that no agent was
started. See the current choices with `cerne runtime list`:

| Code | Cause | Correction |
| --- | --- | --- |
| `role-unbound` | No runtime was chosen for the role | Choose one with `cerne runtime set <role> <runtime>`, or let the chat perform the role |
| `runtime-unavailable` | The command of the agent is not in the `PATH` seen by the chat | Install the agent, or fix `PATH` and reopen the chat; you can also choose another one |
| `runtime-blocked` | The runtime is blocked in this workspace | Allow it with `cerne runtime unblock <runtime>`, or choose another one |

## A stage ends with `violation`

After the stage, Cerne found something that the stage is not allowed to do, such as changing files when it
only reads, or creating a commit. Edits you made during the stage can also cause it. Nothing was
reverted, and the answer of the agent may still be useful.

The result lists each case in `violations` and the files in `changes`. Before deciding what to keep, review
each repository:

```sh
git -C knowledge status
git -C knowledge diff
git -C my-app status
git -C my-app diff
```

For `commit-created`, also use `git log`. For repositories linked from another directory, use the
paths shown by `cerne context`. The check does not cover files ignored by
Git or files outside the registered repositories.

## Your own flows or roles are ignored

Flows and roles in the workspace knowledge are used only after you accept them on this machine. Check the
files and correct what is reported:

```sh
cerne pipeline validate
```

Review their content, because they become instructions for agents, and then accept them:

```sh
cerne triage accept
```

An invalid file remains unusable after you accept it, until you correct it.

## `bwrap` or `socat` is missing

This is not an error. Claude performs stages that write on every system. On Linux, when both are in `PATH`,
Cerne also uses a sandbox that reduces what the commands run by Claude can reach. Without either of them, the
stage runs without this additional protection. To have it, install both with the package manager of your
distribution.
