# 01: Load and explain project instructions and skills

**Status:** resolved

**Blocked by:** None.

- [x] Load optional, bounded `AGENTS.md` guidance from the user-owned Thrasymedes config directory and the workspace root. Global wins recognized project conflicts; `thras resources explain` shows source, scope and versioned precedence. Check keyed declarations and literal negations locally and identify free-form prose as unchecked. The repository cannot select the global file, and neither file overrides hard policy. Nested/path-scoped guidance is deferred.
- [x] Discover portable `SKILL.md` metadata only under workspace `.agents/skills/`; reject escapes and report duplicate names; load a selected skill body and read its confined bundled references as needed. Do not automatically import other agents' configuration or grant permission to execute scripts.
- [x] Use a scripted CLI fixture to verify precedence and conflict reporting from a workspace subdirectory, no nested or above-root discovery, selective loading, path confinement, and that merely reading a skill starts no process.

[Parent spec](../spec.md) · [FSD: Skills/instructions](../../../docs/spec/0001-go-coding-harness/fsd.md#skillsinstructions)
