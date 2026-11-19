package session

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

var errPoolState = errors.New("could not read or update private custom pool assignment state")

// AssignPool serializes selection and session header creation for one alias.
// start must only open local session state, never run inference or tools. The
// header is synced before advancing the cursor. A crash between those writes
// can leave an unused header; no inference starts until both writes succeed.
func AssignPool(workspace os.FileInfo, alias string, count int, start func(int) (*Log, error)) error {
	dir, err := sessionDir(workspace, true)
	if err != nil {
		return err
	}
	prefix := filepath.Join(dir, fmt.Sprintf("pool-%x", sha256.Sum256([]byte(alias))))
	lock, err := openPoolFile(prefix+".lock", unix.O_CREAT|unix.O_RDWR)
	if err != nil {
		return errPoolState
	}
	defer lock.Close()
	for {
		err := unix.Flock(int(lock.Fd()), unix.LOCK_EX)
		if err == nil {
			break
		}
		if err != unix.EINTR {
			return errPoolState
		}
	}
	path := prefix + ".cursor"
	next, err := readPoolCursor(path)
	if err != nil {
		return errPoolState
	}
	index := int(next % uint64(count))
	log, err := start(index)
	if err != nil {
		return err
	}
	if syncDirectory(filepath.Join(dir, log.ID)) != nil ||
		writePoolCursor(dir, path, uint64(index+1)%uint64(count)) != nil {
		return errPoolState
	}
	return nil
}

func openPoolFile(path string, flags int) (*os.File, error) {
	fd, err := unix.Open(path, flags|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !private(info) || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		f.Close()
		return nil, errPoolState
	}
	return f, nil
}

func readPoolCursor(path string) (uint64, error) {
	f, err := openPoolFile(path, unix.O_RDONLY)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 9))
	if err != nil || len(data) != 8 {
		return 0, errPoolState
	}
	return binary.BigEndian.Uint64(data), nil
}

func writePoolCursor(dir, path string, next uint64) error {
	f, err := os.CreateTemp(dir, ".pool-cursor-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(binary.BigEndian.AppendUint64(nil, next))
	syncErr := f.Sync()
	closeErr := f.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	return syncDirectory(dir)
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
