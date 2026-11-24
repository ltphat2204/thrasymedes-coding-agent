//go:build darwin && cgo

package codemode

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#include <fcntl.h>
#include <spawn.h>
#include <stdlib.h>
#include <sys/types.h>

static int spawn_worker(const char *path, int input, int output, pid_t *pid) {
	posix_spawnattr_t attrs;
	posix_spawn_file_actions_t actions;
	int err = posix_spawnattr_init(&attrs);
	if (err != 0) return err;
	err = posix_spawn_file_actions_init(&actions);
	if (err != 0) {
		posix_spawnattr_destroy(&attrs);
		return err;
	}
	// Restrict inheritance atomically at spawn, including native descriptors
	// that were not opened with FD_CLOEXEC (e.g. the Darwin resolver socket).
	err = posix_spawnattr_setflags(&attrs, POSIX_SPAWN_CLOEXEC_DEFAULT | POSIX_SPAWN_SETSID);
	if (err == 0) err = posix_spawn_file_actions_addchdir_np(&actions, "/");
	for (int fd = 0; err == 0 && fd < 3; fd++) {
		err = posix_spawn_file_actions_addopen(&actions, fd, "/dev/null", O_RDWR, 0);
	}
	if (err == 0) err = posix_spawn_file_actions_adddup2(&actions, input, 3);
	if (err == 0) err = posix_spawn_file_actions_adddup2(&actions, output, 4);
	if (err == 0) {
		char *const argv[] = { (char *)path, "codemode-worker", NULL };
		char *const envp[] = { NULL };
		err = posix_spawn(pid, path, &actions, &attrs, argv, envp);
	}
	posix_spawn_file_actions_destroy(&actions);
	posix_spawnattr_destroy(&attrs);
	return err;
}
*/
import "C"

import (
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func startWorker(path string, input, output *os.File) (*os.Process, error) {
	if strings.IndexByte(path, 0) >= 0 {
		return nil, syscall.EINVAL
	}
	// Disjoint source descriptors ensure the file actions cannot overwrite a
	// pipe end before using it, even if the parent started with closed stdio.
	dup := func(f *os.File) (int, error) {
		fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 5)
		runtime.KeepAlive(f)
		return fd, err
	}
	in, err := dup(input)
	if err != nil {
		return nil, err
	}
	defer unix.Close(in)
	out, err := dup(output)
	if err != nil {
		return nil, err
	}
	defer unix.Close(out)

	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var pid C.pid_t
	if errno := syscall.Errno(C.spawn_worker(cpath, C.int(in), C.int(out), &pid)); errno != 0 {
		return nil, errno
	}
	// On Darwin FindProcess constructs an os.Process for the child PID.
	return os.FindProcess(int(pid))
}
