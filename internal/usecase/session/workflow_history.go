package session

import (
	"encoding/json"
	"errors"

	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/domain/workflow"
)

// WorkflowHistory projects original routing evidence, not compacted context.
func (v *EvidenceView) WorkflowHistory(id, taskID string) (values.WorkflowHistory, error) {
	report := values.WorkflowHistory{SessionID: id, Status: "no_task"}
	for i := len(v.events) - 1; i >= 0; i-- {
		event := v.events[i]
		if taskID != "" && taskID != event.TaskID {
			continue
		}
		if event.Type == "gate.requested" {
			var gate Gate
			if json.Unmarshal(event.Data, &gate) != nil {
				return values.WorkflowHistory{}, invalidLog
			}
			if gate.Kind == "sensitive_edit" {
				var action struct {
					Decision *workflow.Decision `json:"workflow_decision"`
				}
				if json.Unmarshal(gate.Action, &action) != nil || action.Decision == nil {
					return values.WorkflowHistory{}, invalidLog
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
		if json.Unmarshal(event.Data, &saved) != nil {
			return values.WorkflowHistory{}, invalidLog
		}
		report.TaskID, report.Decision, report.Status = event.TaskID, saved.Decision, "recorded"
		if saved.Decision == nil {
			report.Status = "legacy"
		}
		break
	}
	if taskID != "" && report.TaskID == "" {
		return values.WorkflowHistory{}, errors.New("no recorded task matches the requested task ID")
	}
	return report, nil
}
