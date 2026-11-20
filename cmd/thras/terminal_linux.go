package main

import "golang.org/x/sys/unix"

const getTerminalMode = unix.TCGETS

func flushTerminalInput(fd int) error {
	return unix.IoctlSetInt(fd, unix.TCFLSH, unix.TCIFLUSH)
}
