// Package session stores the append-only local conversation history, not a work queue.
package session

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	version   = 1
	maxRecord = 8 << 20 // Allow for JSON-escaped provider output (bounded at 1 MiB).
	logName   = "session.jsonl"
)

var (
	validID    = regexp.MustCompile(`^[a-f0-9]{32}$`)
	invalidLog = errors.New("invalid or unsupported session history; refusing to resume")
)

type Event struct {
	Version   int             `json:"schema_version"`
	ID        string          `json:"id"`
	SessionID string          `json:"session_id"`
	TaskID    string          `json:"task_id,omitempty"`
	Sequence  uint64          `json:"seq"`
	Timestamp time.Time       `json:"timestamp"`
	Type      string          `json:"type"`
	Parent    string          `json:"parent,omitempty"`
	Data      json.RawMessage `json:"data"`
}

type Header struct {
	DelegationEnabled      bool             `json:"delegation_enabled,omitempty"`
	Delegated              *DelegationScope `json:"delegated,omitempty"`
	AdaptiveTicketWorkflow bool             `json:"adaptive_ticket_workflow,omitempty"`
	TicketWorkflowOwner    string           `json:"ticket_workflow_owner,omitempty"`
	TicketWorkflow         bool             `json:"ticket_workflow,omitempty"`
	PinnedReview           bool             `json:"pinned_review,omitempty"`
	Workspace              string           `json:"workspace"`
	WorkspaceMode          string           `json:"workspace_mode,omitempty"`
	GitBacked              bool             `json:"git_backed,omitempty"`
	ManagedWorktree        *ManagedWorktree `json:"managed_worktree,omitempty"`
	Device                 uint64           `json:"device"`
	Inode                  uint64           `json:"inode"`
	Provider               string           `json:"provider"`
	Endpoint               string           `json:"endpoint,omitempty"`
	Account                string           `json:"account,omitempty"`
	Model                  string           `json:"model"`
	CheckDigest            string           `json:"project_check_digest,omitempty"`
	NPMChecks              []NPMCheck       `json:"npm_checks,omitempty"`
	CredentialFingerprint  string           `json:"credential_fingerprint,omitempty"`
}

type Log struct {
	ID       string
	Header   Header
	file     *os.File
	seq      uint64
	events   []Event
	writeErr error
}

func Create(header Header, workspace os.FileInfo) (*Log, error) {
	dir, err := sessionDir(workspace, true)
	if err != nil {
		return nil, err
	}
	var random [16]byte
	rand.Read(random[:])
	id := hex.EncodeToString(random[:])
	dir = filepath.Join(dir, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, errors.New("could not create a private session directory")
	}
	log, err := openLog(dir, id, unix.O_CREAT|unix.O_EXCL)
	if err != nil {
		return nil, err
	}
	if _, err := log.Record("", "session.started", "", header); err != nil {
		log.Close()
		return nil, err
	}
	log.Header = header
	return log, nil
}

func Open(id string, workspace os.FileInfo) (*Log, error) {
	if id != "" && !validID.MatchString(id) {
		return nil, errors.New("session ID must be 32 lowercase hexadecimal characters")
	}
	dir, err := sessionDir(workspace, false)
	if err != nil {
		return nil, err
	}
	if id == "" {
		id, err = latest(dir)
		if err != nil {
			return nil, err
		}
	}
	dir = filepath.Join(dir, id)
	if err := requireOutside(dir, workspace); err != nil {
		return nil, err
	}
	log, err := openLog(dir, id, 0)
	if err != nil {
		return nil, err
	}
	if err := log.load(false); err != nil {
		log.Close()
		return nil, err
	}
	return log, nil
}

func sessionDir(workspace os.FileInfo, create bool) (string, error) {
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errors.New("cannot locate a private session directory; set HOME or XDG_STATE_HOME")
		}
		state = filepath.Join(home, ".local", "state")
	}
	if err := requireOutside(filepath.Join(state, "thras", "sessions"), workspace); err != nil {
		return "", err
	}
	if create && os.MkdirAll(state, 0700) != nil {
		return "", errors.New("could not create the session state directory")
	}
	for _, component := range []string{"thras", "sessions"} {
		state = filepath.Join(state, component)
		if create {
			if err := os.Mkdir(state, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return "", errors.New("could not create a private session directory")
			}
		}
		if !privateDir(state) {
			return "", errors.New("session directory is missing or not private")
		}
	}
	return state, nil
}

// Check the nearest existing ancestor and its resolved parents before making
// directories. Comparing identity also handles case-insensitive filesystems.
func requireOutside(path string, workspace os.FileInfo) error {
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			for ; ; resolved = filepath.Dir(resolved) {
				info, err := os.Stat(resolved)
				if err != nil {
					return errors.New("could not verify the session state directory")
				}
				if workspace != nil && os.SameFile(info, workspace) {
					return errors.New("session state must be outside the workspace; set XDG_STATE_HOME")
				}
				if filepath.Dir(resolved) == resolved {
					return nil
				}
			}
		}
		parent := filepath.Dir(path)
		if !errors.Is(err, os.ErrNotExist) || parent == path {
			return errors.New("could not locate the session state directory")
		}
		path = parent
	}
}

func privateDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && private(info)
}

