package session

import "thrasymedes/internal/domain/workflow"

type WorkflowHistory struct {
	SessionID string             `json:"session_id"`
	TaskID    string             `json:"task_id,omitempty"`
	Status    string             `json:"status"`
	Decision  *workflow.Decision `json:"decision,omitempty"`
}
