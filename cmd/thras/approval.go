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
		// A blocked terminal write must not outlive a deadline as a reader.
		prompted := make(chan bool, 1)
		go func() {
			_, err := fmt.Fprintln(output, review)
			if err != nil || ctx.Err() != nil || flushTerminalInput(in) != nil {
				prompted <- false
				return
			}
			_, err = fmt.Fprint(output, "Type yes to approve this action, or no to deny: ")
			prompted <- err == nil
		}()
		select {
		case ok := <-prompted:
			if !ok {
				return agent.Unavailable
			}
		case <-ctx.Done():
			return agent.Cancelled
		}
		return readDecision(ctx, input)
	}
}

func readDecision(ctx context.Context, input *os.File) agent.Decision {
	fds := []unix.PollFd{{Fd: int32(input.Fd()), Events: unix.POLLIN}}
	for {
		if ctx.Err() != nil {
			return agent.Cancelled
		}
		ready, err := unix.Poll(fds, 25)
		if err == unix.EINTR || err == nil && ready == 0 {
			continue
		}
		if err != nil || fds[0].Revents&unix.POLLIN == 0 {
			return agent.Unavailable
		}
		break
	}
	if ctx.Err() != nil {
		return agent.Cancelled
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
