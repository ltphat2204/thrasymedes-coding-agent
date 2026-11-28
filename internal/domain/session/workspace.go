package session

import (
	"errors"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
)

var checkpointOwnerID = regexp.MustCompile(`^[a-f0-9]{32}$`)

func CheckpointOwner(id string) (string, error) {
	owner, seq, ok := strings.Cut(id, ":")
	n, err := strconv.ParseUint(seq, 10, 64)
	if !ok || !checkpointOwnerID.MatchString(owner) || err != nil || n == 0 || strconv.FormatUint(n, 10) != seq {
		return "", errors.New("invalid checkpoint ID")
	}
	return owner, nil
}

// FileState and Transition are private checkpoint evidence shared by restoration
// and review. Public checkpoint inspection intentionally omits these snapshots.
type FileState struct {
	Bytes  string
	SHA256 [32]byte
	Mode   fs.FileMode
	File   FileIdentity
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

type WorkspaceChange struct {
	First, Latest Checkpoint
	Problem       string
}

// WorkspaceChanges is the common attribution rule for review and restore.
// Unknown outcomes never establish an agent-only change.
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
			} else if p.Problem == "" && !Continuous(p.Latest.Edit, cp.Edit) {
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

func Continuous(first, next Transition) bool {
	return first.After == next.Before && first.Parent == next.Parent
}
