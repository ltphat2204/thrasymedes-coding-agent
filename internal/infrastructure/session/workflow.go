package session

import (
	"encoding/json"
	"errors"
	"os"

	"thrasymedes/internal/domain/workflow"
)

type WorkflowHistory struct {
	SessionID string             `json:"session_id"`
	TaskID    string             `json:"task_id,omitempty"`
	Status    string             `json:"status"`
	Decision  *workflow.Decision `json:"decision,omitempty"`
}

// InspectWorkflow reads the original task start, not compacted model context.
func InspectWorkflow(id, taskID string, workspace os.FileInfo) (Header, WorkflowHistory, error) {
	log, err := openLatestOrNamedInspection(id, workspace)
	if err != nil {
		return Header{}, WorkflowHistory{}, err
	}
	defer log.Close()
	report := WorkflowHistory{SessionID: log.ID, Status: "no_task"}
	for i := len(log.events) - 1; i >= 0; i-- {
		event := log.events[i]
		if taskID != "" && taskID != event.TaskID {
			continue
		}
		if event.Type == "gate.requested" {
			var gate Gate
			if json.Unmarshal(event.Data, &gate) != nil {
				return Header{}, WorkflowHistory{}, invalidLog
			}
			if gate.Kind == "sensitive_edit" {
				var action struct {
					Decision *workflow.Decision `json:"workflow_decision"`
				}
				if json.Unmarshal(gate.Action, &action) != nil || action.Decision == nil {
					return Header{}, WorkflowHistory{}, invalidLog
				}
				report.TaskID, report.Decision, report.Status = event.TaskID, action.Decision, "recorded"
				break
			}
		}
		if event.Type != "task.started" {
			continue
		}
		var saved struct {
			Decision *workflow.Decision `json:"workflow_decision"`
		}
		if err := json.Unmarshal(event.Data, &saved); err != nil {
			return Header{}, WorkflowHistory{}, invalidLog
		}
		report.TaskID, report.Decision, report.Status = event.TaskID, saved.Decision, "recorded"
		if saved.Decision == nil {
			report.Status = "legacy"
		}
		break
	}
	if taskID != "" && report.TaskID == "" {
		return Header{}, WorkflowHistory{}, errors.New("no recorded task matches the requested task ID")
	}
	return log.Header, report, nil
}
