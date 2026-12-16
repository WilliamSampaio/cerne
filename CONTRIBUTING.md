# Contributing to Cerne

Contributions are welcome:

1. Open an issue or discuss the intended behavior before a large change.
2. Create a focused branch and keep domain rules out of terminal rendering.
3. Add or update a test that fails without the behavior change.
4. Run `gofmt`, `go vet ./...`, and `go test -count=1 ./...`.
5. Open a pull request describing the intent, linked issue, validation
   commands, and any CLI compatibility impact.

Use short Conventional Commit-style subjects such as `feat: add command` or `fix: preserve manifest`.

For questions and bug reports, [open an issue](https://github.com/WilliamSampaio/cerne/issues/new).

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
