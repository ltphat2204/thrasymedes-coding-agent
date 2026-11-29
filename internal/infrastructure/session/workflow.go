package session

import (
	"os"

	values "thrasymedes/internal/domain/session"
)

type WorkflowHistory = values.WorkflowHistory

// InspectWorkflow reads the original task start, not compacted model context.
func InspectWorkflow(id, taskID string, workspace os.FileInfo) (Header, WorkflowHistory, error) {
	log, err := openLatestOrNamedInspection(id, workspace)
	if err != nil {
		return Header{}, WorkflowHistory{}, err
	}
	defer log.Close()
	report, err := log.inspectionView().WorkflowHistory(log.ID, taskID)
	return log.Header, report, err
}
