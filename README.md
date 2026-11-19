# Thrasymedes

Thrasymedes is a local-first coding agent written in Go. It targets macOS developers working in TypeScript and JavaScript repositories. The planned `thras` CLI will inspect and edit code, run project checks, and let developers review changes and resume sessions.

## Status

This repository contains the system specifications, a proposed evaluation catalog, and a runnable CLI scaffold. M0 is the first end-to-end milestone. It will use one live model provider to fix a TypeScript or JavaScript bug, run a project test, and resume the session.

## System overview

- A Go agent loop will stream responses from configured model providers and record session events for inspection and resume.
- A shared tool broker will apply permissions to direct tool calls and nested Code Mode calls. Code Mode will run scripts in a separate worker and retain an inspectable trace.
- Routine edits will use checkpoints in the current workspace. Managed Git worktrees will isolate tasks that need separation. Commit, push, and pull request actions will each require explicit approval.
- The coding core will add context compaction, TypeScript language intelligence, project skills and memory, and bounded coding delegation. A full-screen TUI will follow core stabilization and share the CLI's session and approval rules.

Model requests will go to the configured provider. Workspace and session operations are designed to run locally.

## Repository layout

| Path | Purpose |
|---|---|
| [`cmd/thras/`](cmd/thras/) | Go entry point for the `thras` executable |
| [`docs/spec/0001-go-coding-harness/`](docs/spec/0001-go-coding-harness/README.md) | Feature index, use cases, and RFC, PRD, SRS, SAD, FSD, and ATS |
| [`docs/adr/`](docs/adr/) | Accepted architecture decisions |
| [`docs/milestones/`](docs/milestones/README.md) | Delivery milestones and acceptance criteria |
| [`evals/`](evals/) | Proposed benchmark cases |
| [`AGENTS.md`](AGENTS.md) | Repository conventions and pointers to agent configuration |

Runtime packages will live under `internal/` as each capability is implemented. The [SAD](docs/spec/0001-go-coding-harness/sad.md) describes the intended package boundaries. The [ATS](docs/spec/0001-go-coding-harness/ats.md) defines acceptance scenarios and the internal benchmark and developer pilot.

## Run the scaffold

Requires Go 1.25 or newer.

```sh
go run ./cmd/thras
go test ./...
```

The command prints the scaffold status. The evaluation catalog describes planned cases that need executable fixtures and independent checks.
