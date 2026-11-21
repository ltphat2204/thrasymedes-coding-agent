package session

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestDurableGateDoesNotReplayStartedAction(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	workspace := t.TempDir()
	info, err := os.Stat(workspace)
	if err != nil {
		t.Fatal(err)
	}
	log, err := Create(Header{Workspace: workspace, Inode: 1, Provider: "fixture", Model: "fixture"}, info)
	if err != nil {
		t.Fatal(err)
	}
	id := log.ID
	gate, err := log.RequestGate(log.NextTaskID(), "fixture-action", map[string]string{"target": "pinned"}, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	log, err = Open(id, info)
	if err != nil {
		t.Fatal(err)
	}
	state, err := log.Gate(gate.ID)
	if err != nil || state.Status != GatePending || state.Fingerprint != gate.Fingerprint {
		t.Fatalf("gate did not survive reopen: %+v: %v", state, err)
	}
	if err := log.DecideGate(gate.ID, "fixture-action", "different fingerprint", true); err == nil {
		t.Fatal("accepted mismatched fingerprint")
	}
	if err := log.DecideGate(gate.ID, "different action", gate.Fingerprint, true); err == nil {
		t.Fatal("accepted cross-action decision")
	}
	if err := log.DecideGate(gate.ID, gate.Kind, gate.Fingerprint, true); err != nil {
		t.Fatal(err)
	}
	if _, err := log.StartGate(gate.ID, gate.Kind, gate.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	log, err = Open(id, info)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	state, err = log.Gate(gate.ID)
	if err != nil || state.Status != GateUnknown {
		t.Fatalf("interrupted gate: %+v: %v", state, err)
	}
	if finish, err := log.StartGate(gate.ID, gate.Kind, gate.Fingerprint); err == nil || finish != nil {
		t.Fatal("would replay an unknown action")
	}
	if !json.Valid(state.Action) {
		t.Fatalf("invalid action: %s", state.Action)
	}
}
