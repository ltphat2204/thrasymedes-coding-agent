// Package session writes the canonical, append-only local turn history.
package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type Event struct {
	Version   int             `json:"schema_version"`
	ID        string          `json:"id"`
	SessionID string          `json:"session_id"`
	TaskID    string          `json:"task_id"`
	Sequence  uint64          `json:"seq"`
	Timestamp time.Time       `json:"timestamp"`
	Type      string          `json:"type"`
	Parent    string          `json:"parent,omitempty"`
	Data      json.RawMessage `json:"data"`
}

type Log struct {
	ID   string
	file *os.File
	seq  uint64
}

func Create() (*Log, error) {
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return nil, errors.New("cannot locate a private session directory; set HOME or XDG_STATE_HOME")
		}
		state = filepath.Join(home, ".local", "state")
	}
	if err := os.MkdirAll(state, 0700); err != nil {
		return nil, errors.New("could not create the session state directory")
	}
	var random [16]byte
	rand.Read(random[:])
	id := hex.EncodeToString(random[:])
	dir := state
	for _, component := range []string{"thras", "sessions", id} {
		dir = filepath.Join(dir, component)
		err := os.Mkdir(dir, 0700)
		if err != nil && (component == id || !errors.Is(err, os.ErrExist)) {
			return nil, errors.New("could not create a private session directory")
		}
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return nil, errors.New("session directory must be private and not a symlink")
		}
	}
	file, err := os.OpenFile(filepath.Join(dir, "session.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_EXCL|os.O_APPEND, 0600)
	if err != nil {
		return nil, errors.New("could not create the private session log")
	}
	return &Log{ID: id, file: file}, nil
}

func (l *Log) Close() error { return l.file.Close() }

func (l *Log) Record(taskID, kind, parent string, data any) (Event, error) {
	encoded, err := json.Marshal(data)
	if err != nil {
		return Event{}, errors.New("could not encode session event")
	}
	l.seq++
	event := Event{
		Version: 1, ID: l.ID + ":" + strconv.FormatUint(l.seq, 10), SessionID: l.ID,
		TaskID: taskID, Sequence: l.seq, Timestamp: time.Now().UTC(), Type: kind, Parent: parent, Data: encoded,
	}
	if kind != "model.delta" {
		if err := json.NewEncoder(l.file).Encode(event); err != nil {
			return Event{}, errors.New("could not append session event")
		}
		if err := l.file.Sync(); err != nil {
			return Event{}, errors.New("could not sync session event")
		}
	}
	return event, nil
}
