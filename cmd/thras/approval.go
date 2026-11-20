package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/agent"
)

func terminalApproval(input *os.File, prompt io.Writer) agent.Approve {
	output, ok := prompt.(*os.File)
	if !ok {
		return nil
	}
	in, out := int(input.Fd()), int(output.Fd())
	inputInfo, inputErr := input.Stat()
	outputInfo, outputErr := output.Stat()
	if inputErr != nil || outputErr != nil || !os.SameFile(inputInfo, outputInfo) {
		return nil
	}
	return func(ctx context.Context, review string) agent.Decision {
		mode, err := unix.IoctlGetTermios(in, getTerminalMode)
		if err != nil || mode.Lflag&unix.ICANON == 0 {
			return agent.Unavailable
		}
		if _, err := unix.IoctlGetTermios(out, getTerminalMode); err != nil {
			return agent.Unavailable
		}
		// If a terminal operation blocks, cancellation ends this invocation:
		// there is no next turn or input reader to compete with it.
		done := make(chan agent.Decision, 1)
		go func() {
			done <- readDecision(input, output, review)
		}()
		select {
		case d := <-done:
			return d
		case <-ctx.Done():
			return agent.Cancelled
		}
	}
}

func readDecision(input, output *os.File, review string) agent.Decision {
	if _, err := fmt.Fprintln(output, review); err != nil {
		return agent.Unavailable
	}
	// Discard input queued before this prompt, including a second answer to
	// an earlier proposal. Never buffer any input across approval requests.
	if err := flushTerminalInput(int(input.Fd())); err != nil {
		return agent.Unavailable
	}
	if _, err := fmt.Fprint(output, "Type yes to approve this action, or no to deny: "); err != nil {
		return agent.Unavailable
	}
	var line [256]byte
	n, err := input.Read(line[:])
	if err != nil || n == 0 || line[n-1] != '\n' {
		return agent.Unavailable
	}
	if string(line[:n]) == "yes\n" {
		return agent.Approved
	}
	return agent.Denied
}
