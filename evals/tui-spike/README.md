# Offline macOS terminal toolkit spike

Ticket [01](../../.scratch/m9-full-screen-tui/issues/01-spike-bubble-tea-on-macos.md) only. This is **not** `thras tui`, an application runtime, or M9 internal acceptance. It imports no application, provider, account, Tool Broker, or session implementation.

## Run

From the repository root in a terminal:

```sh
rtk go run ./evals/tui-spike
```

- Type in the one-line composer; **Enter** records the input and starts 80 numbered simulated chunks, one every 40 ms. This is local text, not inference.
- Continue editing a draft while output streams.
- **Page Up / Page Down** scroll the transcript. **Home** goes to the beginning; **End** returns to the live tail. These keys do not edit the composer.
- Resize the terminal. The transcript reflows without clearing stored text or the composer value.
- **Ctrl-D** quits normally (including with a draft). **Ctrl-C**, **SIGINT**, and **SIGTERM** also restore the terminal. OS-level SIGINT produces Bubble Tea's `ErrInterrupted` diagnostic and exit 1; the other tested exits return 0.

## Deterministic terminal tests

```sh
rtk go test ./evals/tui-spike -count=1 -v
rtk go test -race ./evals/tui-spike -count=3 -v
```

Tests build this executable, give it a real controlling PTY, drive keyboard input, interpret its ANSI output with an independent VT emulator, resize the actual PTY, and send actual OS signals. They compare termios before and after, first verifying that raw mode was entered. The PTY master is used for post-exit termios inspection because macOS revokes the controlling slave when its session leader exits. The emulator answers cursor-position queries through the PTY. Tests wait for observable output, not fixed sleeps to assume readiness; intermediate status frames may coalesce. Race-enabled tests also build the **child executable** with `-race`.

## Reusable component and limits

[`tui.Screen`](../../internal/presentation/tui/screen.go) owns only the transcript viewport, composer, and status layout. `Append` adds already-safe display text, `SetStatus` updates the status, `Update` handles presentation input/resize, and `Submitted` is a message for the enclosing model. The enclosing presentation must own exit policy, shared application calls and any asynchronous work; the probe's timer loop is not reusable agent orchestration.

The spike establishes toolkit suitability on the tested macOS PTY, not production readiness. Tested dimensions are 80×24, 44×12, and 100×30. Transcript storage is intentionally small/in-memory and reflow is not optimized for large histories. Callers must sanitize untrusted display text before `Append`/`SetStatus`; this probe generates only local fixture output. Production non-TTY handling, safe output/approval focus, bounded session projections, active-turn cancellation, recovery, account actions, and application integration belong to later tickets. SIGKILL, a panic, suspension, terminal-emulator-specific behavior and other operating systems are not claimed as demonstrated.

**Decision:** retain Bubble Tea v1.3.10 and Bubbles v0.21.0 for the next offline slice. See the [actual macOS run record](../../.scratch/m9-full-screen-tui/01-toolkit-spike-evidence.md). No fallback toolkit is needed for the tested criteria.
