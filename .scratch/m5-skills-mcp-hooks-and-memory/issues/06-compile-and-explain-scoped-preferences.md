# 06: Compile and explain scoped preferences

**Status:** resolved

**Blocked by:** None. Preference conflicts are independent of the [instruction precedence rules](01-load-and-explain-project-instructions-and-skills.md).

- [x] Support explicit preference editing. Compile user, project and task preferences into a scoped snapshot after checking them against hard broker policy. Distinguish `ACTIVE`, `INAPPLICABLE`, `CONFLICTING` and `UNSATISFIABLE`.
- [x] `thras prefs explain` reports the source, scope and reason for each decision. `--session SESSION_ID` explains the latest recorded evaluation without consulting current preference files. Do not treat project memory as a preference or turn a preference into authority.
- [x] Verify overlapping scopes, exclusion of genuinely conflicting applicable entries, and explanation of their sources. M6 consumes the M5 snapshot for workflow choices. A preference exceeding an existing execution limit cannot extend that limit or bypass approval. Leave adaptive workflows and Git gates to M6.

[Parent spec](../spec.md) · [FSD: Preferences](../../../docs/spec/0001-go-coding-harness/fsd.md#146-human-gates-preferences-and-long-term-memory)
