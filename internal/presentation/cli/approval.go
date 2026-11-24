package cli

import (
	"context"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/usecase/agent"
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
		return readDecision(ctx, in)
	}
}

func readDecision(ctx context.Context, fd int) agent.Decision {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	var line [256]byte
	for ctx.Err() == nil {
		ready, err := unix.Poll(fds, 25)
		if err == unix.EINTR || err == nil && ready == 0 {
			continue
		}
		if err != nil || fds[0].Revents&unix.POLLIN == 0 {
			return agent.Unavailable
		}
		if ctx.Err() != nil {
			break
		}
		n, err := readReadyTTY(fd, line[:])
		if err == unix.EAGAIN || err == unix.EINTR {
			continue
		}
		if err != nil || n == 0 || line[n-1] != '\n' {
			return agent.Unavailable
		}
		if string(line[:n]) == "yes\n" {
			return agent.Approved
		}
		return agent.Denied
	}
	return agent.Cancelled
}

func readReadyTTY(fd int, line []byte) (int, error) {
	// A terminal flush can consume a ready line before read. Use nonblocking
	// mode only for the syscall so the shell does not inherit changed flags.
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0)
	if err != nil {
		return 0, err
	}
	if flags&unix.O_NONBLOCK != 0 {
		return unix.Read(fd, line)
	}
	if _, err := unix.FcntlInt(uintptr(fd), unix.F_SETFL, flags|unix.O_NONBLOCK); err != nil {
		return 0, err
	}
	n, err := unix.Read(fd, line)
	if _, restoreErr := unix.FcntlInt(uintptr(fd), unix.F_SETFL, flags); restoreErr != nil {
		return 0, restoreErr
	}
	return n, err
}
