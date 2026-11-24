package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"thrasymedes/internal/infrastructure/session"
)

func TestPushCLIStatusAndApprovalAreOffline(t *testing.T) {
	workspace, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(workspace)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	info, err := os.Stat(workspace)
	if err != nil {
		t.Fatal(err)
	}
	id := info.Sys().(*syscall.Stat_t)
	log, err := session.Create(session.Header{Workspace: workspace, Device: uint64(id.Dev), Inode: id.Ino, GitBacked: true, Provider: "fixture", Model: "fixture"}, info)
	if err != nil {
		t.Fatal(err)
	}
	gate, err := log.RequestGate(log.NextTaskID(), "push", map[string]string{"target": "https://github.com/thras-fixture/reviewed.git"}, time.Now().Add(time.Hour))
	if closeErr := log.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	run := func(want int, args ...string) {
		t.Helper()
		stdout.Reset()
		stderr.Reset()
		if got := entrypoint(args, &stdout, &stderr, nil); got != want {
			t.Fatalf("%v exit=%d want=%d: %s\n%s", args, got, want, &stdout, &stderr)
		}
	}
	run(3, "push", "status", gate.ID)
	var status session.Gate
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil || status.Status != session.GatePending || status.Fingerprint != gate.Fingerprint {
		t.Fatalf("status: %+v %v", status, err)
	}
	run(1, "push", "execute", gate.ID, gate.Fingerprint)
	run(1, "gate", "approve", gate.ID, "commit", gate.Fingerprint)
	run(0, "gate", "reject", gate.ID, "push", gate.Fingerprint)
	run(0, "push", "status", gate.ID)
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil || status.Status != session.GateRejected {
		t.Fatalf("status after reject: %+v %v", status, err)
	}
	run(2, "push", "execute", gate.ID, gate.Fingerprint, "--force")
}
