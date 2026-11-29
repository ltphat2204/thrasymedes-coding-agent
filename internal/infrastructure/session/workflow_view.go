package session

import "os"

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
