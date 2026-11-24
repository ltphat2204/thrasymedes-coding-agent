# Adopt Clean Architecture for the shared application core

**Status:** Accepted; implementation is partial.

Adopt four Go layers: **domain** owns pure rules and types; **use cases** own orchestration and define the outbound ports they consume; **infrastructure** implements those ports; **presentation** calls use cases and owns interaction and formatting. Dependencies point inward. The executable composition root wires the concrete adapters. A shared API alone is not enough: moving CLI code behind a facade does not complete the conversion while the orchestration behind it still constructs concrete adapters.

The CLI and future TUI must use one application API for sessions, workflows, and workspace operations. Keep flags, terminal input, and wire formatting in presentation; use synchronous typed turn events and approval callbacks rather than parsing the journal or introducing an event bus. The executable owns signals, final exit, and the isolated Code Mode worker entry point. Keep the journal and CLI formats independent of the event contract so an upgrade can reopen existing sessions in place.

Direct and nested model tool requests still pass through the same [Tool Broker](0002-broker-all-tool-execution.md). Adapters validate and prepare concrete actions; the shared execution policy records the request before prompting, the decision and start before effects, and the result after execution. A started action without a result remains unknown. This does not relax [reviewed Git proposals](0005-gate-git-actions-on-reviewed-proposals.md) or change [TUI acceptance](0022-verify-tui-before-the-developer-pilot.md).

The CLI now uses the shared API and the Tool Broker. The remaining conversion is to move adapter construction out of `internal/app` and put its session and workflow orchestration behind consumer-owned ports. The package check must cover that orchestration before the conversion is complete.

See the [package boundaries](../spec/0001-go-coding-harness/sad.md#5-go-package-and-module-boundaries) and [M9 preparatory evidence](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui).
