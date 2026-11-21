package projectmemory

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

const maxStore = 1 << 20

// Location uses the canonical selected workspace, not the Git common directory.
// Worktrees therefore cannot see each other's records or the source checkout's.
func location(workspace string) (root, dir *os.Root, filename string, err error) {
	if !filepath.IsAbs(workspace) {
		return nil, nil, "", errors.New("memory needs a selected workspace")
	}
	workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		return nil, nil, "", errors.New("could not locate memory workspace")
	}
	root, err = os.OpenRoot(workspace)
	if err != nil {
		return nil, nil, "", errors.New("could not open memory workspace")
	}
	ok := false
	defer func(r *os.Root) {
		if !ok {
			r.Close()
		}
	}(root)
	info, err := root.Stat(".")
	if err != nil {
		return nil, nil, "", err
	}
	identity, okIdentity := info.Sys().(*syscall.Stat_t)
	if !okIdentity {
		return nil, nil, "", errors.New("could not identify memory workspace")
	}
	filename = fmt.Sprintf("%x.json", sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%d", workspace, identity.Dev, identity.Ino)))
	path, err := statePath(info)
	if err != nil {
		return nil, nil, "", err
	}
	dir, err = openState(path, false)
	if err != nil {
		return nil, nil, "", err
	}
	ok = true
	return root, dir, filename, nil
}

func statePath(workspace os.FileInfo) (string, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errors.New("cannot locate private memory state; set HOME or XDG_STATE_HOME")
		}
		base = filepath.Join(home, ".local", "state")
	}
	path := filepath.Join(base, "thras", "memory")
	// Verify the resolved existing ancestor and its parents, including aliases on
	// case-insensitive filesystems. Missing state is not created by reads.
	ancestor := path
	for {
		resolved, err := filepath.EvalSymlinks(ancestor)
		if err == nil {
			for {
				info, err := os.Stat(resolved)
				if err != nil {
					return "", errors.New("cannot verify private memory state")
				}
				if os.SameFile(info, workspace) {
					return "", errors.New("memory state must be outside the workspace; set XDG_STATE_HOME")
				}
				parent := filepath.Dir(resolved)
				if parent == resolved {
					return path, nil
				}
				resolved = parent
			}
		}
		parent := filepath.Dir(ancestor)
		if !errors.Is(err, os.ErrNotExist) || parent == ancestor {
			return "", errors.New("cannot verify private memory state")
		}
		ancestor = parent
	}
}

func private(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0077 == 0
}

func openState(path string, create bool) (*os.Root, error) {
	parent := filepath.Dir(path)
	if create && os.MkdirAll(filepath.Dir(parent), 0700) != nil {
		return nil, errors.New("could not create memory state directory")
	}
	for _, current := range []string{parent, path} {
		if create {
			if err := os.Mkdir(current, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return nil, errors.New("could not create memory state directory")
			}
		}
		info, err := os.Lstat(current)
		if !create && errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil || !info.IsDir() || !private(info) {
			return nil, errors.New("memory state directory is not private")
		}
	}
	dir, err := os.OpenRoot(path)
	if err != nil {
		return nil, errors.New("could not open private memory directory")
	}
	before, checkErr := os.Lstat(path)
	after, statErr := dir.Stat(".")
	if checkErr != nil || statErr != nil || !before.IsDir() || !os.SameFile(before, after) || !private(after) {
		dir.Close()
		return nil, errors.New("private memory directory changed during open")
	}
	return dir, nil
}

func stateFile(dir *os.Root, name string, flags int) (*os.File, error) {
	f, err := dir.OpenFile(name, flags|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && info.Mode().IsRegular() && private(info) && info.Sys().(*syscall.Stat_t).Nlink <= 1 {
		return f, nil
	}
	f.Close()
	return nil, errors.New("memory state file is not private")
}

func load(dir *os.Root, filename string) ([]Record, error) {
	if dir == nil {
		return nil, nil
	}
	f, err := stateFile(dir, filename, os.O_RDONLY)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("could not open private memory state")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxStore+1))
	if err != nil || len(data) > maxStore {
		return nil, errors.New("could not read bounded memory state")
	}
	var records []Record
	invalid := errors.New("invalid project memory state")
	if json.Unmarshal(data, &records) != nil || len(records) > maxRecords {
		return nil, invalid
	}
	seen := make(map[string]bool)
	for _, r := range records {
		if validate(r) != nil || seen[r.ID] || r.CreatedAt.IsZero() || r.ReviewedAt.IsZero() || r.SourceChangedAt.IsZero() || len(r.SourceSHA256) != 64 {
			return nil, invalid
		}
		seen[r.ID] = true
	}
	return records, nil
}

func mutate(workspace, id string, add bool, change func(*os.Root, Record) (Record, error)) (Record, error) {
	if !validID.MatchString(id) {
		return Record{}, errors.New("invalid memory ID")
	}
	root, dir, filename, err := location(workspace)
	if err != nil {
		return Record{}, err
	}
	defer root.Close()
	if dir == nil {
		if !add {
			return Record{}, errors.New("memory record not found")
		}
		info, err := root.Stat(".")
		if err != nil {
			return Record{}, err
		}
		path, err := statePath(info)
		if err != nil {
			return Record{}, err
		}
		dir, err = openState(path, true)
		if err != nil {
			return Record{}, err
		}
	}
	defer dir.Close()
	lock, err := stateFile(dir, filename+".lock", os.O_CREATE|os.O_RDWR)
	if err != nil {
		return Record{}, errors.New("could not open memory state lock")
	}
	defer lock.Close()
	for {
		err = unix.Flock(int(lock.Fd()), unix.LOCK_EX)
		if err != unix.EINTR {
			break
		}
	}
	if err != nil {
		return Record{}, errors.New("could not lock project memory")
	}
	records, err := load(dir, filename)
	if err != nil {
		return Record{}, err
	}
	index := 0
	for index < len(records) && records[index].ID != id {
		index++
	}
	exists := index < len(records)
	if add && exists {
		return Record{}, errors.New("memory ID already exists; use update")
	}
	if !add && !exists {
		return Record{}, errors.New("memory record not found")
	}
	var old Record
	if exists {
		old = records[index]
	} else if len(records) == maxRecords {
		return Record{}, errors.New("project memory is full; forget a record first")
	}
	result, err := change(root, old)
	if err != nil {
		return Record{}, err
	}
	if result.State == "forgotten" {
		records = append(records[:index], records[index+1:]...)
	} else {
		stored := result
		stored.State = "" // Staleness is derived by comparing source to the last reviewed version.
		if exists {
			records[index] = stored
		} else {
			records = append(records, stored)
		}
	}
	if err := save(dir, filename, records); err != nil {
		return Record{}, err
	}
	return result, nil
}

func save(dir *os.Root, filename string, records []Record) error {
	fail := errors.New("could not persist project memory")
	data, err := json.Marshal(records)
	if err != nil || len(data) > maxStore {
		return fail
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return fail
	}
	tmp := fmt.Sprintf(".memory-%x", nonce)
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fail
	}
	defer dir.Remove(tmp)
	_, writeErr := f.Write(data)
	syncErr := f.Sync()
	closeErr := f.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil || dir.Rename(tmp, filename) != nil {
		return fail
	}
	return nil
}
