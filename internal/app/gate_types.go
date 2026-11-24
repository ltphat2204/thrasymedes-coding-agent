package app

import "thrasymedes/internal/domain"

// Gate and GateStatus are the shared approval receipt and state used by the
// application and journal. Callers need not import the journal package.
type Gate = domain.Gate
type GateStatus = domain.GateStatus

const (
	GatePending  = domain.GatePending
	GateApproved = domain.GateApproved
	GateRejected = domain.GateRejected
	GateUnknown  = domain.GateUnknown
	GateFinished = domain.GateFinished
	GateExpired  = domain.GateExpired
	GateStale    = domain.GateStale
)
