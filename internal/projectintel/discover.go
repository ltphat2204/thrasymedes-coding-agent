// Package projectintel inspects Node project metadata without executing it.
package projectintel

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	manifestLimit = 1 << 20
	readLimit     = 16 << 20
	entryLimit    = 4096
	depthLimit    = 24
	resultLimit   = 256
	scriptLimit   = 128
	labelLimit    = 256
)

type Package struct {
	Path    string   `json:"path"`
	Name    string   `json:"name,omitempty"`
	Scripts []string `json:"scripts,omitempty"`
}

type Project struct {
	Manager    string    `json:"manager,omitempty"`
	Lockfiles  []string  `json:"lockfiles,omitempty"`
	TypeScript []string  `json:"typescript_configs,omitempty"`
	Packages   []Package `json:"packages,omitempty"`
	Truncated  bool      `json:"truncated,omitempty"`
}

type discovery struct {
	Project
	entries int
	bytes   int
}

// Discover reads only conventional Node metadata in the selected directory and
// its declared workspace members. It never follows workspace links or launches code.
func Discover(root string) (Project, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Project{}, errors.New("could not resolve project directory")
	}
	fd, err := unix.Open(abs, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return Project{}, errors.New("project directory is unavailable")
	}
	dir := os.NewFile(uintptr(fd), abs)
	defer dir.Close()

	d := discovery{entries: entryLimit, bytes: readLimit}
	manifest := d.manifest(dir)
	if manifest != nil {
		d.addPackage(".", manifest)
	}
	var pm string
	_ = json.Unmarshal(manifest["packageManager"], &pm)
	d.Manager = strings.SplitN(pm, "@", 2)[0]
	if len(d.Manager) > labelLimit {
		d.Manager = ""
		d.Truncated = true
	}
	pnpm := regularAt(dir, "pnpm-workspace.yaml")
	lockManager, ambiguous := d.lockfiles(dir)
	if d.Manager == "" {
		switch {
		case pnpm:
			d.Manager = "pnpm"
		case !ambiguous:
			d.Manager = lockManager
		}
	}
	var patterns []string
	switch d.Manager {
	case "pnpm":
		if pnpm {
			patterns = pnpmPatterns(d.readMetadata(dir, "pnpm-workspace.yaml"))
		}
	case "npm":
		patterns = npmPatterns(manifest["workspaces"])
	case "":
		if !ambiguous {
			patterns = npmPatterns(manifest["workspaces"])
			if len(patterns) != 0 {
				d.Manager = "npm"
			}
		}
	}
	d.scan(dir, ".", 0, true, d.compilePatterns(patterns))
	firstMember := 0
	if manifest != nil {
		firstMember = 1
	}
	members := d.Packages[firstMember:]
	sort.Slice(members, func(i, j int) bool { return members[i].Path < members[j].Path })
	sort.Strings(d.TypeScript)
	return d.Project, nil
}

