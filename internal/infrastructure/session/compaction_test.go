package session

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"thrasymedes/internal/usecase/agent"
)

type compactionModel func(context.Context, agent.ModelRequest, func(string) error) (*agent.ModelResponse, error)

func (f compactionModel) Stream(ctx context.Context, req agent.ModelRequest, delta func(string) error) (*agent.ModelResponse, error) {
	return f(ctx, req, delta)
}

func compactFixture(t *testing.T, verbose bool) (*Log, os.FileInfo, string, string, []agent.Message) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	workspace, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log, err := Create(Header{Workspace: "/test-workspace", Inode: 1, Model: "test", Provider: "test"}, workspace)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = log.Close() })
	record := func(task, kind, parent string, data any) string {
		t.Helper()
		e, err := log.Record(task, kind, parent, data)
		if err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	task := log.NextTaskID()
	record(task, "task.started", "", struct{}{})
	record(task, "user.message", task, agent.Message{Role: "user", Text: "Original instruction\nwith whitespace. "})
	var first, retained string
	for _, id := range []string{"first", "second", "third"} {
		call := &agent.Call{ID: id, Name: "read_file", Arguments: `{"path":"README.md"}`}
		model := record(task, "model.response", task, agent.ModelResponse{StopReason: "tool_calls", Message: agent.Message{Role: "assistant", Items: []agent.Item{
			{Continuation: json.RawMessage(`{"state":"opaque-` + id + `"}`)}, {Call: call},
		}}})
		output := "Small retained result " + id
		if first == "" {
			output = ""
			if verbose {
				output = strings.Repeat("verbose evidence ", 425)
			}
		}
		completed := record(task, "tool.completed", model, agent.Message{Role: "tool", CallID: id, Result: &agent.ToolResult{Content: output}})
		if first == "" {
			first, retained = model, completed
		}
	}
	messages, _, err := log.History()
	if err != nil {
		t.Fatal(err)
	}
	return log, workspace, first, retained, messages
}

