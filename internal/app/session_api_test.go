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
	"thrasymedes/internal/usecase/agent"
)

type scriptedModel func(*http.Request) (*http.Response, error)

func (f scriptedModel) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(events string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(events))}
}

func completed(items string) string {
	return `event: response.completed` + "\n" + `data: {"type":"response.completed","response":{"id":"resp_scripted","status":"completed","output":` + items + `}}` + "\n\n"
}

func TestSessionAPIWithoutTerminal(t *testing.T) {
	workspace := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	for _, name := range []string{"accept.txt", "deny.txt"} {
		if err := os.WriteFile(filepath.Join(workspace, name), []byte("original\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name, want string) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(workspace, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v; want %q", name, got, err, want)
		}
	}
	var requests int
	cfg := app.Config{Workspace: workspace, Model: "gpt-4.1-mini", OpenAIKey: "sk-scripted-no-network", WorkflowMode: "direct", Transport: scriptedModel(func(r *http.Request) (*http.Response, error) {
		requests++
		if requests == 1 {
			var calls []map[string]string
			for i, name := range []string{"accept.txt", "deny.txt"} {
				args, _ := json.Marshal(map[string]string{"path": name, "content": "changed\n"})
				calls = append(calls, map[string]string{"type": "function_call", "id": fmt.Sprint("fc_", i), "call_id": fmt.Sprint("call_", i), "name": "edit_file", "arguments": string(args), "status": "completed"})
			}
			data, _ := json.Marshal(calls)
			return response(completed(string(data))), nil
		}
		if requests == 3 {
			return response(completed(`[{"type":"function_call","id":"fc_interrupted","call_id":"interrupted","name":"edit_file","arguments":"{\"path\":\"accept.txt\",\"content\":\"not applied\"}","status":"completed"}]`)), nil
		}
		return response("event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"done\"}\n\n" + completed(`[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}]`)), nil
	})}
	s, err := app.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var events []app.TurnEvent
	observe := func(event app.TurnEvent) error { events = append(events, event); return nil }
	var approvals int
	finished, out, err := s.Turn(context.Background(), "Update the files", func(_ context.Context, title string) agent.Decision {
		approvals++
		event := events[len(events)-1]
		if event.Approval == nil || event.Approval.CallID != fmt.Sprint("call_", approvals-1) || event.Approval.Tool != "edit_file" {
			t.Fatalf("approval was not announced for the reviewed action: %+v (%s)", event, title)
		}
		if strings.Contains(title, "accept.txt") {
			check("accept.txt", "original\n")
			return agent.Approved
		}
		if !strings.Contains(title, "deny.txt") {
			t.Fatalf("wrong edit preview: %s", title)
		}
		check("deny.txt", "original\n")
		return agent.Denied
	}, observe)
	if err != nil || out.Status != "completed" || approvals != 2 || finished.SessionID != s.ID() {
		t.Fatalf("turn: %+v %+v approvals=%d: %v", finished, out, approvals, err)
	}
	check("accept.txt", "changed\n")
	check("deny.txt", "original\n")
	var streamed string
	for _, e := range events {
		if e.Type == "model.delta" {
			streamed += e.Delta
		}
	}
	if streamed != "done" {
		t.Fatalf("stream: %q", streamed)
	}
	// Simulate an interrupted observer immediately after the durable start.
	// Recovery cannot infer whether a started action ran.
	_, interrupted, err := s.Turn(context.Background(), "Make a second change", func(context.Context, string) agent.Decision { return agent.Approved }, func(e app.TurnEvent) error {
		if e.Type == "tool.started" {
			return errors.New("observer disconnected")
		}
		return nil
	})
	if err != nil || interrupted.Status != "failed" {
		t.Fatalf("interrupted turn: %+v %v", interrupted, err)
	}
	cfg.Resume, cfg.SessionID = true, s.ID()
	s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg.Transport = scriptedModel(func(r *http.Request) (*http.Response, error) {
		if !strings.Contains(r.URL.Host, "openai.com") {
			t.Fatalf("unexpected endpoint %s", r.URL.Host)
		}
		cancel()
		return nil, r.Context().Err()
	})
	resumed, err := app.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	unknown, err := resumed.UnknownOutcomes()
	if err != nil || len(unknown) != 1 || unknown[0].Path != "accept.txt" || unknown[0].Name != "edit_file" {
		t.Fatalf("unknown outcomes: %+v %v", unknown, err)
	}
	_, out, err = resumed.Turn(ctx, "Continue", nil, nil)
	if err != nil || out.Status != "stopped" {
		t.Fatalf("cancelled turn: %+v %v", out, err)
	}
	check("accept.txt", "changed\n")
	check("deny.txt", "original\n")
}
