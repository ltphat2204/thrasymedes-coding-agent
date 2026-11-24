package session

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/usecase/agent"
)

const (
	editIntent    = "workspace.edit.intent"
	undoIntent    = "workspace.undo.intent"
	undoCompleted = "workspace.undo.completed"
)

type FileState struct {
	Bytes  string
	SHA256 [32]byte
	Mode   os.FileMode
	File   FileIdentity
}

func Snapshot(content string, mode os.FileMode, file os.FileInfo) FileState {
	return FileState{content, sha256.Sum256([]byte(content)), mode, IdentifyFile(file)}
}

func (f FileState) valid() bool {
	return len(f.Bytes) <= 8192 && f.SHA256 == sha256.Sum256([]byte(f.Bytes)) && f.Mode == f.Mode.Perm() && f.File.Inode != 0
}

type Transition struct {
	Path          string
	Before, After FileState
	Parent        FileIdentity
	Staged        []byte
}

type Checkpoint struct {
	ID     string     `json:"id"`
	Path   string     `json:"path"`
	Status string     `json:"status"`
	Edit   Transition `json:"-"`
}

func (l *Log) RecordEdit(start string, edit Transition) error {
	_, err := l.Record("", editIntent, start, edit)
	return err
}

func (l *Log) BeginUndo(checkpoint string, restore Transition) (string, error) {
	event, err := l.Record("", undoIntent, checkpoint, restore)
	return event.ID, err
}

func (l *Log) FinishUndo(id string, success bool) error {
	_, err := l.Record("", undoCompleted, id, struct{ Success bool }{success})
	return err
}

func CheckpointOwner(id string) (string, error) {
	owner, seq, ok := strings.Cut(id, ":")
	n, err := strconv.ParseUint(seq, 10, 64)
	if !ok || !validID.MatchString(owner) || err != nil || n == 0 || strconv.FormatUint(n, 10) != seq {
		return "", errors.New("invalid checkpoint ID")
	}
	return owner, nil
}

// Checkpoints projects only private workspace records and the corresponding
// durable tool outcomes. Live bytes do not establish whether an edit completed.
func (l *Log) Checkpoints() ([]Checkpoint, error) {
	type pendingUndo struct {
		index   int
		restore Transition
	}
	var checkpoints []Checkpoint
	starts := make(map[string]int)
	pending := make(map[string]Checkpoint)
	byID := make(map[string]int)
	undos := make(map[string]pendingUndo)
	for _, e := range l.events {
		switch e.Type {
		case "tool.started", "code.tool.started":
			var call agent.Call
			var args struct{ Path string }
			if json.Unmarshal(e.Data, &call) == nil && call.Name == "edit_file" && json.Unmarshal([]byte(call.Arguments), &args) == nil && fs.ValidPath(args.Path) && args.Path != "." {
				pending[e.ID] = Checkpoint{ID: e.ID, Path: args.Path, Status: "unknown"}
			}
		case editIntent, undoIntent:
			var edit Transition
			if json.Unmarshal(e.Data, &edit) != nil || !fs.ValidPath(edit.Path) || edit.Path == "." || !edit.Before.valid() || !edit.After.valid() || edit.Parent.Inode == 0 {
				return nil, invalidLog
			}
			if e.Type == editIntent {
				if pending[e.Parent].Path != edit.Path {
					return nil, invalidLog
				}
				delete(pending, e.Parent)
				starts[e.Parent] = len(checkpoints)
				byID[e.ID] = len(checkpoints)
				checkpoints = append(checkpoints, Checkpoint{e.ID, edit.Path, "unknown", edit})
				continue
			}
			i, ok := byID[e.Parent]
			if !ok || checkpoints[i].Path != edit.Path || checkpoints[i].Status != "completed" {
				return nil, invalidLog
			}
			checkpoints[i].Status = "undo unknown"
			undos[e.ID] = pendingUndo{i, edit}
		case "tool.completed", "code.tool.completed":
			delete(pending, e.Parent)
			i, ok := starts[e.Parent]
			if !ok {
				continue
			}
			delete(starts, e.Parent)
			var msg agent.Message
			if json.Unmarshal(e.Data, &msg) != nil || msg.Result == nil {
				return nil, invalidLog
			}
			if msg.Result.Error == "" {
				checkpoints[i].Status = "completed"
			} else {
				checkpoints[i].Status = "not applied"
			}
		case undoCompleted:
			u, ok := undos[e.Parent]
			var result struct{ Success *bool }
			if !ok || json.Unmarshal(e.Data, &result) != nil || result.Success == nil {
				return nil, invalidLog
			}
			delete(undos, e.Parent)
			checkpoints[u.index].Status = "completed"
			if !*result.Success {
				continue
			}
			checkpoints[u.index].Status = "reverted"
			for i := u.index - 1; i >= 0; i-- {
				prior := &checkpoints[i]
				if prior.Path != u.restore.Path || prior.Status == "reverted" || prior.Status == "not applied" {
					continue
				}
				if prior.Status == "completed" && continuous(prior.Edit, checkpoints[u.index].Edit) {
					prior.Edit.After.File = u.restore.After.File
				}
				break
			}
		}
	}
	for _, e := range l.events {
		if cp, ok := pending[e.ID]; ok {
			checkpoints = append(checkpoints, cp)
		}
	}
	return checkpoints, nil
}

type WorkspaceChange struct {
	First, Latest Checkpoint
	Problem       string
}

// WorkspaceChanges is the common attribution rule for review and restore.
func WorkspaceChanges(checkpoints []Checkpoint) map[string]WorkspaceChange {
	paths := make(map[string]WorkspaceChange)
	for _, cp := range checkpoints {
		p := paths[cp.Path]
		switch cp.Status {
		case "unknown", "undo unknown":
			p.Problem = "unknown outcome"
		case "completed":
			if p.First.ID == "" {
				p.First = cp
			} else if p.Problem == "" && !continuous(p.Latest.Edit, cp.Edit) {
				p.Problem = "ambiguous intervening changes"
			}
			p.Latest = cp
		default:
			continue
		}
		paths[cp.Path] = p
	}
	return paths
}

func continuous(first, next Transition) bool {
	return first.After == next.Before && first.Parent == next.Parent
}

// InspectWorkspace allows read-only inspection of a valid journal prefix even
// if the most recent append was interrupted or is still being written.
func InspectWorkspace(id string, workspace os.FileInfo) (Header, []Checkpoint, error) {
	log, err := openInspection(id, workspace)
	if err != nil {
		return Header{}, nil, err
	}
	defer log.Close()
	checkpoints, err := log.Checkpoints()
	return log.Header, checkpoints, err
}

func openInspection(id string, workspace os.FileInfo) (*Log, error) {
	if id == "" {
		return nil, errors.New("provide a valid session ID")
	}
	return openLatestOrNamedInspection(id, workspace)
}

func openLatestOrNamedInspection(id string, workspace os.FileInfo) (*Log, error) {
	if id != "" && !validID.MatchString(id) {
		return nil, errors.New("provide a valid session ID")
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
	log, err := openLogFile(dir, id, unix.O_RDONLY, false)
	if err != nil {
		return nil, err
	}
	if err := log.load(true); err != nil {
		log.Close()
		return nil, err
	}
	return log, nil
}
