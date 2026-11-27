// Package delegation provides read-only inspection of recorded delegation.
// Execution, recovery and provider dispatch are deliberately not capabilities of
// this boundary: an interrupted child is evidence to display, not work to resume.
package delegation

import (
	"errors"

	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

type RequestUsage struct {
	Request  string       `json:"request_event"`
	Response string       `json:"response_event,omitempty"`
	Usage    *agent.Usage `json:"usage"`
	Source   string       `json:"source,omitempty"`
}

type Run struct {
	Session  string                  `json:"session_id"`
	Scope    *values.DelegationScope `json:"scope,omitempty"`
	Status   string                  `json:"status"`
	Evidence string                  `json:"evidence,omitempty"`
	Requests []RequestUsage          `json:"requests"`
	Usage    *agent.Usage            `json:"usage_total"`
	Unknown  []values.Unknown        `json:"unknown_tool_outcomes,omitempty"`
}

// Report is an inward-facing projection, independent of persisted envelopes.
// Missing usage stays missing; unknown outcomes never imply success or rollback.
type Report struct {
	Run         Run          `json:"run"`
	Children    []Run        `json:"children,omitempty"`
	Provider    string       `json:"provider"`
	Endpoint    string       `json:"endpoint,omitempty"`
	Model       string       `json:"model"`
	Account     string       `json:"account,omitempty"`
	OutputLimit string       `json:"child_output_limit"`
	Usage       *agent.Usage `json:"usage_total"`
	Cost        string       `json:"cost"`
}

// Dependencies reuses the session identity ports, not an append-locked journal
// or a generic repository. Inspect only reads the existing recorded projection.
type Dependencies struct {
	CanonicalWorkspace func(string) (string, error)
	InspectWorkspace   func(string) (core.WorkspaceIdentity, error)
	VerifyWorkspace    func(values.Header, string, core.WorkspaceIdentity) error
	Inspect            func(string, core.WorkspaceIdentity) (values.Header, Report, error)
}

func Status(path, id string, dependencies Dependencies) (Report, error) {
	if dependencies.CanonicalWorkspace == nil || dependencies.InspectWorkspace == nil || dependencies.VerifyWorkspace == nil || dependencies.Inspect == nil {
		return Report{}, errors.New("delegation inspection dependencies are required")
	}
	workspace, err := dependencies.CanonicalWorkspace(path)
	if err != nil {
		return Report{}, err
	}
	identity, err := dependencies.InspectWorkspace(workspace)
	if err != nil {
		return Report{}, errors.New("could not identify the review workspace")
	}
	header, report, err := dependencies.Inspect(id, identity)
	if err == nil {
		err = dependencies.VerifyWorkspace(header, workspace, identity)
	}
	return report, err
}
