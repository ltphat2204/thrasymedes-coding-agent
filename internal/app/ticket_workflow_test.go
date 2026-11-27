package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/infrastructure/sessionruntime"
	core "thrasymedes/internal/usecase/session"
)

// The terminal-free caller selects the same real adapters and explicit
// transitions as the executable; only the external model transport is scripted.
func workflowTestDependencies() core.Dependencies {
	deps := sessionruntime.Dependencies()
	deps.Workflow.OpenSession = func(ctx context.Context, cfg core.Config) (*core.Session, error) {
		s, err := app.Open(ctx, cfg)
		if err != nil {
			return nil, err
		}
		return s.Session, nil
	}
	deps.Workflow.Review = app.Review
	deps.Workflow.ShowReview = app.ShowWorkspaceReview
	deps.Workflow.CommitProposal = app.CommitProposal
	deps.Workflow.CheckTicketCheckout = app.CheckTicketCheckout
	deps.Workflow.VerifyTicketCommit = app.VerifyTicketCommit
	return deps
}

type ticketModelTransport func(*http.Request) (*http.Response, error)

func (f ticketModelTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func ticketModelAnswer(text string) *http.Response {
	value, _ := json.Marshal(text)
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(fmt.Sprintf("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_ticket\",\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":%s}]}]}}\n\n", value)))}
}

