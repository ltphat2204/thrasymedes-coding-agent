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
thras chat
thras resume SESSION_ID
go test ./...
```

`run` sends one instruction. `chat` starts a session and sends one turn per non-empty stdin line; EOF exits. `resume SESSION_ID` opens an existing session and waits for a new line before calling the model. Without an ID, `resume` selects the most recently written session in your state directory. Run it from the original workspace with the original `OPENAI_API_KEY`, original model route (omit `--model` to reuse it), and the same `THRAS_PROJECT_CHECK` argv, or leave the variable unset if the check was disabled. Replacing the credential requires a new session: only an opaque fingerprint of the configured key is kept in the private header. Both line commands stop on a failed, cancelled, or approval-blocked turn. They write prompts and the session ID to stderr. With `--output jsonl`, stdout streams task events; `--output json` returns an array of results for `chat` and `resume`, and one result for `run`. If `chat` or `resume` reaches EOF without a non-empty instruction, JSONL prints a `session.idle` status with the real session ID and JSON returns it as the sole array entry. No turn is created and no model is called. Structured setup and log failures are `cli.error` records with a `phase`, separate from task events.

All three commands can read files and propose replacements of existing regular UTF-8 files. An edit shows the workspace, target and complete quoted before/after contents on stderr. Type `yes` and press Enter to approve just that proposal. Stdin and stderr must refer to the same terminal; stdout can be redirected independently. JSONL approval events identify the request, tool and decision without the rendered review or prompt. `--non-interactive` or unavailable approval records the blocked request and exits **3** (`approval_required`). Denied or stale edits leave the file unchanged and return a refusal to the model. Cancellation exits **130** and does not undo published changes.

To let the agent request **one project check**, set `THRAS_PROJECT_CHECK` from your shell to a JSON array containing an absolute executable path followed by its fixed arguments. For example, adjust the Node path for your installation:

```sh
THRAS_PROJECT_CHECK='["/opt/homebrew/bin/node","--test"]' thras run --output jsonl 'Fix the bug and request the project check'
```

Leave the variable unset to disable the check. The model cannot supply command arguments, an environment, or a working directory. Every request requires fresh approval of the quoted argv and workspace. The check runs directly in that workspace without a shell wrapper, with an empty environment and stdin from `/dev/null`. If the check needs to find another executable, account for the lack of an inherited `PATH` or other environment variables.

**Approve only in a trusted, disposable workspace.** The check runs with your privileges and is not OS-sandboxed. Approval covers the invocation, not a snapshot of the executable or project code. An empty environment does not prevent that code from accessing your files or the network.

The session records each approval and observed check result, including the exit code or signal when available, and up to 8 KiB of combined stdout and stderr with truncation indicated. Text prints the result and quoted output; JSONL streams the structured tool result; JSON returns the task summary and session ID. A failed check or failure to start is a tool result, not necessarily a failed turn. The check has a 10-second timeout and a one-second output-drain limit. Cancellation or timeout signals the active process group, including while output is still draining after the launcher exits. It does not undo effects, or guarantee cleanup of detached jobs or jobs left behind after normal exit.

Sessions are private JSONL logs under `${XDG_STATE_HOME:-$HOME/.local/state}/thras/sessions/`, outside the workspace. The log restores conversation and recorded tool results as context, not as work to execute. If a durable tool start has no result, `resume` reports an unknown outcome: inspect the workspace before giving a fresh instruction. No action or approval is replayed. A busy session or a log with an unterminated final record is refused without appending. Older logs without a session header or credential fingerprint cannot be resumed.

The broker supports plain trees and conventional Git checkouts, not gitfiles, linked worktrees or bare repositories. It rejects links and Git metadata. Edit publication uses an atomic replacement that retains basic permission bits, not inode identity, ACLs or extended attributes. Keep the workspace in place; the stale-file checks detect changes made while reviewing, but replacement is not compare-and-swap against a concurrent writer. This is not an OS sandbox.
