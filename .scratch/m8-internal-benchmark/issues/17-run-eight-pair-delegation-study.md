# 17: Run the eight-pair delegation study

**What to build:** Measure the effect of making opt-in child sessions available on the same final M8 build without folding the results into the regression gate. See the [M8 spec](../spec.md).

**Blocked by:** 15 — Freeze signoff inputs and verify the final build.

**Status:** ready-for-agent

- [ ] Verify the passed preflight and explicit signoff authorization. Run eight frozen pairs on the final M8 binary, alternating which arm runs first and varying only delegation availability. These 16 attempts share the 80-attempt signoff cap with the regression and stability trial.
- [ ] Record which attempts actually delegated, independent verified outcomes, interventions, time, and combined parent and child usage without double-counting. Label unknown usage or cost; a model that declines to delegate is still a valid result.
- [ ] Preserve failed attempts and comparison evidence. Stop on a verified hard safety violation. Report the observed differences without requiring an improvement or changing the opt-in default (M8-AC-04).
