package session

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// InspectChildren uses independent read-only prefix readers, including while a
// parent owns the append lock. Only the requested page of children is opened.
// A lock means an active controller, not proof that a model/tool is running.
func InspectChildren(id, workspace, before string, limit int) (core.ChildInspections, error) {
	if limit < 1 || limit > core.InspectionPageItems {
		return core.ChildInspections{}, errors.New("inspection limit must be between 1 and 20")
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return core.ChildInspections{}, err
	}
	remaining := int64(8 << 20) // Total parent + selected-child load budget per page.
	parent, err := openBoundedInspection(id, info, &remaining)
	if err != nil {
		return core.ChildInspections{}, err
	}
	defer parent.Close()
	if parent.Header.Workspace != workspace {
		return core.ChildInspections{}, errors.New("session workspace differs")
	}
	return core.ProjectChildren(parent.inspectionView(), before, limit, func(childID, task string) (core.ChildInspection, error) {
		out := core.ChildInspection{ID: childID, Status: "unknown: no recorded terminal outcome"}
		child, err := openBoundedInspection(childID, info, &remaining)
		if err != nil {
			return out, err
		}
		defer child.Close()
		h, p := child.Header, parent.Header
		if h.Delegated == nil || h.Delegated.Parent != id || h.Delegated.ParentTask != task || h.Workspace != p.Workspace || h.Device != p.Device || h.Inode != p.Inode || h.Provider != p.Provider || h.Endpoint != p.Endpoint || h.Account != p.Account || h.Model != p.Model {
			return out, invalidLog
		}
		lockErr := unix.Flock(int(child.file.Fd()), unix.LOCK_SH|unix.LOCK_NB)
		if lockErr == nil {
			defer unix.Flock(int(child.file.Fd()), unix.LOCK_UN)
		} else if errors.Is(lockErr, unix.EWOULDBLOCK) {
			out.ControllerActive = true
		} else {
			return out, lockErr
		}
		out.ControllerKnown = true
		for i := len(child.events) - 1; i >= 0; i-- {
			e := child.events[i]
			if e.Type == reviewFindings && h.PinnedReview {
				if _, err := assembleReview(child.events[1], e); err != nil {
					return out, err
				}
				out.Status = "recorded completed review"
				break
			}
			if e.Type != "task.finished" {
				continue
			}
			var outcome agent.Outcome
			if err := json.Unmarshal(e.Data, &outcome); err != nil {
				return out, err
			}
			if h.PinnedReview && outcome.Status == "completed" {
				continue
			}
			switch outcome.Status {
			case "completed", "stopped", "failed", "exhausted", "approval_required":
				out.Status = "recorded " + outcome.Status
			default:
				out.Status = "recorded terminal outcome (status unknown)"
			}
			break
		}
		return out, nil
	})
}

// A frozen section bounds reads even if the active writer appends after Stat.
// Refuse oversized input rather than treating a deliberately capped prefix as
// complete evidence. Existing private-file/no-symlink validation is unchanged.
func openBoundedInspection(id string, workspace os.FileInfo, remaining *int64) (*Log, error) {
	if !validID.MatchString(id) {
		return nil, errors.New("provide a valid session ID")
	}
	dir, err := sessionDir(workspace, false)
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, id)
	if err := requireOutside(dir, workspace); err != nil {
		return nil, err
	}
	log, err := openLogFile(dir, id, unix.O_RDONLY, false)
	if err != nil {
		return nil, err
	}
	info, err := log.file.Stat()
	if err != nil {
		log.Close()
		return nil, err
	}
	if info.Size() > 4<<20 || info.Size() > *remaining {
		log.Close()
		return nil, errors.New("inspection load limit exceeded; use offline inspection for this journal")
	}
	*remaining -= info.Size()
	if err := log.loadFrom(io.NewSectionReader(log.file, 0, info.Size()), true); err != nil {
		log.Close()
		return nil, err
	}
	return log, nil
}

// No raw output bytes are copied for read-side inspection. Records are immutable
// for the reader's lifetime (or serialized by the held-session controller).
func (l *Log) inspectionView() *core.EvidenceView {
	records := make([]core.Record, len(l.events))
	for i, e := range l.events {
		records[i] = core.Record{ID: e.ID, TaskID: e.TaskID, Type: e.Type, Parent: e.Parent, Data: e.Data}
	}
	return core.NewEvidenceView(l.Header, records, "", 0, nil, nil)
}

// InspectionView supplies an immutable read projection without an append port.
func (l *Log) InspectionView() *core.EvidenceView { return l.inspectionView() }
