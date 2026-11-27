package app_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
)

// A terminal-free caller inspects real journals, including an admitted writer
// whose edit started but has no result. Inspection cannot finish or replay it.
func TestDelegationStatusWithoutTerminalPreservesUnknown(t *testing.T) {
	workspace, err := sessionruntime.CanonicalWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "status must not call the provider", http.StatusInternalServerError)
	}))
	defer server.Close()
	path := filepath.Join(workspace, "unchanged.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0600); err != nil {
		t.Fatal(err)
	}
	identity, err := sessionruntime.Dependencies().InspectWorkspace(workspace)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(workspace)
	if err != nil {
		t.Fatal(err)
	}
	header := session.Header{Workspace: workspace, Device: identity.Device, Inode: identity.Inode,
		Provider: "openai", Endpoint: server.URL, Model: "fixture-model", DelegationEnabled: true}
	parent, err := session.Create(header, info)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	record := func(log *session.Log, task, kind, parent string, data any) session.Event {
		t.Helper()
		event, err := log.Record(task, kind, parent, data)
		if err != nil {
			t.Fatal(err)
		}
		return event
	}
	start := func(log *session.Log, call agent.Call, usage *agent.Usage) (string, string) {
		t.Helper()
		task := log.NextTaskID()
		record(log, task, "task.started", "", struct{}{})
		record(log, task, "user.message", task, agent.Message{Role: "user", Text: "fixture assignment"})
		record(log, task, "model.requested", task, struct{}{})
		response := record(log, task, "model.response", task, agent.ModelResponse{Message: agent.Message{Role: "assistant", Items: []agent.Item{{Call: &call}}}, Usage: usage, UsageSource: "provider"})
		startParent := response.ID
		if call.Name == "edit_file" {
			approval := record(log, task, "approval.requested", response.ID, struct{ Call agent.Call }{call})
			decision := record(log, task, "approval.decided", approval.ID, struct{ Decision agent.Decision }{agent.Approved})
			startParent = decision.ID
		}
		started := record(log, task, "tool.started", startParent, call)
		return task, started.ID
	}
	parentTask, dispatch := start(parent, agent.Call{ID: "dispatch", Name: "delegate", Arguments: `{}`}, nil)
	header.DelegationEnabled = false
	header.Delegated = &session.DelegationScope{Parent: parent.ID, ParentTask: parentTask, Mode: session.WriterChild, Assignment: "bounded writer", Paths: []string{"unchanged.txt"}}
	child, err := session.Create(header, info)
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close()
	record(parent, parentTask, "delegation.admitted", dispatch, child.ID)
	input, output, total := int64(12), int64(3), int64(15)
	_, edit := start(child, agent.Call{ID: "edit", Name: "edit_file", Arguments: `{"path":"unchanged.txt","content":"must not replay"}`}, &agent.Usage{InputTokens: &input, OutputTokens: &output, TotalTokens: &total})
	if err := parent.Close(); err != nil {
		t.Fatal(err)
	}
	journals := map[string][]byte{}
	for _, id := range []string{parent.ID, child.ID} {
		path := filepath.Join(state, "thras", "sessions", id, "session.jsonl")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		journals[path] = data
	}
	for _, wantStatus := range []string{"running", "interrupted", "interrupted"} {
		if wantStatus == "interrupted" {
			_ = child.Close()
		}
		report, err := app.WorkspaceDelegationStatus(workspace, parent.ID, sessionruntime.DelegationDependencies())
		if err != nil {
			t.Fatal(err)
		}
		if report.Run.Status != "interrupted" || report.Run.Evidence != "" || len(report.Children) != 1 {
			t.Fatalf("inspection inferred a parent outcome: %+v", report)
		}
		writer := report.Children[0]
		if writer.Session != child.ID || writer.Status != wantStatus || writer.Evidence != "" || writer.Scope.Assignment != "bounded writer" {
			t.Fatalf("recorded writer status: %+v; want %s", writer, wantStatus)
		}
		if len(writer.Unknown) != 1 || writer.Unknown[0].ID != edit || writer.Unknown[0].Name != "edit_file" || writer.Unknown[0].Path != "unchanged.txt" {
			t.Fatalf("lost unknown edit: %+v", writer.Unknown)
		}
		if len(writer.Requests) != 1 || writer.Requests[0].Response == "" || writer.Requests[0].Source != "provider" || writer.Usage == nil || writer.Usage.TotalTokens == nil || *writer.Usage.TotalTokens != 15 {
			t.Fatalf("lost recorded usage: %+v", writer)
		}
		if report.Cost != "unknown" || report.Usage == nil || report.Usage.TotalTokens != nil || report.OutputLimit != "provider token cap plus local output bound" {
			t.Fatalf("inferred missing usage or cost: %+v", report)
		}
	}
	for path, before := range journals {
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("status changed journal %s: %v", path, err)
		}
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "original\n" || requests.Load() != 0 {
		t.Fatalf("status dispatched work: file=%q requests=%d err=%v", got, requests.Load(), err)
	}
}
