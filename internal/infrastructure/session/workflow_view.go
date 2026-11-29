package session

import (
	"fmt"
	"os"

	core "thrasymedes/internal/usecase/session"
)

// InspectWorkflowSnapshot reads a single frozen, byte-budgeted prefix. A view
// reads at most two journals (run + implementation), so total raw input is at
// most 8 MiB. Oversized evidence is unavailable, never a misleading partial gate.
func InspectWorkflowSnapshot(id string, workspace os.FileInfo) (core.WorkflowInspection, error) {
	remaining := int64(4 << 20)
	log, err := openBoundedInspection(id, workspace, &remaining)
	if err != nil {
		return core.WorkflowInspection{}, fmt.Errorf("workflow inspection unavailable: %w", err)
	}
	defer log.Close()
	history, err := log.inspectionView().WorkflowHistory(id, "")
	if err != nil {
		return core.WorkflowInspection{}, err
	}
	state, _ := log.LastRecord("ticket.workflow.state")
	gates, err := log.Gates()
	return core.WorkflowInspection{Header: log.Header, History: history,
		State: core.Record{ID: state.ID, TaskID: state.TaskID, Type: state.Type, Data: state.Data}, Gates: gates}, err
}

// InspectWorkflowState reads only the validated durable prefix. It does not
// acquire append ownership or make an incomplete workflow resumable.
func InspectWorkflowState(id string, workspace os.FileInfo) (Header, Event, error) {
	log, err := openInspection(id, workspace)
	if err != nil {
		return Header{}, Event{}, err
	}
	defer log.Close()
	state, _ := log.LastRecord("ticket.workflow.state")
	return log.Header, state, nil
}
