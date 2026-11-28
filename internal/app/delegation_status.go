package app

import "thrasymedes/internal/usecase/delegation"

// DelegationReport is an inward read-side result, not a journal record alias.
type DelegationReport = delegation.Report

func DelegationStatus(id string, dependencies delegation.Dependencies) (DelegationReport, error) {
	return WorkspaceDelegationStatus("", id, dependencies)
}

// WorkspaceDelegationStatus reads recorded outcomes without resuming a child.
// The executable supplies read-side adapters; there are no concrete defaults.
func WorkspaceDelegationStatus(path, id string, dependencies delegation.Dependencies) (DelegationReport, error) {
	return delegation.Status(path, id, dependencies)
}
