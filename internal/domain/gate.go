// Package domain defines durable decisions and execution outcomes without I/O.
package domain

import (
	"encoding/json"
	"time"
)

type GateStatus string

const (
	GatePending  GateStatus = "WAITING_APPROVAL"
	GateApproved GateStatus = "APPROVED"
	GateRejected GateStatus = "REJECTED"
	GateUnknown  GateStatus = "UNKNOWN"
	GateFinished GateStatus = "FINISHED"
	GateExpired  GateStatus = "EXPIRED"
	GateStale    GateStatus = "STALE"
)

type Gate struct {
	ID          string          `json:"id"`
	TaskID      string          `json:"task_id"`
	Kind        string          `json:"kind"`
	Fingerprint string          `json:"fingerprint"`
	Action      json.RawMessage `json:"action"`
	Expires     time.Time       `json:"expires"`
	Status      GateStatus      `json:"status"`
	Outcome     json.RawMessage `json:"outcome,omitempty"`
}

// Apply advances a previously requested gate. Invalid transitions leave it unchanged.
func (g *Gate) Apply(event string, data json.RawMessage) bool {
	switch event {
	case "gate.decided":
		var status GateStatus
		if g.Status != GatePending || json.Unmarshal(data, &status) != nil || (status != GateApproved && status != GateRejected) {
			return false
		}
		g.Status = status
	case "gate.stale":
		if g.Status != GatePending && g.Status != GateApproved {
			return false
		}
		g.Status, g.Outcome = GateStale, data
	case "gate.started":
		if g.Status != GateApproved {
			return false
		}
		g.Status = GateUnknown
	case "gate.finished":
		if g.Status != GateUnknown {
			return false
		}
		g.Status, g.Outcome = GateFinished, data
	default:
		return false
	}
	return true
}

func (g *Gate) Expire(now time.Time) {
	if (g.Status == GatePending || g.Status == GateApproved) && !now.Before(g.Expires) {
		g.Status = GateExpired
	}
}
