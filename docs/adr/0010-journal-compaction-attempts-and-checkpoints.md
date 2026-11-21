# Journal compaction attempts and checkpoints

The append-only session journal remains the source of truth; a compaction changes only the model-visible view. Record each attempt before calling the model and record a validated summary and its source coverage together, so a restart cannot reset the attempt cap or activate a partial summary. This avoids rewriting the transcript or coordinating a second authoritative store; an interrupted attempt counts even if it produced no usable summary.

[M3 milestone](../milestones/0004-context-and-persistence.md) · [Product requirement](../spec/0001-go-coding-harness/prd.md#product-requirements) · [Functional design](../spec/0001-go-coding-harness/fsd.md#9-context-management-and-compaction)
