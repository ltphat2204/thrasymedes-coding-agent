# 05: Chat and resume without replaying actions

**What to build:** A developer can ask follow-ups through line-oriented `thras chat` or reopen a previous session with `thras resume`. History is restored against the same workspace and model route, without executing actions from the session log.

**Blocked by:** 04 — Run an approved project check.

**Status:** resolved

- [x] `thras chat` maintains conversation context across turns; `thras resume` restores context in a new invocation. It does not silently switch the session's workspace or model route.
- [x] Resuming after an edit or project check with a recorded result makes that result available as context without repeating the action.
- [x] A persisted start without a result reports an unknown tool outcome. The CLI directs the user to inspect the workspace and requires fresh input to continue. No previous approval authorizes a new action.
- [x] Deterministic CLI tests exercise a completed turn, non-interactive refusal followed by resume, and interruption after an edit or check start. Verify file and process effects are not replayed, not merely that new tool events are absent.

[Parent spec](../spec.md) · Supports M0-AC-02.

## Comments

Resolved by `035cf1c` with review fixes through `cb0f34c`. See [integration verification](../../../evals/bug-04/m0-evidence.md).