func TestCompactCheckpointReopensWithVerbatimUserAndPairedTail(t *testing.T) {
	log, workspace, first, retained, original := compactFixture(t, true)
	budget := agent.ContextBudget{InputLimit: 12_000, SoftPercent: 50, Source: "test"}
	var calls int
	model := compactionModel(func(_ context.Context, req agent.ModelRequest, _ func(string) error) (*agent.ModelResponse, error) {
		calls++
		if len(req.Tools) != 0 || len(req.History) != 1 || req.History[0].Role != "user" || req.MaxOutputTokens <= 0 {
			t.Fatalf("not a bounded tool-free summary request: %+v", req)
		}
		text := req.History[0].Text
		if !strings.Contains(text, retained) || strings.Contains(text, "opaque") || strings.Contains(text, original[0].Text) {
			t.Fatalf("wrong summary sources: %q", text)
		}
		return &agent.ModelResponse{StopReason: "final", Message: agent.Message{Role: "assistant", Items: []agent.Item{{Text: `{"objective":"Inspect the fixture","source_events":["` + first + `"]}`}}}}, nil
	})
	result, err := log.Compact(context.Background(), model, agent.ModelRequest{History: original}, CompactionOptions{Budget: budget})
	if err != nil || calls != 1 || result.Attempts != 1 || result.CheckpointID == "" {
		t.Fatalf("compact: %+v, %v; requests: %d", result, err, calls)
	}
	// A malformed checkpoint with a complete journal line is never active.
	if _, err := log.Record("", compactionCheckpoint, result.CheckpointID, map[string]any{"summary": "malformed"}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(log.ID, workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	view, unknown, err := reopened.History()
	if err != nil || len(unknown) != 0 || len(view) != 6 || view[0].Text != original[0].Text {
		t.Fatalf("reopened: %v, %v, %v", view, unknown, err)
	}
	if view[1].Role != "historical" || !strings.Contains(view[1].Items[0].Text, retained) || strings.Contains(view[1].Items[0].Text, "verbose evidence") || view[3].CallID != "second" || view[5].CallID != "third" {
		t.Fatalf("wrong projection: %v", view)
	}
	serialized, _ := json.Marshal(view)
	if strings.Contains(string(serialized), "opaque-first") || !strings.Contains(string(serialized), "opaque-second") {
		t.Fatal("removed continuation leaked or retained continuation was split")
	}
	checkpoints, err := reopened.CompactionCheckpoints()
	if err != nil || len(checkpoints) != 1 || checkpoints[0].ID != result.CheckpointID {
		t.Fatalf("checkpoints: %v, %v", checkpoints, err)
	}
	var retainedOriginal bool
	for _, e := range reopened.events {
		if e.ID == retained && strings.Contains(string(e.Data), "verbose evidence") {
			retainedOriginal = true
		}
	}
	if !retainedOriginal {
		t.Fatal("original tool result lost")
	}
}

func TestCompactionAttemptSurvivesReopenAndRetryUsesReferences(t *testing.T) {
	log, workspace, first, retained, original := compactFixture(t, true)
	budget := agent.ContextBudget{InputLimit: 12_000, SoftPercent: 50, Source: "test"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var firstInput string
	request := agent.ModelRequest{History: original}
	_, err := log.Compact(ctx, compactionModel(func(ctx context.Context, request agent.ModelRequest, _ func(string) error) (*agent.ModelResponse, error) {
		firstInput = request.History[0].Text
		cancel()
		return nil, ctx.Err()
	}), request, CompactionOptions{Budget: budget})
	if err == nil || !strings.Contains(firstInput, "verbose evidence") {
		t.Fatalf("did not interrupt first attempt with verbose evidence: %v", err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(log.ID, workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	checkpoints, err := reopened.CompactionCheckpoints()
	if err != nil || len(checkpoints) != 0 {
		t.Fatalf("interrupted attempt activated a checkpoint: %v, %v", checkpoints, err)
	}
	calls := 0
	model := compactionModel(func(_ context.Context, req agent.ModelRequest, _ func(string) error) (*agent.ModelResponse, error) {
		calls++
		if text := req.History[0].Text; text == firstInput || strings.Contains(text, "verbose evidence") || !strings.Contains(text, retained) {
			t.Fatalf("retry didn't replace the verbose result with its reference: %q", text)
		}
		return &agent.ModelResponse{StopReason: "final", Message: agent.Message{Role: "assistant", Items: []agent.Item{{Text: `{"objective":"Invalid foreign source","source_events":["unrelated"]}`}}}}, nil
	})
	for i := 0; i < 2; i++ {
		result, err := reopened.Compact(context.Background(), model, request, CompactionOptions{Budget: budget, Manual: true})
		if err != nil || result.Attempts != 2 || result.CheckpointID != "" || len(result.History) != len(original) {
			t.Fatalf("retry %d: %+v, %v", i, result, err)
		}
	}
	if calls != 1 {
		t.Fatalf("repeated summary request after durable attempt cap: %d", calls)
	}
	task := reopened.NextTaskID()
	if _, err := reopened.Record(task, "task.started", "", struct{}{}); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Record(task, "user.message", task, agent.Message{Role: "user", Text: "Fresh instruction"}); err != nil {
		t.Fatal(err)
	}
	request.History, _, err = reopened.History()
	if err != nil {
		t.Fatal(err)
	}
	result, err := reopened.Compact(context.Background(), compactionModel(func(_ context.Context, req agent.ModelRequest, _ func(string) error) (*agent.ModelResponse, error) {
		if req.History[0].Text != firstInput {
			t.Fatalf("fresh boundary did not allow a full first attempt: %q", req.History[0].Text)
		}
		return &agent.ModelResponse{StopReason: "final", Message: agent.Message{Role: "assistant", Items: []agent.Item{{Text: `{"objective":"New boundary","source_events":["` + first + `"]}`}}}}, nil
	}), request, CompactionOptions{Budget: budget})
	if err != nil || result.Attempts != 1 || result.CheckpointID == "" {
		t.Fatalf("fresh boundary did not compact: %+v, %v", result, err)
	}
}

func TestCompactionDoesNotRetryIdenticalInputOrDisturbFittingView(t *testing.T) {
	log, _, first, _, original := compactFixture(t, false)
	request := agent.ModelRequest{History: original}
	var calls int
	model := compactionModel(func(_ context.Context, _ agent.ModelRequest, _ func(string) error) (*agent.ModelResponse, error) {
		calls++
		return &agent.ModelResponse{StopReason: "final", Message: agent.Message{Role: "assistant", Items: []agent.Item{{Text: `{"objective":"This would make the context larger instead of smaller.","source_events":["` + first + `"]}`}}}}, nil
	})
	for i := 0; i < 2; i++ {
		result, err := log.Compact(context.Background(), model, request, CompactionOptions{Budget: agent.ContextBudget{InputLimit: 6_000}, Manual: true})
		if err != nil || result.Attempts != 1 || result.CheckpointID != "" || len(result.History) != len(original) {
			t.Fatalf("compact %d: %+v, %v", i, result, err)
		}
	}
	if calls != 1 {
		t.Fatalf("identical summary input sent %d times", calls)
	}
}

func TestManualCompactionSurfacesProviderPreparationFailure(t *testing.T) {
	log, _, _, _, original := compactFixture(t, true)
	failure := errors.New("credential setup failed")
	result, err := log.Compact(context.Background(), nil, agent.ModelRequest{History: original}, CompactionOptions{
		Manual: true, Budget: agent.ContextBudget{InputLimit: 12_000},
		Prepare: func(context.Context) (agent.Provider, error) { return nil, failure },
	})
	if !errors.Is(err, failure) || result.Attempts != 0 {
		t.Fatalf("manual setup failure: %+v, %v", result, err)
	}
}
