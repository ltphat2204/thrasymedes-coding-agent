package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/agent"
	"thrasymedes/internal/session"
)

func conversation(ctx context.Context, log *session.Log, input *os.File, stderr io.Writer, fail func(string) int, idle func() int,
	turn func([]agent.Message, string) int) int {
	history, unknown, err := log.History()
	if err != nil {
		return fail(err.Error())
	}
	if _, err := fmt.Fprintf(stderr, "[session_id: %s]\n", log.ID); err != nil {
		return fail("could not write session status")
	}
	for _, action := range unknown {
		if _, err := fmt.Fprintf(stderr, "Unknown tool outcome: %q (start %s) has no recorded result.\n", action.Name, action.ID); err != nil {
			return fail("could not report unknown tool outcomes")
		}
	}
	if len(unknown) != 0 {
		if _, err := fmt.Fprintln(stderr, "Inspect the workspace and enter a fresh instruction to continue. No action will be replayed."); err != nil {
			return fail("could not report unknown tool outcomes")
		}
	}

	// Canonical terminal reads deliver at most one line at a time, so the chat
	// reader never buffers an approval answer. Pipes can supply multiple lines,
	// but can never act as approval input. Reads and approvals never overlap.
	reader := bufio.NewScanner(input)
	reader.Buffer(make([]byte, maxPrompt+2), maxPrompt+2)
	_, tty := unix.IoctlGetTermios(int(input.Fd()), getTerminalMode)
	hadTurn := false
	for {
		if tty == nil {
			if _, err := fmt.Fprint(stderr, "thras> "); err != nil {
				return fail("could not write instruction prompt")
			}
		}
		done := make(chan bool, 1)
		go func() { done <- reader.Scan() }()
		var more bool
		select {
		case more = <-done:
		case <-ctx.Done():
			// End the invocation rather than let an abandoned terminal read
			// compete with a later instruction or approval.
		}
		if ctx.Err() != nil {
			fmt.Fprintln(stderr, "conversation cancelled")
			return 130
		}
		if !more {
			if reader.Err() != nil {
				return fail("could not read instruction; each line must be at most 32768 bytes")
			}
			if !hadTurn {
				return idle()
			}
			return 0
		}
		line := reader.Text()
		if len(line) > maxPrompt {
			return fail("each instruction must be at most 32768 bytes")
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		hadTurn = true
		if code := turn(history, line); code != 0 {
			// In particular, a cancelled or timed-out terminal approval can
			// leave a reader behind. Do not read or approve another turn.
			return code
		}
		history, _, err = log.History()
		if err != nil {
			return fail(err.Error())
		}
	}
}

type jsonTurns struct {
	io.Writer
	written bool
}

func (w *jsonTurns) Write(p []byte) (int, error) {
	if w.written {
		if _, err := io.WriteString(w.Writer, ",\n"); err != nil {
			return 0, err
		}
	}
	w.written = true
	return w.Writer.Write(p)
}
