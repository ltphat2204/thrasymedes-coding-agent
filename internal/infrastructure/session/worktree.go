package session

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const (
	WorkspaceDirect   = "direct"
	WorkspaceWorktree = "worktree"
)

// ManagedWorktree pins the Git registration as well as the checkout directory
// (whose identity is already in Header). A gitfile alone is not authorization.
type ManagedWorktree struct {
	GitDir string       `json:"git_dir"`
	Admin  FileIdentity `json:"admin"`
	Common FileIdentity `json:"common"`
	Link   FileIdentity `json:"link"`
	Token  string       `json:"token"`
}

type FileIdentity struct {
	Device uint64 `json:"device"`
	Inode  uint64 `json:"inode"`
}

func IdentifyFile(info os.FileInfo) FileIdentity {
	st := info.Sys().(*syscall.Stat_t)
	return FileIdentity{Device: uint64(st.Dev), Inode: uint64(st.Ino)}
}

var errWorktree = errors.New("managed worktree is missing, moved, replaced, or unverified; use the original checkout")

// VerifyWorkspace validates the workspace identity on an already open handle.
func VerifyWorkspace(root *os.Root, saved Header) error {
	switch saved.WorkspaceMode {
	case WorkspaceWorktree:
		return VerifyWorktree(root, saved)
	case "", WorkspaceDirect:
		info, err := root.Stat(".")
		if err == nil && root.Name() == saved.Workspace && saved.ManagedWorktree == nil &&
			IdentifyFile(info) == (FileIdentity{saved.Device, saved.Inode}) {
			return nil
		}
	}
	return errors.New("session workspace differs; use the original workspace directory")
}

// NewWorktreeDirectory makes a private persistent destination outside the
// source checkout, next to but not inside the private session journal area.
func NewWorktreeDirectory(source os.FileInfo) (string, error) {
	dir, err := sessionDir(source, true)
	if err != nil {
		return "", err
	}
	parent := filepath.Join(filepath.Dir(dir), "worktrees")
	if err := requireOutside(parent, source); err != nil {
		return "", err
	}
	if err := os.Mkdir(parent, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", errors.New("could not create the managed worktree directory")
	}
	if !privateDir(parent) {
		return "", errors.New("managed worktree directory is not private")
	}
	parent, err = filepath.EvalSymlinks(parent)
	if err != nil {
		return "", errors.New("could not verify the managed worktree directory")
	}
	path, err := os.MkdirTemp(parent, "thras-")
	if err != nil {
		return "", errors.New("could not reserve the managed checkout")
	}
	return path, nil
}

const worktreeMarker = "thras-managed"

// RegisterWorktree marks the registration just created by Git. This marker
// distinguishes a newly created registration even if inodes get reused.
func RegisterWorktree(root *os.Root, gitDir string) (*ManagedWorktree, error) {
	var nonce [16]byte
	rand.Read(nonce[:])
	return inspectWorktree(root, gitDir, hex.EncodeToString(nonce[:]), true)
}

func inspectWorktree(root *os.Root, gitDir, token string, register bool) (*ManagedWorktree, error) {
	common := filepath.Dir(filepath.Dir(gitDir))
	if !filepath.IsAbs(gitDir) || filepath.Base(filepath.Dir(gitDir)) != "worktrees" ||
		filepath.Base(common) != ".git" || filepath.Clean(gitDir) != gitDir {
		return nil, errWorktree
	}
	resolved, err := filepath.EvalSymlinks(gitDir)
	if err != nil || resolved != gitDir {
		return nil, errWorktree
	}
	link, err := matchWorktreeFile(root, ".git", "gitdir: "+gitDir+"\n")
	if err != nil {
		return nil, err
	}
	admin, err := os.OpenRoot(gitDir)
	if err != nil {
		return nil, errWorktree
	}
	defer admin.Close()
	adminInfo, err := admin.Stat(".")
	if err != nil {
		return nil, errWorktree
	}
	commonInfo, err := os.Lstat(common)
	if err != nil || !commonInfo.IsDir() {
		return nil, errWorktree
	}
	if _, err := matchWorktreeFile(admin, "gitdir", filepath.Join(root.Name(), ".git")+"\n"); err != nil {
		return nil, err
	}
	if _, err := matchWorktreeFile(admin, "commondir", "../..\n"); err != nil {
		return nil, err
	}
	if head, err := admin.Lstat("HEAD"); err != nil || !head.Mode().IsRegular() {
		return nil, errWorktree
	}
	if register {
		mark, err := admin.OpenFile(worktreeMarker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, errWorktree
		}
		_, writeErr := io.WriteString(mark, token+"\n")
		if err := errors.Join(writeErr, mark.Sync(), mark.Close()); err != nil {
			return nil, errWorktree
		}
	} else if _, err := matchWorktreeFile(admin, worktreeMarker, token+"\n"); err != nil {
		return nil, err
	}
	return &ManagedWorktree{
		GitDir: gitDir, Admin: IdentifyFile(adminInfo), Common: IdentifyFile(commonInfo), Link: link, Token: token,
	}, nil
}

// VerifyWorktree checks the open checkout and both directions of the Git link
// without running Git. The journal's identities must match; nothing is recreated.
func VerifyWorktree(root *os.Root, saved Header) error {
	if saved.WorkspaceMode != WorkspaceWorktree || saved.ManagedWorktree == nil ||
		root.Name() != saved.Workspace || !validID.MatchString(saved.ManagedWorktree.Token) {
		return errWorktree
	}
	info, err := root.Stat(".")
	if err != nil || IdentifyFile(info) != (FileIdentity{saved.Device, saved.Inode}) {
		return errWorktree
	}
	current, err := os.Lstat(saved.Workspace)
	if err != nil || !current.IsDir() || !os.SameFile(current, info) {
		return errWorktree
	}
	registration, err := inspectWorktree(root, saved.ManagedWorktree.GitDir, saved.ManagedWorktree.Token, false)
	if err != nil || *registration != *saved.ManagedWorktree {
		return errWorktree
	}
	return nil
}

func matchWorktreeFile(root *os.Root, name, want string) (FileIdentity, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return FileIdentity{}, errWorktree
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return FileIdentity{}, errWorktree
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(len(want))+1))
	if err != nil || string(data) != want {
		return FileIdentity{}, errWorktree
	}
	return IdentifyFile(info), nil
}
