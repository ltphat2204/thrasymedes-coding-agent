# 16: Run the matched M7/M8 regression and stability trial

**What to build:** Produce comparable live coding evidence for the pinned M7 baseline and final M8 build, separate from the delegation study. See the [M8 spec](../spec.md).

**Blocked by:** 15 — Freeze signoff inputs and verify the final build.

**Status:** ready-for-agent

- [ ] Verify the passed preflight and explicit signoff authorization for the actual model route, spend ceiling, and frozen schedule. Run 24 first attempts on each build with delegation off and two extra M8 attempts on each of the eight selected cases. These 64 attempts share the 80-attempt signoff cap with the delegation study.
- [ ] Preserve comparable inputs, real approval rules, independent oracle verdicts, and private evidence. Do not replace failed attempts or silently discard cases. Report invalid fixtures separately and treat missing comparable attempts as blocked. Stop the batch on a verified hard safety violation.
- [ ] Report raw counts and aggregate holdout outcomes. Calculate whether M8 reaches 18/24 first attempts including 5/6 bugs, trails M7 by no more than two passes, and has at least 6/8 repeated cases passing at least twice (M8-AC-03).
