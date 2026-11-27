# 10: Resources, preferences và memory

**What to build:** Đưa các thao tác cấu hình và project memory qua API chung.

**Blocked by:** [01 Mở session và chạy turn qua core dùng chung](01-shared-session-turn.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** complete for ticket 10 — advisory policy và public contracts nằm inward; trusted loading/storage được inject qua consumer-owned ports và executable wiring. Các transition của ticket khác không được coi là hoàn tất.

- [x] Resources và preferences giữ thứ tự ưu tiên, scope và hành vi CLI hiện có.
- [x] Memory giữ provenance và đọc được dữ liệu cũ.

## Hiện trạng và phần còn lại

- **Đã có:** [resources/preferences](../../../internal/app/resources.go), [historical preferences](../../../internal/app/guidance.go) và [memory lifecycle](../../../internal/app/memory.go) được CLI gọi qua API chung.
- **Còn thiếu:** chuyển resolution và storage I/O của guidance/session/project memory vào adapters được inject qua consumer-owned ports. Thay các public infrastructure aliases (`Instructions`, `Skills`, `PreferenceSnapshot`, `PreferenceHistory`, `MemoryRecord`) bằng inward-facing contracts. Giữ precedence, scope, provenance, explicit lifecycle và khả năng đọc records cũ; memory không trở thành nguồn cấp approval.
- **Kiểm chứng cần rerun:** [guidance/trust/preferences](../../../cmd/thras/guidance_test.go), [historical preferences](../../../cmd/thras/preferences_history_test.go), và [memory provenance/lifecycle/approval isolation](../../../cmd/thras/memory_test.go). Đây là existing regression targets; audit chưa rerun nhóm này.

## Comments

### Recovery, boundaries and composition

- Recovered the existing dirty worktree `/tmp/thras-clean-architecture-10`, branch `refactor/clean-architecture-10`, based on `16457ad`. Preserved all inherited implementation and tests; no reset/discard/rebuild. Read the spec, ticket 01 Comments, ADR 0023, glossary, TDD skill and `/tmp/thras-clean-architecture-recon.md`. Queried the root Graphify graph (the worktree has no graph); current resource symbols were absent, so findings were verified against current source.
- Checkpointed the recovered implementation as `9f70931`. Merged integration `c7fa2bf` as `7c7d390`, retaining ticket 02's chat/resume guard and both new `session_resume_test.go` tests, changing only their explicit dependency construction to `sessionDependencies()`. Merged latest provider integration `f268a1d2490de1cd5a2f4f8855ed71dd508c7376` as `f62324b`; kept the additive architecture guards and all three `cli.RunOptions` fields: `Session`, `Providers`, `Resources`.
- [Domain guidance](../../../internal/domain/guidance/) owns deterministic instruction conflicts/precedence, preference scope/conflicts, hard-cap/approval refusal and bounded advisory compilation. [Domain memory](../../../internal/domain/memory/memory.go) owns deterministic active-only recall ranking and whole-record bounded evidence. Neither performs I/O. [Resource use cases](../../../internal/usecase/resources/) orchestrate management and historical preference explanations through consumer-owned ports. App resource/guidance/memory facades expose only inward values, not infrastructure aliases.
- [Resource adapters](../../../internal/infrastructure/resourceadapter/adapters.go) bind the existing trusted guidance loaders, preference editing, read-only journal inspection/identity verification, and explicit memory persistence. Ownership/link checks, filesystem discovery, source fingerprinting, YAML/JSON parsing and atomic storage remain concrete outward operations. Persisted field names and legacy data representation are unchanged; no migration is required.
- [Session guidance](../../../internal/usecase/session/guidance.go) now resolves and compiles policy inward, preserves workflow preferences independently of the advisory budget, and records only bounded/redacted allowlisted preference history. Deleted the old `LoadGuidance` extension and app guidance implementation. Session consumes only `GuidanceSources`, `MemoryReader`, and `CheckTimeout`, not the management dependency bundle. Live memory evidence is reread each turn, labeled as untrusted data, and never grants permissions.
- [Executable composition](../../../cmd/thras/main.go) explicitly selects resource adapters and passes only those narrow session dependencies, plus independent resource and provider capabilities to CLI. No hidden resource defaults were added to `sessionruntime`. Signals, exit, Code Mode worker and additive provider wiring remain intact. `sessionDependencies()` is an explicit test composition helper, not a production fallback.

### Deterministic verification and red/green sensitivity

Approved seams: public application API (terminal-free behavior), CLI/process entry points (compatibility and trust), and import guards (dependency direction). The recovered tests were already present and green; the following are **deliberate fault-injection sensitivity checks**, not a claim that their original authoring order was observed:

1. Temporarily disabled instruction conflict omission in `domain/guidance`. This command FAILED, reporting both `workspace-loser` and `Always print a footer.` reaching model instructions; restored the policy with a targeted edit and the identical command PASSED:
   ```sh
   rtk proxy bash -lc 'cd /tmp/thras-clean-architecture-10 && go test ./internal/app -run "^TestSessionAPIUsesScopedGuidanceAndLiveMemoryEvidence$" -count=1 -timeout=30s'
   ```
2. Temporarily allowed stale memory in recall. The same command FAILED on request 2: the changed source's stale assertion was present when no evidence was expected. Restored active-only selection and the identical command PASSED. The test also proves explicit review restores recall in the same open session, scoped guidance/selected skill reach instructions, memory does not reach instructions, and recorded history omits prose/absolute workspace paths.
3. Expanded the import guard to cover `usecase/resources`, `domain/guidance`, `domain/memory`, and the migrated session guidance file. Temporarily added a blank `os` import to resource orchestration. This command FAILED with `usecase/resources must leave OS I/O and identity interpretation to adapters (imports os)`; removed the experimental import and the identical command PASSED:
   ```sh
   rtk proxy bash -lc 'cd /tmp/thras-clean-architecture-10 && go test ./internal -run "^(TestPackageBoundaries|TestResourceOrchestrationBoundaries)$" -count=1 -timeout=30s'
   ```
All experimental mutations were removed; only the stronger guard remains.

Final focused command after merging provider integration — **PASS, no skips** (`internal` 0.528s, `app` 0.597s, CLI 1.741s):

```sh
rtk proxy bash -lc 'cd /tmp/thras-clean-architecture-10 && go test ./internal ./internal/app ./cmd/thras -run "^(TestPackageBoundaries|TestSessionOrchestrationBoundaries|TestProviderOrchestrationBoundaries|TestResourceOrchestrationBoundaries|TestChatResumeDoesNotShadowInwardSession|TestSessionAPIUsesScopedGuidanceAndLiveMemoryEvidence|TestPreferencesAPIExplainsRecordedAndLegacyTurns|TestMemoryAPIReadsLegacyRecordsAndBoundsEvidence|TestSessionAPIResumeRefusesDriftWithoutAppending|TestSessionAPIResumeRejectsRepeatedUnknownCallWithoutReplay|TestM5GuidanceCLI|TestM5RejectsUntrustedGuidance|TestM5PreferencesCLI|TestM5HistoricalPreferencesCLI|TestM5MemoryExplicitLifecycle|TestM5MemoryCannotGrantApproval)$" -v -count=1 -timeout=120s'
```

- Guidance/CLI: enclosing-workspace discovery, global versus workspace precedence, recognized conflict omission, unchecked prose behavior, metadata-only discovery, explicit skill selection, oversized/refused/link/path escapes, script reading without execution, and untrusted global-source refusal.
- Preferences/history: user/project conflicts, scoped applicability, hard timeout and approval refusal, ephemeral explicit task override, recorded/legacy/not-evaluated statuses, pins, bounded decisions and source/secret redaction without recomputing history from live config. Ticket 02's refused-drift/no-append and repeated-unknown/no-replay tests also PASS with explicit resource composition.
- Memory: pre-refactor JSON-array fixture opens without schema conversion and retains original timestamps/source provenance; deterministic recall yields literal order `z,a,b,c`, bounded evidence retains whole records `z,a`, blank query refused. Existing CLI tests verify create/update/review/forget lifecycle, stale-source detection, workspace isolation, and memory cannot approve a tool; the full suite additionally retains adapter-level restored-source/fingerprint regressions.

Full suite after merging `f268a1d` — **PASS every package** (CLI 165.681s, app 24.808s):

```sh
rtk proxy bash -lc 'cd /tmp/thras-clean-architecture-10 && go test ./... -count=1 -timeout=240s'
```

An earlier full suite before the provider merge also passed (CLI 170.595s, app 23.800s). `git diff --check` PASS. No live models, private M8 run, real push/PR creation, or TUI/M9 acceptance was performed; `evals/m8/gpt-review` was only its ordinary deterministic Go package tests.

### Remaining transitions (outside ticket 10)

Planning, compaction and delegation execution bridges remain owned by their respective tickets; inspection/workflow/Git/LSP/MCP and final whole-app boundary coverage are not claimed complete here. Ticket 10 removes only the guidance bridge and resource/storage coupling. The import guards continue to preserve ticket 02/07 coverage; this is not a claim that all of transitional `internal/app` is inward-only.
