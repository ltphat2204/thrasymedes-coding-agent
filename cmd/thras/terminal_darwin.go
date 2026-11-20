package main

import "golang.org/x/sys/unix"

const getTerminalMode = unix.TIOCGETA

func flushTerminalInput(fd int) error {
	const fread = 1 // <sys/file.h>: flush the terminal input queue
	return unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, fread)
}