func private(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid() && info.Mode().Perm()&0077 == 0
}

func latest(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", errors.New("could not list sessions")
	}
	var id string
	var newest time.Time
	for _, entry := range entries {
		if !validID.MatchString(entry.Name()) || !entry.IsDir() {
			continue
		}
		info, err := os.Lstat(filepath.Join(dir, entry.Name(), logName))
		if err == nil && (id == "" || !info.ModTime().Before(newest)) {
			log, err := openLogFile(filepath.Join(dir, entry.Name()), entry.Name(), unix.O_RDONLY, false)
			if err == nil {
				line, err := bufio.NewReaderSize(log.file, maxRecord).ReadSlice('\n')
				log.Close()
				var start Event
				var header Header
				if err == nil && json.Unmarshal(line, &start) == nil && start.Type == "session.started" &&
					json.Unmarshal(start.Data, &header) == nil && header.Delegated != nil {
					continue
				}
			}
			id, newest = entry.Name(), info.ModTime()
		}
	}
	if id == "" {
		return "", errors.New("no session to resume")
	}
	return id, nil
}

func openLog(dir, id string, flags int) (*Log, error) {
	return openLogFile(dir, id, flags|unix.O_RDWR|unix.O_APPEND, true)
}

func openLogFile(dir, id string, flags int, lock bool) (*Log, error) {
	if !privateDir(dir) {
		return nil, errors.New("session directory is missing or not private")
	}
	path := filepath.Join(dir, logName)
	fd, err := unix.Open(path, flags|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, errors.New("could not open the private session log")
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !private(info) || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		f.Close()
		return nil, errors.New("session log must be a private regular file without aliases")
	}
	if lock {
		if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
			f.Close()
			return nil, errors.New("could not lock session log; another invocation may be using it")
		}
	}
	return &Log{ID: id, file: f}, nil
}

func (l *Log) Close() error { return l.file.Close() }

// LastRecord returns the most recent record of the given type in the locked journal.
func (l *Log) LastRecord(kind string) (Event, bool) {
	for i := len(l.events) - 1; i >= 0; i-- {
		if l.events[i].Type == kind {
			return l.events[i], true
		}
	}
	return Event{}, false
}

func (l *Log) NextTaskID() string { return l.eventID(l.seq + 1) }

func (l *Log) eventID(seq uint64) string { return l.ID + ":" + strconv.FormatUint(seq, 10) }

func (l *Log) load(allowIncompleteTail bool) error {
	reader := bufio.NewReaderSize(l.file, maxRecord)
	for {
		line, err := reader.ReadSlice('\n')
		if err == io.EOF {
			if len(line) != 0 && !allowIncompleteTail {
				return errors.New("session log has an unterminated final record; refusing to resume or append")
			}
			break
		}
		if err != nil {
			return invalidLog
		}
		var event Event
		if json.Unmarshal(line, &event) != nil || event.Version != version || event.SessionID != l.ID ||
			event.Sequence <= l.seq || event.ID != l.eventID(event.Sequence) || event.Timestamp.IsZero() ||
			len(event.Data) == 0 || bytes.Equal(event.Data, []byte("null")) {
			return invalidLog
		}
		l.seq = event.Sequence
		l.events = append(l.events, event)
	}
	if len(l.events) == 0 {
		return invalidLog
	}
	first := l.events[0]
	if first.Type != "session.started" || first.Sequence != 1 || first.TaskID != "" || first.Parent != "" ||
		json.Unmarshal(first.Data, &l.Header) != nil || l.Header.Inode == 0 || !filepath.IsAbs(l.Header.Workspace) ||
		(!l.Header.TicketWorkflow && (l.Header.Provider == "" || l.Header.Model == "")) ||
		(l.Header.TicketWorkflow && (l.Header.PinnedReview ||
			(l.Header.AdaptiveTicketWorkflow && (l.Header.Provider == "" || l.Header.Model == "")) ||
			(!l.Header.AdaptiveTicketWorkflow && (l.Header.Provider != "" || l.Header.Model != "")))) ||
		(l.Header.AdaptiveTicketWorkflow && !l.Header.TicketWorkflow) {
		return invalidLog
	}
	return nil
}

func (l *Log) Record(taskID, kind, parent string, data any) (Event, error) {
	if l.writeErr != nil {
		return Event{}, l.writeErr
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		l.writeErr = errors.New("could not encode session event")
		return Event{}, l.writeErr
	}
	l.seq++
	event := Event{
		Version: version, ID: l.eventID(l.seq), SessionID: l.ID,
		TaskID: taskID, Sequence: l.seq, Timestamp: time.Now().UTC(), Type: kind, Parent: parent, Data: encoded,
	}
	if kind != "model.delta" {
		line, err := json.Marshal(event)
		if err != nil || len(line)+1 > maxRecord {
			l.writeErr = errors.New("could not encode a bounded session record")
		} else if _, err := l.file.Write(append(line, '\n')); err != nil {
			l.writeErr = errors.New("could not append session event")
		} else if l.file.Sync() != nil {
			l.writeErr = errors.New("could not sync session event")
		}
		if l.writeErr != nil {
			return Event{}, l.writeErr
		}
		l.events = append(l.events, event)
	}
	return event, nil
}
