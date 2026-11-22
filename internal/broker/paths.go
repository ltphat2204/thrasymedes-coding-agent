package broker

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Ensure the canonical pathname still names the directory held by the broker.
func (b *Workspace) workspaceStillSelected() bool {
	rootInfo, err := b.workspace.Stat(".")
	if err != nil {
		return false
	}
	selected, err := os.Lstat(b.workspace.Name())
	return err == nil && selected.IsDir() && os.SameFile(selected, rootInfo)
}

func gitName(part string) bool {
	name := strings.TrimRight(part, ". ")
	return strings.EqualFold(name, ".git") || strings.EqualFold(name, "git~1")
}

var missingWorkspacePath = errors.New("workspace path is not accessible")

func checkedComponent(root *os.Root, name string) (os.FileInfo, error) {
	if gitName(name) {
		return nil, errors.New("Git metadata is excluded from workspace tools")
	}
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, missingWorkspacePath
	}
	if err != nil {
		return nil, errors.New("workspace path is not accessible")
	}
	// Ask the filesystem whether this spelling aliases the literal .git.
	if git, err := root.Lstat(".git"); err == nil && os.SameFile(info, git) {
		return nil, errors.New("Git metadata is excluded from workspace tools")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("symbolic links are excluded from workspace tools")
	}
	return info, nil
}

// Return an owned handle for the leaf's checked parent and the leaf name.
func (b *Workspace) checkedParent(path string) (*os.Root, string, error) {
	if !validPath(path) {
		return nil, "", errors.New("path must be clean and relative to the workspace")
	}
	root, err := b.workspace.OpenRoot(".")
	if err != nil {
		return nil, "", errors.New("could not open workspace directory")
	}
	defer func() {
		if root != nil {
			root.Close()
		}
	}()
	parts := strings.Split(path, "/")
	for _, part := range parts[:len(parts)-1] {
		if b.unsupportedPathRoot(root) {
			return nil, "", errors.New("Git metadata or unsupported Git checkout layout")
		}
		info, err := checkedComponent(root, part)
		if err != nil {
			return nil, "", err
		}
		child, err := openCheckedDirectory(root, part, info)
		if err != nil {
			return nil, "", err
		}
		root.Close()
		root = child
	}
	if b.unsupportedPathRoot(root) {
		return nil, "", errors.New("Git metadata or unsupported Git checkout layout")
	}
	parent := root
	root = nil
	return parent, parts[len(parts)-1], nil
}

func openCheckedDirectory(parent *os.Root, name string, info os.FileInfo) (*os.Root, error) {
	if !info.IsDir() {
		return nil, errors.New("workspace path must descend through directories")
	}
	child, err := parent.OpenRoot(name)
	if err != nil {
		return nil, errors.New("could not open workspace directory")
	}
	opened, err := child.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		child.Close()
		return nil, errors.New("workspace directory changed during inspection")
	}
	return child, nil
}

func openRegular(parent *os.Root, name string) (*os.File, os.FileInfo, error) {
	info, err := checkedComponent(parent, name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errors.New("workspace tools require a regular file")
	}
	// A FIFO swapped in after Lstat must not stall an open.
	file, err := parent.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, errors.New("could not open workspace file")
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() || opened.Sys().(*syscall.Stat_t).Nlink != 1 {
		file.Close()
		return nil, nil, errors.New("workspace tools require an unchanged regular file without hard links")
	}
	return file, opened, nil
}

func unsupportedGit(root *os.Root) bool {
	// Refuse gitfiles and linked/common directory pointers without following
	// them. A separate or bare metadata directory is excluded by its layout.
	if git, err := root.Lstat(".git"); err == nil {
		if !git.IsDir() {
			return true
		}
		if _, err := root.Lstat(".git/commondir"); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return true
	}
	_, head := root.Lstat("HEAD")
	if head != nil {
		return false
	}
	_, common := root.Lstat("commondir")
	_, objects := root.Lstat("objects")
	_, refs := root.Lstat("refs")
	return common == nil || (objects == nil && refs == nil)
}

func hasGitAncestor(workspace string) bool {
	for path := workspace; filepath.Dir(path) != path; {
		child := filepath.Base(path)
		path = filepath.Dir(path)
		root, err := os.OpenRoot(path)
		if err != nil {
			continue
		}
		metadata := unsupportedGit(root)
		if git, err := root.Lstat(".git"); err == nil {
			if info, err := root.Lstat(child); err == nil && os.SameFile(info, git) {
				metadata = true
			}
		}
		root.Close()
		if metadata {
			return true
		}
	}
	return false
}
