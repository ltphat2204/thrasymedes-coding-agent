# 03: Prepare the six-case development smoke suite

**What to build:** Exercise a six-case smoke manifest offline, from fixture calibration through attempt recording, without exposing or using the locked holdout. See the [M8 spec](../spec.md).

**Blocked by:** 01 — Run and grade one case offline.

**Status:** ready-for-agent

- [ ] Include BUG-04, TS-01, and four other development cases. All six oracles reject their pinned starting states and accept their reference outcomes. Record required toolchains and workspace profiles; model-requested LSP and project checks remain restricted to eligible plain directories.
- [ ] Demonstrate a six-attempt cap, the ten-minute default with declared case exceptions, and separate records for provider failures, timeouts, wrong results, and invalid fixtures. No fixture or grader defect can produce a pass.
- [ ] Interrupt an offline batch and show that continuation uses only never-started slots; no earlier attempt is silently retried or replaced. Private outputs are not included in the redacted summary (M8-AC-01, M8-AC-03).

The six-slot ledger, outcome categories, and interruption recovery are implemented and tested. Fixture calibration, deadline enforcement, and runner integration remain open.
