# 01: Spike Bubble Tea on macOS

**What to build:** Demonstrate a small transcript-first terminal prototype with a composer and compact status. Use the macOS result to decide whether to adopt Bubble Tea for `thras tui`; do not build a second runtime.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] On a macOS terminal, demonstrate key input, simulated streaming, scrolling, and resize without resetting the transcript or losing the composer.
- [ ] Demonstrate terminal restoration after normal exit and interruption; record what was actually run and observed.
- [ ] Record a toolkit decision: retain Bubble Tea if it meets the criteria, otherwise document the concrete blocker and verify an equivalent before handing off to 02. No live inference is needed.
