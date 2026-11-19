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

## Run the CLI

Requires Go 1.25 or newer. Build `thras`, then run it from a trusted, disposable workspace with `OPENAI_API_KEY` set:

```sh
go build -o thras ./cmd/thras
thras run --output jsonl 'Review and fix the bug'
go test ./...
```

`run` can read files and propose replacements of existing regular UTF-8 files. An edit shows the workspace, target and complete quoted before/after contents on stderr. Type `yes` and press Enter to approve just that proposal. Stdin and stderr must refer to the same terminal; stdout can be redirected independently. `--non-interactive` or unavailable approval records the blocked request and exits **3** (`approval_required`). Denied or stale edits leave the file unchanged and return a refusal to the model. Cancellation exits **130** and does not undo published changes.

The broker supports plain trees and conventional Git checkouts, not gitfiles, linked worktrees or bare repositories. It rejects links and Git metadata. Edit publication uses an atomic replacement that retains basic permission bits, not inode identity, ACLs or extended attributes. Keep the workspace in place; the stale-file checks detect changes made while reviewing, but replacement is not compare-and-swap against a concurrent writer. This is not an OS sandbox.
