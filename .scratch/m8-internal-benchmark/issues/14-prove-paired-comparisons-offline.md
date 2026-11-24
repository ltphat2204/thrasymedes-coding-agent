# 14: Prove paired comparisons offline

**What to build:** Demonstrate matched regression, stability, and delegation results from controlled attempts, including a redacted verdict that cannot promote incomplete or unsafe evidence. See the [M8 spec](../spec.md).

**Blocked by:** 01 — Run and grade one case offline.

**Status:** complete

- [x] Exercise comparable build arms with delegation off, repeated candidate cases, and a same-binary delegation pair. Reject mismatched inputs or missing peers, keep failed attempts in the result, and distinguish an invalid evaluation from poor task performance.
- [x] Demonstrate the agreed schedule arithmetic and the shared 80-attempt signoff cap offline. Use observable tests for regression and stability scoring and for offered versus actual delegation use, counting parent and child requests once and preserving unknown usage and cost.
- [x] Produce a redacted report from offline records that separates raw oracle results, human review, safety failure, and missing evidence. No scripted or smoke-only data can yield a pilot-ready verdict (M8-AC-03–05).

Verified with synthetic attempt records, including a missing delegation peer and a hard safety violation. See the [offline runbook](../../../evals/m8/README.md).
