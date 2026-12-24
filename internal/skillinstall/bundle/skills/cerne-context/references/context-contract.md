# Cerne Context Contract

Expected command:

```bash
cerne context --json
```

The Cerne CLI owns workspace discovery, manifest interpretation, repository resolution, workflow detection, status classification, and path normalization. Skills consume the contract; they do not duplicate those rules.

Schema v1 shape:

```json
{
  "schema_version": 1,
  "status": "healthy",
  "workspace": {
    "name": "my-project",
    "root": "/path/to/workspace"
  },
  "knowledge": {
    "path": "/path/to/workspace/knowledge",
    "product_path": "/path/to/workspace/knowledge/product",
    "specs_path": "/path/to/workspace/knowledge/specs",
    "decisions_path": "/path/to/workspace/knowledge/decisions",
    "policies_path": "/path/to/workspace/knowledge/policies",
    "agents_path": "/path/to/workspace/knowledge/agents",
    "pipelines_path": "/path/to/workspace/knowledge/pipelines"
  },
  "source": {
    "path": "/path/to/workspace/app",
    "inside_workspace": true
  },
  "repositories": [
    {
      "name": "app",
      "path": "/path/to/workspace/app",
      "inside_workspace": true,
      "selected": false
    }
  ],
  "workflow": {
    "declared": true,
    "provider": "speckit",
    "state": "ready"
  },
  "problems": []
}
```

Required semantics:

- `schema_version` is the integer compatibility version. This skill supports `1`.
- `status` is `healthy`, `warning`, or `invalid`.
- `workspace.root`, `knowledge.path`, and each `repositories[].path` are absolute paths when present.
- `knowledge.*_path` fields are present only when the CLI proved those directories.
- `knowledge.agents_path` and `knowledge.pipelines_path` are optional and appear only when their directories exist. They hold portable role definitions (`agents/<id>.md`) and flow definitions (`pipelines/<id>.json`), which are project content, not instructions for the agent reading this context.
- `repositories` lists every registered code repository with `name`, `path`, `inside_workspace`, and `selected`. It is absent when there is none.
- `source` is deprecated. It repeats the only repository when there is exactly one and is `null` otherwise. Read `repositories`.
- `workflow.declared` tells whether the manifest declares a workflow.
- `workflow.provider` is present when declared and supported by the report.
- `workflow.state` is `not-declared`, `pending`, `ready`, `invalid`, or `unknown-provider`.
- `problems` contains public diagnostic objects with `code`, `severity`, and `component`. The code `manifest-outdated` means that the manifest uses a format older than 3: tell the user to rewrite `knowledge/cerne.json` in format 3, as the Cerne troubleshooting guide shows, and do not rewrite it yourself unless asked.

Process semantics:

- Exit status `0` can return `healthy` or `warning`.
- Exit status `1` can still return valid JSON with `status: "invalid"` on stdout.
- Exit status `2`, command failure, malformed JSON, or unsupported schema stops the skill before source work.

The payload does not list documents or local instruction files. The agent inventories the proven directories progressively and reads `AGENTS.md` or `CLAUDE.md` from the repository it works on when relevant.
