# 03: Stop an active turn without exiting

**What to build:** Stop a running turn from the TUI and stay in the transcript to inspect its outcome. Cancel via the shared turn lifecycle, not by hiding progress or abandoning the turn.

**Blocked by:** 02 — Stream chat and review actions in thras tui.

**Status:** ready-for-agent

- [ ] Run a controlled project check in a plain-directory test workspace and wait for independent evidence that its subprocess is active before pressing Stop.
- [ ] Report stopping until the core reports a terminal outcome. Confirm process exit, release of the workspace lease, and a durable cancellation/stopped result.
- [ ] Exiting during an active turn requests cancellation first and restores the terminal; an unknown outcome is shown as unknown, never automatically retried.
