# 04: Escalate before sensitive edits

**What to build:** When a task reveals new risk, raise the execution posture and stop before the next sensitive edit until the developer resolves the required decision.

**Blocked by:** [03: Pause and resume at alignment](03-pause-and-resume-at-alignment.md).

**Status:** ready-for-agent

- [ ] Previously unseen risk raises the recorded execution posture before a sensitive edit can take effect. The explanation identifies the reason for escalation without exposing sensitive content.
- [ ] Test both the default workflow and the explicit direct override: neither the model nor a nested tool can suppress the required gate.
- [ ] A restart retains the escalated posture and pending decision. Nothing is applied while the gate is pending or rejected; resolving it does not waive ordinary edit authorization.

**Source:** [M6 spec](../spec.md) · M6-AC-01, M6-AC-03
