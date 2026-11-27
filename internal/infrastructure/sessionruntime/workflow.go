package sessionruntime

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/infrastructure/session"
	core "thrasymedes/internal/usecase/session"
)

func (j *Journal) LastRecord(kind string) (core.Record, bool) {
	e, ok := j.Log.LastRecord(kind)
	return core.Record{ID: e.ID, SessionID: e.SessionID, TaskID: e.TaskID, Type: e.Type, Parent: e.Parent, Sequence: e.Sequence, Timestamp: e.Timestamp, Data: append([]byte(nil), e.Data...)}, ok
}

func (w *Workspace) PlanningReader() core.PlanningReader { return w.Workspace.PlanningReader() }

// WorkflowDependencies supplies only concrete filesystem/journal operations.
// Review and commit transitions must be supplied explicitly by the executable;
// no workflow runner, readiness or gate decision is hidden in this adapter.
func WorkflowDependencies() core.WorkflowDependencies {
	return core.WorkflowDependencies{
		ExactWorkspace: exactWorkspace,
		ReadManifest:   readManifest,
		InspectWorkflow: func(id, task string, selected core.WorkspaceIdentity) (values.Header, values.WorkflowHistory, error) {
			info, err := identityInfo(selected)
			if err != nil {
				return values.Header{}, values.WorkflowHistory{}, err
			}
			return session.InspectWorkflow(id, task, info)
		},
		PinReviewSource: func(ctx context.Context, id string, selected core.WorkspaceIdentity) (values.Header, values.ReviewInputs, error) {
			info, err := identityInfo(selected)
			if err != nil {
				return values.Header{}, values.ReviewInputs{}, err
			}
			return session.PinReviewSource(ctx, id, info)
		},
		ReviewedChanges: func(source core.Journal, workspace core.Workspace) ([]core.ReviewedChange, error) {
			checkpoints, err := source.(*Journal).Log.Checkpoints()
			if err != nil {
				return nil, err
			}
			var result []core.ReviewedChange
			for _, change := range session.WorkspaceChanges(checkpoints) {
				current := change.Problem == "" && workspace.(*Workspace).Workspace.MatchesReviewedEdit(change.Latest.Edit)
				result = append(result, core.ReviewedChange{Problem: change.Problem, MatchesLive: current})
			}
			return result, nil
		},
		SaveHandoff: func(source core.Journal, decisions, next string, checks []string) (string, error) {
			return source.(*Journal).Log.SaveHandoff(decisions, next, checks)
		},
	}
}

func exactWorkspace(workspace string) (string, error) {
	var err error
	// Standalone commands use the exact directory, not enclosing-workspace discovery.
	if workspace == "" {
		workspace, err = os.Getwd()
	} else {
		workspace, err = filepath.Abs(workspace)
	}
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(workspace)
}

func readManifest(workspace, path string) ([]byte, error) {
	if !filepath.IsAbs(path) {
		// Do not clean '..' before filesystem symlink resolution.
		separator := string(filepath.Separator)
		path = strings.TrimSuffix(workspace, separator) + separator + path
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("could not open ticket manifest")
	}
	defer f.Close()
	const limit = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return nil, errors.New("ticket manifest must be at most 64 KiB")
	}
	return raw, nil
}