func ticketAppFixture(t *testing.T) app.StartTicketWorkflowRequest {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	workspace := t.TempDir()
	for path, content := range map[string]string{
		"standards.md": "project standards", "first.md": "first ticket spec", "second.md": "second ticket spec",
		"manifest.json": `{"standards":["standards.md"],"tickets":[{"id":"second","depends_on":["first"],"spec":"second.md","acceptance":["second acceptance"]},{"id":"first","spec":"first.md","acceptance":["first acceptance"]}]}`,
	} {
		if err := os.WriteFile(filepath.Join(workspace, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return app.StartTicketWorkflowRequest{Workspace: workspace, ManifestPath: "manifest.json", Model: "gpt-4.1-mini"}
}

func TestTicketWorkflowAPIWaitsForQAAndResumesInDependencyOrder(t *testing.T) {
	ctx := context.Background()
	req := ticketAppFixture(t)
	var calls int
	var stages []string
	var observedTurns int
	opts := app.TicketWorkflowOptions{
		Dependencies: workflowTestDependencies(),
		OpenAIKey:    "sk-scripted-ticket-no-network",
		ObserveTurn: func(e app.TurnEvent) error {
			if e.Type == "model.response" {
				observedTurns++
			}
			return nil
		},
		ObserveWorkflow: func(e app.TicketWorkflowEvent) error {
			if e.RunID == "" {
				t.Fatal("missing workflow run ID")
			}
			if e.Stage == app.TicketImplementing {
				stages = append(stages, e.TicketID)
			}
			return nil
		},
		Transport: ticketModelTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			want := "first ticket spec"
			if calls >= 3 {
				want = "second ticket spec"
			}
			if !strings.Contains(string(body), want) || calls > 4 {
				t.Fatalf("unexpected dispatch %d: %s", calls, body)
			}
			if calls%2 == 0 {
				return ticketModelAnswer(`{"spec_compliance":"met","code_quality":"no changes"}`), nil
			}
			return ticketModelAnswer("implementation completed"), nil
		}),
	}
	assertWaiting := func(result app.TicketWorkflowResult, err error, ticket string, count int) session.Gate {
		t.Helper()
		if err != nil || result.RunID == "" || result.Completed || result.Gate == nil || result.Gate.Status != session.GatePending || calls != count {
			t.Fatalf("want pending QA for %s after %d calls; got %+v, %v, %d calls", ticket, count, result, err, calls)
		}
		var action app.TicketQAAction
		if err := json.Unmarshal(result.Gate.Action, &action); err != nil || action.Ticket != ticket {
			t.Fatalf("wrong QA action: %+v, %v", action, err)
		}
		return *result.Gate
	}
	approve := func(gate session.Gate) {
		t.Helper()
		if _, err := app.WorkspaceGate(req.Workspace, gate.ID, gate.Kind, gate.Fingerprint, "approve", opts.Dependencies); err != nil {
			t.Fatal(err)
		}
	}
	observe := opts.ObserveWorkflow
	disconnected := errors.New("client disconnected before dispatch")
	opts.ObserveWorkflow = func(e app.TicketWorkflowEvent) error {
		if e.Stage == app.TicketImplementing {
			return disconnected
		}
		return observe(e)
	}
	result, err := app.StartTicketWorkflow(ctx, req, opts)
	if !errors.Is(err, disconnected) || calls != 0 || result.RunID == "" {
		t.Fatalf("pre-dispatch stop: %+v, %v, %d calls", result, err, calls)
	}
	opts.ObserveWorkflow = observe
	resume := app.ResumeTicketWorkflowRequest{Workspace: req.Workspace, RunID: result.RunID}
	result, err = app.ResumeTicketWorkflow(ctx, resume, opts)
	first := assertWaiting(result, err, "first", 2)
	// Reopening normally is not consent: the same unresolved human gate must
	// block dispatch, including the dependency that appears first in the manifest.
	for range 2 {
		result, err = app.ResumeTicketWorkflow(ctx, resume, opts)
		if gate := assertWaiting(result, err, "first", 2); gate.ID != first.ID || gate.Fingerprint != first.Fingerprint {
			t.Fatalf("reopen changed the unresolved QA gate: %+v", gate)
		}
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	result, err = app.ResumeTicketWorkflow(cancelled, resume, opts)
	if gate := assertWaiting(result, err, "first", 2); gate.ID != first.ID || gate.Fingerprint != first.Fingerprint {
		t.Fatalf("original QA gate not preserved: %+v", gate)
	}
	approve(first)
	result, err = app.ResumeTicketWorkflow(ctx, resume, opts)
	second := assertWaiting(result, err, "second", 4)
	approve(second)
	for range 2 {
		result, err = app.ResumeTicketWorkflow(ctx, resume, opts)
		if err != nil || !result.Completed || result.Gate != nil || result.RunID != resume.RunID || calls != 4 {
			t.Fatalf("workflow did not complete without replay: %+v, %v, %d calls", result, err, calls)
		}
	}
	if strings.Join(stages, ",") != "first,second" || observedTurns != 2 {
		t.Fatalf("typed events: dispatched %v, observed %d completed model responses", stages, observedTurns)
	}
}

func TestTicketWorkflowAPIDoesNotReplayIncompleteAttempt(t *testing.T) {
	ctx := context.Background()
	req := ticketAppFixture(t)
	var calls int
	interrupted := errors.New("client disconnected before review")
	opts := app.TicketWorkflowOptions{
		Dependencies: workflowTestDependencies(),
		OpenAIKey:    "sk-scripted-ticket-no-network",
		Transport: ticketModelTransport(func(*http.Request) (*http.Response, error) {
			calls++
			return ticketModelAnswer("implementation completed"), nil
		}),
		ObserveWorkflow: func(e app.TicketWorkflowEvent) error {
			if e.Stage == app.TicketTurnFinished {
				return interrupted
			}
			return nil
		},
	}
	result, err := app.StartTicketWorkflow(ctx, req, opts)
	if !errors.Is(err, interrupted) || result.RunID == "" || calls != 1 {
		t.Fatalf("interrupted workflow: %+v, %v, %d calls", result, err, calls)
	}
	opts.ObserveWorkflow = nil
	result, err = app.ResumeTicketWorkflow(ctx, app.ResumeTicketWorkflowRequest{Workspace: req.Workspace, RunID: result.RunID}, opts)
	if err == nil || !strings.Contains(err.Error(), "refusing automatic replay") || result.Completed || calls != 1 {
		t.Fatalf("resumed incomplete workflow: %+v, %v, %d calls", result, err, calls)
	}
}

func TestResumeRouteReusesApprovedPlanWorkflow(t *testing.T) {
	ctx := context.Background()
	req := ticketAppFixture(t)
	responses := []string{
		`{"summary":"Implement the pinned specification"}`,
		`{"summary":"One implementation ticket","manifest":{"standards":["standards.md"],"tickets":[{"id":"first","acceptance":["spec verified"]}]}}`,
		"implementation completed",
		`{"spec_compliance":"met","code_quality":"no changes"}`,
	}
	calls := 0
	opts := app.TicketWorkflowOptions{Dependencies: workflowTestDependencies(), OpenAIKey: "sk-scripted-ticket-no-network", Transport: ticketModelTransport(func(*http.Request) (*http.Response, error) {
		if calls == len(responses) {
			t.Fatal("unexpected provider replay")
		}
		calls++
		return ticketModelAnswer(responses[calls-1]), nil
	})}
	cfg := app.Config{Dependencies: workflowTestDependencies(), Workspace: req.Workspace, Model: req.Model, WorkflowMode: "auto", OpenAIKey: opts.OpenAIKey, Transport: opts.Transport}
	s, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Resume, cfg.SessionID = true, s.ID()
	_, _, turnErr := s.Turn(ctx, "Implement a feature", nil, nil)
	pending, err := s.ResumeRoute()
	s.Close()
	var wait *app.AlignmentWait
	if !errors.As(turnErr, &wait) || err != nil || pending.Action != app.ResumeWaiting || pending.Gate.ID != wait.Gate.ID || calls != 2 {
		t.Fatalf("pending plan route: %+v, %v, %v, %d calls", pending, err, turnErr, calls)
	}
	gate := pending.Gate
	if _, err := app.WorkspaceGate(req.Workspace, gate.ID, gate.Kind, gate.Fingerprint, "approve", opts.Dependencies); err != nil {
		t.Fatal(err)
	}
	var runID, gateID string
	for _, status := range []session.GateStatus{session.GateApproved, session.GateFinished} {
		s, err := app.Open(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		route, err := s.ResumeRoute()
		if err != nil || route.Action != app.ResumePlannedWorkflow || route.Gate.Status != status {
			t.Fatalf("plan route: %+v, %v", route, err)
		}
		result, err := s.ResumePlannedTickets(ctx, route.Gate, opts)
		s.Close()
		if err != nil || result.RunID == "" || result.Gate == nil || result.Gate.Status != session.GatePending || calls != 4 {
			t.Fatalf("planned workflow: %+v, %v, %d calls", result, err, calls)
		}
		if status == session.GateApproved {
			runID, gateID = result.RunID, result.Gate.ID
		} else if result.RunID != runID || result.Gate.ID != gateID {
			t.Fatalf("finished plan did not reopen its pending workflow: %+v", result)
		}
	}
}
