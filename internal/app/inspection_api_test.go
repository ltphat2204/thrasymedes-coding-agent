package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/sessionruntime"
)

func TestSessionInspectionAPICompactsAndHandsOffWithoutNewTurn(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if err := os.WriteFile(filepath.Join(workspace, "source.txt"), []byte(strings.Repeat("older recorded evidence\n", 400)), 0600); err != nil {
		t.Fatal(err)
	}
	var requests int
	var firstResponse string
	deps := sessionruntime.Dependencies()
	cfg := app.Config{Dependencies: deps, Workspace: workspace, WorkflowMode: "direct", Model: "gpt-4.1-mini", OpenAIKey: "sk-scripted", Transport: scriptedModel(func(r *http.Request) (*http.Response, error) {
		requests++
		if requests <= 3 {
			items := fmt.Sprintf(`[{"type":"function_call","id":"fc_%d","call_id":"read_%d","name":"read_file","arguments":"{\"path\":\"source.txt\"}","status":"completed"}]`, requests, requests)
			return response(completed(items)), nil
		}
		text := "Completed work unit"
		if requests == 5 {
			text = `{"objective":"Inspect source.txt","source_events":["` + firstResponse + `"]}`
		}
		if requests > 5 {
			t.Fatalf("unexpected inference request %d", requests)
		}
		encoded, _ := json.Marshal(text)
		return response(completed(`[{"type":"message","role":"assistant","content":[{"type":"output_text","text":` + string(encoded) + `}]}]`)), nil
	})}
	s, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	finished, outcome, err := s.Turn(t.Context(), "Inspect recorded source", nil, func(e app.TurnEvent) error {
		if e.Type == "model.response" && firstResponse == "" {
			firstResponse = e.ID
		}
		return nil
	})
	if err != nil || outcome.Status != "completed" || requests != 4 {
		t.Fatalf("source turn: %+v %v, requests=%d", outcome, err, requests)
	}
	compacted, err := s.Compact(context.Background())
	if err != nil || compacted.CheckpointID == "" || compacted.Attempts != 1 || requests != 5 {
		t.Fatalf("manual compaction: %+v %v, requests=%d", compacted, err, requests)
	}
	handoffID, err := s.SaveHandoff("Keep the interface", "Add regression coverage", nil)
	if err != nil {
		t.Fatal(err)
	}
	id := s.ID()
	s.Close()
	// Neither local inspection nor handoff reads need any model constructor.
	deps.NewOpenAI = nil
	deps.NewPlanModel = nil
	deps.LoadCustomRoutes = nil
	deps.LoadPlanConnection = nil
	inspection := sessionruntime.InspectionDependencies()
	explanation, err := app.ExplainWorkspaceContext(deps, inspection, workspace, id)
	if err != nil || len(explanation.SummaryVersions) != 1 || explanation.SummaryVersions[0] != compacted.CheckpointID {
		t.Fatalf("local explanation: %+v %v", explanation, err)
	}
	handoff, err := app.ShowHandoff(inspection, handoffID)
	if err != nil || handoff.SourceTurn != finished.TaskID || handoff.Decisions != "Keep the interface" || handoff.Verification != "no recorded check" {
		t.Fatalf("handoff: %+v %v", handoff, err)
	}
	if requests != 5 {
		t.Fatalf("local evidence resolved inference: %d requests", requests)
	}
}
