//go:build darwin && cgo

package codemode

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#include <errno.h>
#include <sandbox.h>
#include <sys/resource.h>
#include <sys/wait.h>
#include <unistd.h>

static int disable_core_dumps(void) {
	struct rlimit limit = { 0, 0 };
	return setrlimit(RLIMIT_CORE, &limit) == 0 ? 0 : errno;
}

// The binary and Go runtime are already loaded when this runs. The worker
// grants no path, socket, Mach service or process exception. Anonymous pipes
// inherited before confinement are the one private broker capability.
static int confine(char **error) {
	return sandbox_init("(version 1) (deny default)", 0, error);
}

static int probe_fork(void) {
	pid_t pid = fork();
	if (pid == -1) return errno;
	if (pid == 0) _exit(0);
	while (waitpid(pid, 0, 0) == -1 && errno == EINTR) {}
	return 0;
}

static int probe_exec(void) {
	char *const argv[] = { "/usr/bin/true", 0 };
	char *const envp[] = { 0 };
	// If this succeeds the worker is replaced and never acknowledges the probe.
	execve(argv[0], argv, envp);
	return errno;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

const seatbeltAvailable = true

func detachWorker(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func verifyDescriptors() error {
	// Go-created files are close-on-exec, but native code or the app's parent
	// could have left additional rights open without FD_CLOEXEC. Seatbelt
	// alone does not revoke all pre-opened descriptors, so reject such a launch.
	entries, err := os.ReadDir("/dev/fd")
	if err != nil {
		return fmt.Errorf("inspect inherited worker descriptors: %w", err)
	}
	for _, entry := range entries {
		fd, err := strconv.Atoi(entry.Name())
		if err != nil || fd <= 4 {
			continue
		}
		flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
		if errors.Is(err, unix.EBADF) { // the directory descriptor itself is now closed
			continue
		}
		if err != nil || flags&unix.FD_CLOEXEC == 0 {
			return errors.New("unexpected inherited Code Mode worker descriptor")
		}
	}
	var null unix.Stat_t
	if err := unix.Stat("/dev/null", &null); err != nil {
		return fmt.Errorf("identify worker null stdio: %w", err)
	}
	for fd := 0; fd < 3; fd++ {
		var stat unix.Stat_t
		if err := unix.Fstat(fd, &stat); err != nil || stat.Mode&unix.S_IFMT != unix.S_IFCHR || stat.Rdev != null.Rdev {
			return errors.New("Code Mode worker stdio must be disconnected")
		}
	}
	return nil
}

func confine() error {
	if errno := syscall.Errno(C.disable_core_dumps()); errno != 0 {
		return fmt.Errorf("disable worker core dumps: %w", errno)
	}
	var message *C.char
	rc := C.confine(&message)
	if message != nil {
		defer C.sandbox_free_error(message)
	}
	if rc != 0 {
		// sandbox_init's multiline diagnostic is intended for developers.
		return errors.New("macOS declined the deny-default Seatbelt profile")
	}
	return nil
}

func permissionDenied(err error) bool {
	return errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES)
}

func proveDenials(msg launchMessage) error {
	dir := msg.Fixture
	if msg.Nonce == "" || !filepath.IsAbs(dir) || msg.Port < 1 || msg.Port > 65535 {
		return errors.New("invalid isolation probe challenge")
	}
	if err := deniedOpen(filepath.Join(dir, "readable"), os.O_RDONLY); !permissionDenied(err) {
		return fmt.Errorf("filesystem read was not denied (%v)", err)
	}
	if err := deniedOpen(filepath.Join(dir, "readable"), os.O_WRONLY); !permissionDenied(err) {
		return fmt.Errorf("filesystem write was not denied (%v)", err)
	}
	if err := deniedOpen(filepath.Join(dir, "new"), os.O_WRONLY|os.O_CREATE|os.O_EXCL); !permissionDenied(err) {
		return fmt.Errorf("filesystem creation was not denied (%v)", err)
	}
	if err := probeNetwork(msg.Port); err != nil {
		return err
	}
	if err := errnoError(C.probe_fork()); !permissionDenied(err) {
		return fmt.Errorf("process fork was not denied (%v)", err)
	}
	if err := errnoError(C.probe_exec()); !permissionDenied(err) {
		return fmt.Errorf("process exec was not denied (%v)", err)
	}
	return nil
}

func errnoError(v C.int) error {
	if v == 0 {
		return nil
	}
	return syscall.Errno(v)
}

func deniedOpen(path string, flags int) error {
	f, err := os.OpenFile(path, flags, 0600)
	if err == nil {
		f.Close()
	}
	return err
}

func probeNetwork(port int) error {
	addr := [4]byte{127, 0, 0, 1}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM, unix.IPPROTO_TCP)
	if permissionDenied(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cannot test worker network isolation: %w", err)
	}
	defer unix.Close(fd)
	if err := unix.Connect(fd, &unix.SockaddrInet4{Port: port, Addr: addr}); !permissionDenied(err) {
		return fmt.Errorf("outbound network was not denied (%v)", err)
	}
	if err := unix.Bind(fd, &unix.SockaddrInet4{Addr: addr}); !permissionDenied(err) {
		return fmt.Errorf("network bind was not denied (%v)", err)
	}
	return nil
}
