package provider

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const maxConfigBytes = 128 << 10
const configName = "config.yaml"

var configDirectories = [...]string{".config", "thras"}

type configTree struct {
	path     string
	parents  []os.FileInfo
	dirs     []*os.File
	ids      []os.FileInfo
	file     os.FileInfo
	fileStat unix.Stat_t
	data     []byte
}

func (t *configTree) close() {
	for _, d := range t.dirs {
		d.Close()
	}
}

func (t *configTree) dirFD() int { return int(t.dirs[len(t.dirs)-1].Fd()) }

func trustedConfigHome(workspace string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", errUntrustedConfig
	}
	if workspace == "" {
		workspace, err = os.Getwd()
		if err != nil {
			return "", errUntrustedConfig
		}
	}
	if !outsideWorkspace(filepath.Join(home, ".config", "thras"), workspace) {
		return "", errUntrustedConfig
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil || !outsideWorkspace(filepath.Join(home, ".config", "thras"), workspace) {
		return "", errUntrustedConfig
	}
	return home, nil
}

func (t *configTree) addDir(fd int) error {
	dir := os.NewFile(uintptr(fd), "user configuration directory")
	t.dirs = append(t.dirs, dir)
	info, err := dir.Stat()
	if err != nil || !info.IsDir() || !trustedConfigOwner(info) {
		return errUntrustedConfig
	}
	t.ids = append(t.ids, info)
	return nil
}

const configDirFlags = unix.O_RDONLY | unix.O_CLOEXEC | unix.O_DIRECTORY | unix.O_NOFOLLOW

func readConfigTree(workspace string) (tree *configTree, resultErr error) {
	home, err := trustedConfigHome(workspace)
	if err != nil {
		return nil, err
	}
	t := &configTree{path: home}
	defer func() {
		if resultErr != nil {
			t.close()
		}
	}()
	fd, parents, err := openConfigHome(home)
	if err != nil || t.addDir(fd) != nil {
		return nil, errUntrustedConfig
	}
	t.parents = parents
	for _, name := range configDirectories {
		fd, err := unix.Openat(t.dirFD(), name, configDirFlags, 0)
		if errors.Is(err, unix.ENOENT) {
			return t, nil
		}
		if err != nil || t.addDir(fd) != nil {
			return nil, errUntrustedConfig
		}
	}
	var before unix.Stat_t
	if err := unix.Fstatat(t.dirFD(), configName, &before, unix.AT_SYMLINK_NOFOLLOW); errors.Is(err, unix.ENOENT) {
		return t, nil
	} else if err != nil || before.Mode&unix.S_IFMT != unix.S_IFREG || before.Nlink != 1 || before.Uid != uint32(os.Geteuid()) || before.Mode&0022 != 0 {
		return nil, errUntrustedConfig
	}
	fd, err = unix.Openat(t.dirFD(), configName, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, errUntrustedConfig
	}
	f := os.NewFile(uintptr(fd), configName)
	defer f.Close()
	info, err := f.Stat()
	var after unix.Stat_t
	if err != nil || !trustedConfigFile(info) || unix.Fstat(fd, &after) != nil || !sameConfigStat(before, after) {
		return nil, errUntrustedConfig
	}
	data, err := io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	var final unix.Stat_t
	if err != nil || len(data) > maxConfigBytes || unix.Fstatat(t.dirFD(), configName, &final, unix.AT_SYMLINK_NOFOLLOW) != nil {
		return nil, errUntrustedConfig
	}
	// Reading can advance atime. Compare data-relevant metadata only.
	if !sameConfigStat(after, final) {
		return nil, errUntrustedConfig
	}
	t.file, t.fileStat, t.data = info, final, data
	return t, nil
}

// Walk the resolved home from /, refusing symlinks introduced after
// resolution. System-owned sticky ancestors (e.g. /tmp) are allowed: each
// child still needs to be owned by this user or root.
func openConfigHome(home string) (int, []os.FileInfo, error) {
	fd, err := unix.Open("/", configDirFlags, 0)
	if err != nil {
		return -1, nil, errUntrustedConfig
	}
	var parents []os.FileInfo
	for _, name := range strings.Split(strings.TrimPrefix(home, "/"), "/") {
		if name == "" {
			continue
		}
		parent := os.NewFile(uintptr(fd), "configuration ancestor")
		info, err := parent.Stat()
		if err != nil || !trustedConfigAncestor(info) {
			parent.Close()
			return -1, nil, errUntrustedConfig
		}
		parents = append(parents, info)
		fd, err = unix.Openat(fd, name, configDirFlags, 0)
		parent.Close()
		if err != nil {
			return -1, nil, errUntrustedConfig
		}
	}
	return fd, parents, nil
}

func trustedConfigAncestor(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.IsDir() && (stat.Uid == 0 || stat.Uid == uint32(os.Geteuid())) &&
		(info.Mode().Perm()&0022 == 0 || info.Mode()&os.ModeSticky != 0)
}

func sameConfigStat(a, b unix.Stat_t) bool {
	return a.Dev == b.Dev && a.Ino == b.Ino && a.Mode == b.Mode && a.Nlink == b.Nlink &&
		a.Uid == b.Uid && a.Gid == b.Gid && a.Size == b.Size && a.Mtim == b.Mtim && a.Ctim == b.Ctim
}
