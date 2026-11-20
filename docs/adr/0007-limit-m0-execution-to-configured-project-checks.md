# Limit M0 execution to configured project checks

M0 will verify edits in trusted disposable workspaces by running only a developer-configured project check, with explicit approval for each invocation. Model-selected commands would make the CLI more flexible, but approval and command filtering cannot confine project code running with the developer's privileges. Do not expose arbitrary shell execution without its own enforced process boundary; [M2 isolates the Code Mode worker but still excludes shell](0009-require-verified-isolation-for-code-mode.md).

[Product requirement](../spec/0001-go-coding-harness/prd.md#product-requirements) · [M0 milestone](../milestones/0001-cli-and-agent-loop.md) · [M0 working spec](../../.scratch/m0-cli-and-agent-loop/spec.md)
