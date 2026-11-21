# 05: Enforce child permissions inside Code Mode

**What to build:** Let explorers and approved writers use verified Code Mode without broadening their privileges or expanding their tool budget. See the [M7 spec](../spec.md).

**Blocked by:** [03: Delegate one approved writer](03-delegate-one-approved-writer.md).

**Status:** ready-for-agent

- [ ] If the existing isolation check succeeds, an explorer can read an authorized file through Code Mode and a writer can edit a named file after the usual individual approval. If isolation cannot be verified, nested execution stays unavailable and direct child tools still work.
- [ ] The Tool Broker applies the same parent, task, and child restrictions to nested dispatch as to direct dispatch. It refuses explorer edits, writer edits outside their scope or requiring a sensitive-edit gate, and excluded capabilities or new child sessions before any side effect. Neither opting in nor running the script approves a nested edit; the writer lease still applies.
- [ ] Direct and nested calls share the six-tool-call limit. A script cannot reach an effect after the budget is exhausted; the result stays bounded and links to the retained trace.
- [ ] A scripted CLI test with a verified worker exercises allowed and denied nested calls, including unadvertised calls, and independently checks network, process, and checkout outcomes as applicable (M7-AC-01, 02).