func (d *discovery) lockfiles(dir *os.File) (manager string, ambiguous bool) {
	for _, lock := range []struct{ name, manager string }{
		{"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"npm-shrinkwrap.json", "npm"},
		{"package-lock.json", "npm"}, {"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"},
	} {
		if regularAt(dir, lock.name) {
			d.Lockfiles = append(d.Lockfiles, lock.name)
			ambiguous = ambiguous || manager != "" && manager != lock.manager
			manager = lock.manager
		}
	}
	return manager, ambiguous
}

func (d *discovery) scan(dir *os.File, relative string, depth int, configDir bool, globs []workspaceGlob) {
	if configDir && regularAt(dir, "tsconfig.json") {
		d.addConfig(relative, "tsconfig.json")
	}
	if !configDir && !canDescend(globs) {
		return
	}
	if d.entries == 0 {
		d.Truncated = true
		return
	}
	entries, err := dir.Readdirnames(d.entries + 1)
	if len(entries) > d.entries {
		// Do not return an arbitrary filesystem-order subset of the directory.
		d.entries = 0
		d.Truncated = true
		return
	}
	d.entries -= len(entries)
	if err != nil && !errors.Is(err, io.EOF) {
		return
	}
	sort.Strings(entries)
	if configDir {
		for _, name := range entries {
			if name != "tsconfig.json" && strings.HasPrefix(name, "tsconfig.") &&
				strings.HasSuffix(name, ".json") && regularAt(dir, name) {
				d.addConfig(relative, name)
			}
		}
	}
	if !canDescend(globs) {
		return
	}
	for _, name := range entries {
		if excludedDir(name) {
			continue
		}
		next := advanceGlobs(globs, name)
		member, descend := includesDir(next), canDescend(next)
		if !member && !descend {
			continue
		}
		child := openAt(dir, name, unix.O_DIRECTORY)
		if child == nil {
			continue
		}
		if depth >= depthLimit || d.entries == 0 {
			child.Close()
			d.Truncated = true
			continue
		}
		if member {
			if manifest := d.manifest(child); manifest != nil {
				if len(d.Packages) == resultLimit {
					child.Close()
					d.Truncated = true
					return
				}
				d.addPackage(join(relative, name), manifest)
			} else {
				member = false
			}
		}
		d.scan(child, join(relative, name), depth+1, member, next)
		child.Close()
	}
}

func excludedDir(name string) bool {
	name = strings.ToLower(strings.TrimRight(name, ". "))
	return name == ".git" || name == "git~1" || name == "node_modules"
}

func join(dir, name string) string {
	if dir == "." {
		return name
	}
	return dir + "/" + name
}

func (d *discovery) addConfig(relative, name string) {
	if len(d.TypeScript) >= resultLimit {
		d.Truncated = true
		return
	}
	d.TypeScript = append(d.TypeScript, join(relative, name))
}

func (d *discovery) addPackage(path string, manifest map[string]json.RawMessage) {
	pkg := Package{Path: path}
	_ = json.Unmarshal(manifest["name"], &pkg.Name)
	if len(pkg.Name) > labelLimit {
		pkg.Name = ""
		d.Truncated = true
	}
	var scripts map[string]json.RawMessage
	_ = json.Unmarshal(manifest["scripts"], &scripts)
	for name, body := range scripts {
		if len(body) == 0 || body[0] != '"' {
			continue
		}
		if len(name) > labelLimit {
			d.Truncated = true
			continue
		}
		pkg.Scripts = append(pkg.Scripts, name)
	}
	sort.Strings(pkg.Scripts)
	if len(pkg.Scripts) > scriptLimit {
		pkg.Scripts = pkg.Scripts[:scriptLimit]
		d.Truncated = true
	}
	d.Packages = append(d.Packages, pkg)
}

func (d *discovery) manifest(dir *os.File) map[string]json.RawMessage {
	var manifest map[string]json.RawMessage
	if json.Unmarshal(d.readMetadata(dir, "package.json"), &manifest) != nil {
		return nil
	}
	return manifest
}

func (d *discovery) readMetadata(dir *os.File, name string) []byte {
	if !regularAt(dir, name) {
		return nil
	}
	f := openAt(dir, name, unix.O_NONBLOCK)
	if f == nil {
		return nil
	}
	defer f.Close()
	var info unix.Stat_t
	if unix.Fstat(int(f.Fd()), &info) != nil || !regularSingleLink(info) {
		return nil
	}
	limit := min(manifestLimit, d.bytes)
	if info.Size > int64(limit) || d.bytes == 0 {
		d.Truncated = true
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	d.bytes = max(0, d.bytes-len(data))
	if len(data) > limit {
		d.Truncated = true
		return nil
	}
	if err != nil {
		return nil
	}
	return data
}

// All workspace opens address a single component relative to an already-open
// directory, so a linked intermediate path cannot redirect the inspection.
func openAt(dir *os.File, name string, flags int) *os.File {
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|flags, 0)
	if err != nil {
		return nil
	}
	return os.NewFile(uintptr(fd), name)
}

func regularAt(dir *os.File, name string) bool {
	var info unix.Stat_t
	return unix.Fstatat(int(dir.Fd()), name, &info, unix.AT_SYMLINK_NOFOLLOW) == nil && regularSingleLink(info)
}

func regularSingleLink(info unix.Stat_t) bool {
	return info.Mode&unix.S_IFMT == unix.S_IFREG && info.Nlink == 1
}
