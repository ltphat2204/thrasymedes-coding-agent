package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/session"
)

func TestNamedWorkflowInspectionRefusesLargeJournal(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	workspace := t.TempDir()
	cfg := app.Config{Dependencies: sessionDependencies(), Workspace: workspace, WorkflowMode: "direct", Model: "gpt-4.1-mini", OpenAIKey: "sk-fixture"}
	source, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	for range 5 {
		if _, err := source.Log.Record("", "fixture.retained", "", strings.Repeat("x", 900<<10)); err != nil {
			t.Fatal(err)
		}
	}
	controller, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer controller.Close()
	if _, err := controller.InspectWorkflowID(source.ID()); err == nil || !strings.Contains(err.Error(), "inspection load limit") {
		t.Fatalf("oversized named workflow must be explicitly unavailable: %v", err)
	}
	// The same large journal is already held, so inspecting it locally must
	// still succeed without copying its retained payload or reopening it.
	if view, err := source.InspectWorkflow(); err != nil || view.History.Status != "no_task" {
		t.Fatalf("held large workflow: %+v %v", view, err)
	}
}

func TestWorkflowInspectionRefusesLargeActiveImplementation(t *testing.T) {
	held, _, _, workspace := heldCommitFixture(t)
	info, err := os.Stat(workspace)
	if err != nil {
		t.Fatal(err)
	}
	header := held.Log.Metadata()
	header.TicketWorkflowOwner = held.ID()
	child, err := session.Create(header, info)
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close()
	for range 5 {
		if _, err := child.Record("", "fixture.retained", "", strings.Repeat("x", 900<<10)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := held.Log.Record("", "ticket.workflow.state", "", map[string]any{"active": map[string]string{"id": "first", "implementation": child.ID}}); err != nil {
		t.Fatal(err)
	}
	if _, err := held.InspectWorkflow(); err == nil || !strings.Contains(err.Error(), "inspection load limit") {
		t.Fatalf("oversized linked implementation must be unavailable, not an absent gate: %v", err)
	}
}

func TestHeldWorkflowInspectionUsesLoadedSnapshot(t *testing.T) {
	held, gate, _, _ := heldCommitFixture(t)
	// A suffix outside this controller's loaded snapshot must not be read by a
	// local view. It is neither new routing evidence nor a reason to lose the
	// already-held gate. The large suffix also catches accidental raw reloads.
	path := filepath.Join(os.Getenv("XDG_STATE_HOME"), "thras", "sessions", held.ID(), "session.jsonl")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString(strings.Repeat(" ", 5<<20) + "\n")
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	view, err := held.InspectWorkflow()
	if err != nil {
		t.Fatalf("held workflow must use loaded evidence, not reopen raw bytes: %v", err)
	}
	if view.History.SessionID != held.ID() || view.History.Status != "recorded" || view.Commit.ID != gate.ID || view.Commit.Fingerprint != gate.Fingerprint {
		t.Fatalf("held snapshot lost workflow or exact gate: %+v", view)
	}
}
