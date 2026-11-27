package session

import (
	"os"

	"thrasymedes/internal/usecase/delegation"
)

// InspectDelegationStatus maps the existing journal projection to the read-side
// contract. Keep journal validation, shared/nonblocking inspection locks and
// private persisted record types here; never open an append handle or dispatch.
func InspectDelegationStatus(id string, workspace os.FileInfo) (Header, delegation.Report, error) {
	header, recorded, err := InspectDelegation(id, workspace)
	report := delegation.Report{
		Run: delegationRun(recorded.Run), Provider: recorded.Provider,
		Endpoint: recorded.Endpoint, Model: recorded.Model, Account: recorded.Account,
		OutputLimit: recorded.OutputLimit, Usage: recorded.Usage, Cost: recorded.Cost,
	}
	for _, child := range recorded.Children {
		report.Children = append(report.Children, delegationRun(child))
	}
	return header, report, err
}

func delegationRun(recorded delegatedRun) delegation.Run {
	run := delegation.Run{Session: recorded.Session, Scope: recorded.Scope,
		Status: recorded.Status, Evidence: recorded.Evidence,
		Usage: recorded.Usage, Unknown: recorded.Unknown}
	// Empty requests are [] rather than null in the existing public JSON.
	if recorded.Requests != nil {
		run.Requests = make([]delegation.RequestUsage, 0, len(recorded.Requests))
	}
	for _, request := range recorded.Requests {
		run.Requests = append(run.Requests, delegation.RequestUsage{
			Request: request.Request, Response: request.Response,
			Usage: request.Usage, Source: request.Source,
		})
	}
	return run
}
