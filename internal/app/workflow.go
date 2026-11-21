package app

import (
	"errors"
	"os"

	"thrasymedes/internal/session"
)

// ExplainWorkflow loads only durable local routing data from the original workspace.
func ExplainWorkflow(workspace, id, taskID string) (session.WorkflowHistory, error) {
	workspace, err := canonicalWorkspace(workspace)
	if err != nil {
		return session.WorkflowHistory{}, err
	}
	identity, err := os.Stat(workspace)
	if err != nil {
		return session.WorkflowHistory{}, errors.New("could not identify the workspace directory")
	}
	header, report, err := session.InspectWorkflow(id, taskID, identity)
	if err != nil {
		return session.WorkflowHistory{}, err
	}
	if err := checkWorkspace(header, workspace, identity); err != nil {
		return session.WorkflowHistory{}, err
	}
	return report, nil
}
