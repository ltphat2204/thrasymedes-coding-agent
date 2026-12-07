# ChatGPT model picker — independent review follow-up

Status: independent two-axis review complete; single low-priority finding fixed and validated offline. Integration merge and milestone signoff are separate; no release or live acceptance claimed.

## Review input and axes

Base: integration `07d30ad` on assigned branch `feat/chatgpt-model-picker-review`, worktree `/tmp/thras-chatgpt-picker-review`. The supplied fresh two-axis review reported:

- **Spec compliance:** 0 findings.
- **Standards:** 0 hard findings; 1 low-priority duplicated-code smell: setup/provider refresh duplicated picker selected-line calculation and viewport keep-visible handling.

This implementer addressed only that finding. `modelPicker.refreshViewport` in `internal/presentation/tui/model_picker.go` now appends the list, computes the selected/status line, sets content and keeps it visible for both callers. Each caller still owns its prefix/wrapping, route state, review and action boundaries. The setup route-menu scrolling is unchanged; no general scrolling abstraction, persistence or account/discovery behavior was introduced.

This is review-stage refactoring, not a new behavioral TDD slice. The requested existing production-entrypoint PTY seam was reused; no private-helper tests or invented red/green failure were added. Localized source inspection was used (no Graphify graph in this worktree). The TDD skill and glossary were read.

## Validation

Darwin arm64, `go version go1.25.5 darwin/arm64`. Commands ran via `rtk proxy` in the assigned worktree, with `GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local` for tests:

| Command | Result |
| --- | --- |
| `go test ./cmd/thras -run '^TestProviderChatGPTPicker\|^TestTUIProvider\|^TestSetupChatGPTPicker\|^TestStartupChatGPT' -count=3 -v` (literal regex alternation, not escaped in shell) | Passed, 31.299s. [Raw log](04-pty-repeat.log). Includes both long-list scroll/resize PTYs, loading/error, cancellation/account drift, and existing provider/startup regressions, three repetitions. |
| `go test ./... -count=1` | Passed; cmd/thras 245.335s. [Raw log](04-full-suite.log). Default suite only; opt-in deadline/independent toolchain gates are not claimed passed. |
| `gofmt -w internal/presentation/tui/{model_picker,setup,provider}.go` | Applied. |
| `git diff --check` before adding raw logs | Passed for source/docs. Raw logs intentionally retain exact test output, including any trailing whitespace. |
| `git merge feat/chatgpt-model-picker` | Already up to date at `07d30ad`; integration tip included in review branch. |

Logs were redirected directly from stdout/stderr without RTK output filtering. Original ticket 01–03 `.log` files were not edited, reformatted or replaced. New logs are also retained verbatim. Earlier ticket evidence remains historical; current review completion supersedes its pending-review statements, not its test identities or limits.

## Limits

No live credentials, browser, provider catalog/inference, paid probes, private evaluation, release publication or pilot activity. No new race run: previous targeted race evidence remains pinned to its original revision; this refactor was validated by repeated focused PTYs and the full default suite. No Linux, standalone released-artifact catalog validation, exhaustive adversarial audit, whole-repository race coverage or milestone signoff. M9 live criteria remain unpassed and the release waiver is unchanged. M9.1 remains in progress. The main agent will arrange merging this review branch into integration from its assigned merger worktree.
