// Package guidance resolves local, bounded instructions, skills, and preferences.
// These resources supply context only; they never grant broker authority.
package guidance

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
)

// Workspace canonicalizes the starting directory and finds the nearest Git
// workspace without invoking Git or consulting repository configuration.
// Outside Git the starting directory is the workspace.
func Workspace(start string) (string, error) {
	var err error
	if start == "" {
		start, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	start, err = filepath.Abs(start)
	if err != nil {
		return "", err
	}
	if inGitMetadata(start) {
		return "", errors.New("cannot select a workspace from inside Git metadata")
	}
	start, err = filepath.EvalSymlinks(start)
	if err != nil {
		return "", err
	}
	if inGitMetadata(start) {
		return "", errors.New("cannot select a workspace from inside Git metadata")
	}
	if info, err := os.Stat(start); err != nil || !info.IsDir() {
		return "", errors.New("could not identify the workspace directory")
	}
	for dir := start; ; dir = filepath.Dir(dir) {
		_, err := os.Lstat(filepath.Join(dir, ".git"))
		// Any marker claims this boundary. Do not follow it or skip over an
		// unsafe one; the broker owns checkout and linked-worktree validation.
		if err == nil {
			return dir, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if filepath.Dir(dir) == dir {
			return start, nil
		}
	}
}

func inGitMetadata(path string) bool {
	for _, part := range strings.Split(path, string(filepath.Separator)) {
		if strings.EqualFold(part, ".git") {
			return true
		}
	}
	return false
}

// openWorkspace opens the canonical endpoint without accepting a symlink swap
// of that endpoint between resolution and the resource read.
func openWorkspace(path string) (*os.Root, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() {
		return nil, errors.New("unsafe workspace directory")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	after, err := root.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		root.Close()
		return nil, errors.New("workspace directory changed while opening resources")
	}
	return root, nil
}

func owned(info os.FileInfo) bool {
	id, ok := info.Sys().(*syscall.Stat_t)
	return ok && id.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0022 == 0
}

func safeRegular(info os.FileInfo, trusted bool) bool {
	id, ok := info.Sys().(*syscall.Stat_t)
	return info.Mode().IsRegular() && ok && id.Nlink == 1 && (!trusted || owned(info))
}

// Open every directory component relative to an already-open root and reject
// both preexisting symlinks and a swap to a different directory during open.
func openDir(root *os.Root, name string, trusted, create bool) (*os.Root, error) {
	if create {
		if err := root.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() || (trusted && !owned(before)) {
		return nil, fmt.Errorf("unsafe resource directory %q", name)
	}
	sub, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	after, err := sub.Stat(".")
	if err != nil || !os.SameFile(before, after) || (trusted && !owned(after)) {
		sub.Close()
		return nil, fmt.Errorf("resource directory changed: %q", name)
	}
	return sub, nil
}

// Match the trusted user configuration location and ownership rules: canonical
// home, no group/other writes, no symlinked config components, no workspace-
// controlled config (including a spelling that aliases the workspace root).
func configRoot(workspace string, create bool) (*os.Root, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil, errors.New("could not determine trusted user home")
	}
	ws, err := os.Stat(workspace)
	if err != nil {
		return nil, err
	}
	outside := func(home string) bool {
		for p := filepath.Join(home, ".config", "thras"); ; p = filepath.Dir(p) {
			info, err := os.Stat(p)
			if (err == nil && os.SameFile(info, ws)) || (err != nil && !errors.Is(err, os.ErrNotExist)) {
				return false
			}
			if filepath.Dir(p) == p {
				return true
			}
		}
	}
	if !outside(home) {
		return nil, errors.New("user config may not be inside the workspace")
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return nil, err
	}
	if !outside(home) {
		return nil, errors.New("user config may not be inside the workspace")
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	if info, err := root.Stat("."); err != nil || !owned(info) {
		root.Close()
		return nil, errors.New("user home is not trusted")
	}
	for _, part := range []string{".config", "thras"} {
		next, err := openDir(root, part, true, create)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = next
	}
	return root, nil
}

func openFile(root *os.Root, name string, trusted bool) (*os.File, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !safeRegular(info, trusted) {
		return nil, fmt.Errorf("unsafe resource file %q", name)
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) || !safeRegular(opened, trusted) {
		file.Close()
		return nil, fmt.Errorf("resource file changed: %q", name)
	}
	return file, nil
}

func boundedText(reader io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("resource exceeds %d byte limit", max)
	}
	if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return nil, errors.New("resource is not UTF-8 text")
	}
	return data, nil
}

func readText(root *os.Root, name string, trusted bool, max int64) ([]byte, error) {
	file, err := openFile(root, name, trusted)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return boundedText(file, max)
}
