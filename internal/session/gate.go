package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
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

// The journal lock serializes competing decisions and starts. Callers still
// must revalidate the intended action's live preconditions before a start.
func (l *Log) RequestGate(taskID, kind string, action any, expires time.Time) (Gate, error) {
	data, err := json.Marshal(action)
	if err != nil || len(data) > 1<<20 || kind == "" || taskID == "" || !expires.After(time.Now()) {
		return Gate{}, errors.New("invalid durable approval request")
	}
	g := Gate{ID: l.NextTaskID(), TaskID: taskID, Kind: kind, Action: data, Expires: expires.UTC(), Status: GatePending}
	g.Fingerprint = l.gateFingerprint(g)
	_, err = l.Record(taskID, "gate.requested", "", g)
	return g, err
}

func (l *Log) gateFingerprint(g Gate) string {
	g.Fingerprint, g.Status, g.Outcome = "", "", nil
	// Gate ID includes the session identity, and the session workspace is
	// immutable. Include the workspace identity explicitly as well.
	data, _ := json.Marshal(struct {
		Workspace     string
		Device, Inode uint64
		Gate          Gate
	}{l.Header.Workspace, l.Header.Device, l.Header.Inode, g})
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func (l *Log) Gates() ([]Gate, error) {
	var gates []Gate
	indexes := map[string]int{}
	for _, e := range l.events {
		switch e.Type {
		case "gate.requested":
			var g Gate
			if json.Unmarshal(e.Data, &g) != nil || g.ID != e.ID || g.TaskID != e.TaskID ||
				g.Kind == "" || g.Status != GatePending || g.Expires.IsZero() || g.Fingerprint != l.gateFingerprint(g) {
				return nil, invalidLog
			}
			indexes[g.ID] = len(gates)
			gates = append(gates, g)
		case "gate.decided", "gate.started", "gate.finished", "gate.stale":
			i, ok := indexes[e.Parent]
			if !ok || gates[i].TaskID != e.TaskID {
				return nil, invalidLog
			}
			g := &gates[i]
			switch e.Type {
			case "gate.decided":
				var status GateStatus
				if g.Status != GatePending || json.Unmarshal(e.Data, &status) != nil || (status != GateApproved && status != GateRejected) {
					return nil, invalidLog
				}
				g.Status = status
			case "gate.stale":
				if g.Status != GatePending && g.Status != GateApproved {
					return nil, invalidLog
				}
				g.Status, g.Outcome = GateStale, e.Data
			case "gate.started":
				if g.Status != GateApproved {
					return nil, invalidLog
				}
				g.Status = GateUnknown
			case "gate.finished":
				if g.Status != GateUnknown {
					return nil, invalidLog
				}
				g.Status, g.Outcome = GateFinished, e.Data
			}
		}
	}
	now := time.Now()
	for i := range gates {
		g := &gates[i]
		if (g.Status == GatePending || g.Status == GateApproved) && !now.Before(g.Expires) {
			g.Status = GateExpired
		}
	}
	return gates, nil
}

// InspectGates reads the durable prefix even if a final append was interrupted.
func InspectGates(id string, workspace os.FileInfo) (Header, []Gate, error) {
	log, err := openInspection(id, workspace)
	if err != nil {
		return Header{}, nil, err
	}
	defer log.Close()
	gates, err := log.Gates()
	return log.Header, gates, err
}

func (l *Log) Gate(id string) (Gate, error) {
	gates, err := l.Gates()
	if err != nil {
		return Gate{}, err
	}
	for _, g := range gates {
		if g.ID == id {
			return g, nil
		}
	}
	return Gate{}, errors.New("approval gate not found")
}

func (l *Log) matchGate(id, kind, fingerprint string, status GateStatus) (Gate, error) {
	g, err := l.Gate(id)
	if err != nil {
		return Gate{}, err
	}
	if g.Kind != kind || g.Fingerprint != fingerprint {
		return Gate{}, errors.New("approval action or fingerprint does not match")
	}
	if g.Status != status {
		return Gate{}, errors.New("approval gate is " + string(g.Status))
	}
	return g, nil
}

func (l *Log) DecideGate(id, kind, fingerprint string, approve bool) error {
	g, err := l.matchGate(id, kind, fingerprint, GatePending)
	if err != nil {
		return err
	}
	status := GateRejected
	if approve {
		status = GateApproved
	}
	_, err = l.Record(g.TaskID, "gate.decided", g.ID, status)
	return err
}

// InvalidateGate records a known mismatch without claiming an action started.
func (l *Log) InvalidateGate(id, kind, fingerprint, reason string) error {
	g, err := l.Gate(id)
	if err != nil {
		return err
	}
	if g.Kind != kind || g.Fingerprint != fingerprint || (g.Status != GatePending && g.Status != GateApproved) || reason == "" {
		return errors.New("cannot invalidate this approval gate")
	}
	_, err = l.Record(g.TaskID, "gate.stale", g.ID, reason)
	return err
}

// StartGate journals the attempt before execution; only its caller can record
// an observed outcome. A reopened log has no completion handle to replay.
func (l *Log) StartGate(id, kind, fingerprint string) (finish func(any) error, err error) {
	g, err := l.matchGate(id, kind, fingerprint, GateApproved)
	if err != nil {
		return nil, err
	}
	if _, err = l.Record(g.TaskID, "gate.started", g.ID, g.Fingerprint); err != nil {
		return nil, err
	}
	return func(outcome any) error {
		if _, err := l.matchGate(id, kind, fingerprint, GateUnknown); err != nil {
			return err
		}
		if outcome == nil {
			return errors.New("approval outcome must not be nil")
		}
		_, err := l.Record(g.TaskID, "gate.finished", g.ID, outcome)
		return err
	}, nil
}
