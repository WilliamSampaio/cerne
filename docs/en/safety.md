# Safety and privacy

**English** · [Português (Brasil)](../pt-BR/safety.md) · [Español](../es/safety.md)

- `doctor` and `status` are read-only.
- `cerne agent` sends prompts and file contents it reads to the connected model. It asks before editing or
  running shell in a terminal; `--prompt` refuses those tools unless `--allow edit,shell` authorizes them.
  `--allow shell` is broad permission: commands start in the working directory but can access other paths
  with your user permissions. Credentials and session
  logs are stored privately in `~/.cerne/agent`, outside code and knowledge repositories. Eligible use of a
  ChatGPT Plus plan shares its limit with other apps; manage usage at https://chatgpt.com/settings/usage.
- `link` updates only `knowledge/cerne.json` after all validations pass.
- Workflow setup uses fixed arguments, no shell, a reduced environment, a temporary provider
  HOME/profile, and disables OpenSpec telemetry. It receives no code repository path and does not log raw
  provider output. The provider is still a local executable: use only trusted installations.
- Clone uses fixed shell-free Git arguments, a protocol allowlist, private staging, and
  non-replacing promotion. The origin and raw Git output are excluded from Cerne output and audit,
  and cloning never writes the origin to the manifest; authentication remains external and Git retains the origin as remote `origin`.
- `restore` keeps its audit under the user's private `~/.cerne/audit`, validates both repository
  boundaries, and uses identity-checked rollback with non-replacing promotion. Origins declared in
  the manifest are shown and used only after confirmation or with `--use-declared-origins`.
- `link`, `init --source`, and `init --clone` record the `origin` remote in the manifest only when it is
  a single `https` or `ssh` URL without credentials, query, or fragment, and never print the URL.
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
