package sessionruntime

import (
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/infrastructure/session"
	core "thrasymedes/internal/usecase/session"
)

func inspectWorkflowState(id string, selected core.WorkspaceIdentity) (values.Header, core.Record, error) {
	info, err := identityInfo(selected)
	if err != nil {
		return values.Header{}, core.Record{}, err
	}
	header, event, err := session.InspectWorkflowState(id, info)
	return header, core.Record{ID: event.ID, SessionID: event.SessionID, TaskID: event.TaskID, Type: event.Type, Parent: event.Parent, Sequence: event.Sequence, Timestamp: event.Timestamp, Data: append([]byte(nil), event.Data...)}, err
}
