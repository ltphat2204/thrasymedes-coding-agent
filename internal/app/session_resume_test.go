package app_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
)

// Exercise the same application entry point as chat/resume, without a terminal.
// Process tests cover argument parsing and rendering separately.
func TestSessionAPIResumeRefusesDriftWithoutAppending(t *testing.T) {
	home, workspace := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	const check = `["/usr/bin/true"]`
	requests := 0
	cfg := app.Config{
		Dependencies: sessionruntime.Dependencies(), Workspace: workspace,
		Model: "gpt-4.1-mini", OpenAIKey: "sk-original-scripted-key",
		WorkflowMode: "direct", ProjectCheck: check,
		Transport: scriptedModel(func(r *http.Request) (*http.Response, error) {
			requests++
			body, err := io.ReadAll(r.Body)
			if err != nil || !strings.Contains(string(body), `"model":"gpt-4.1-mini"`) {
				t.Fatalf("resume did not use pinned model: %s (%v)", body, err)
			}
			return response(completed(`[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"resumed"}]}]`)), nil
		}),
	}
	s, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Resume, cfg.SessionID = true, s.ID()
	s.Close()
	journal := filepath.Join(home, "state", "thras", "sessions", cfg.SessionID, "session.jsonl")
	prefix, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, diagnostic string
		change           func(*app.Config)
	}{
		{"workspace", "workspace differs", func(c *app.Config) { c.Workspace = t.TempDir() }},
		{"provider", "model route differs", func(c *app.Config) { c.Provider = "chatgpt" }},
		{"endpoint", "model route differs", func(c *app.Config) { c.Endpoint = "different-endpoint" }},
		{"model", "model route differs", func(c *app.Config) { c.Model, c.ExplicitModel = "different-model", true }},
		{"credential", "credential differs", func(c *app.Config) { c.OpenAIKey = "sk-replaced-scripted-key" }},
		{"check disabled", "project check differs", func(c *app.Config) { c.ProjectCheck = "" }},
		{"check argv", "project check differs", func(c *app.Config) { c.ProjectCheck = `["/usr/bin/true","different"]` }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := cfg
			tc.change(&changed)
			opened, err := app.Open(t.Context(), changed)
			if opened != nil {
				opened.Close()
			}
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("resume: %v; want %q", err, tc.diagnostic)
			}
			got, err := os.ReadFile(journal)
			if err != nil || !bytes.Equal(got, prefix) || requests != 0 {
				t.Fatalf("refused resume changed journal or contacted model: requests=%d, read=%v", requests, err)
			}
		})
	}
	// Every failed open must release its journal lock. An implicit default model
	// and equivalent JSON formatting must not override the saved route/check.
	cfg.Model = "an-unselected-default"
	cfg.ProjectCheck = "[\n  \"/usr/bin/true\"\n]"
	resumed, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	provider, endpoint, model := resumed.Route()
	if provider != "openai" || endpoint != "" || model != "gpt-4.1-mini" || requests != 0 {
		t.Fatalf("opening resume changed pinned route or dispatched work: %s %s %s (%d requests)", provider, endpoint, model, requests)
	}
	_, out, err := resumed.Turn(t.Context(), "Fresh instruction", nil, nil)
	if err != nil || out.Status != "completed" || out.Text != "resumed" || requests != 1 {
		t.Fatalf("fresh turn: %+v, %v (%d requests)", out, err, requests)
	}
	got, err := os.ReadFile(journal)
	if err != nil || !bytes.HasPrefix(got, prefix) || len(got) <= len(prefix) {
		t.Fatalf("fresh turn did not append to unchanged journal prefix: %v", err)
	}
}

func TestSessionAPIResumeRejectsRepeatedUnknownCallWithoutReplay(t *testing.T) {
	home, workspace := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	path := filepath.Join(workspace, "file.txt")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := app.Config{
		Dependencies: sessionruntime.Dependencies(), Workspace: workspace,
		Model: "gpt-4.1-mini", OpenAIKey: "sk-scripted-no-network", WorkflowMode: "direct",
		Transport: scriptedModel(func(*http.Request) (*http.Response, error) {
			return response(completed(`[{"type":"function_call","id":"fc_interrupted","call_id":"interrupted","name":"edit_file","arguments":"{\"path\":\"file.txt\",\"content\":\"must not replay\"}","status":"completed"}]`)), nil
		}),
	}
	s, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, out, err := s.Turn(t.Context(), "Edit the file", func(context.Context, string) agent.Decision {
		return agent.Approved
	}, func(e app.TurnEvent) error {
		if e.Type == "tool.started" {
			return errors.New("observer disconnected after durable start")
		}
		return nil
	})
	if err != nil || out.Status != "failed" {
		t.Fatalf("interrupted turn: %+v, %v", out, err)
	}
	unknown, err := s.UnknownOutcomes()
	if err != nil || len(unknown) != 1 || unknown[0].Name != "edit_file" || unknown[0].Path != "file.txt" {
		t.Fatalf("interrupted outcome: %+v, %v", unknown, err)
	}
	start := unknown[0].ID
	cfg.Resume, cfg.SessionID = true, s.ID()
	s.Close()
	// Model history drops the incomplete protocol group, but its call ID must
	// remain reserved. A repeated ID is not a fresh authorization opportunity.
	resumed, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	_, out, err = resumed.Turn(t.Context(), "Report the unknown outcome", func(context.Context, string) agent.Decision {
		t.Fatal("repeated historical call requested a new approval")
		return agent.Approved
	}, func(e app.TurnEvent) error {
		if e.Type == "tool.started" || e.Approval != nil {
			t.Fatalf("repeated historical call reached execution: %+v", e)
		}
		return nil
	})
	if err != nil || out.Status != "failed" || !strings.Contains(out.Error, "repeated a tool call ID") {
		t.Fatalf("repeated unknown call: %+v, %v", out, err)
	}
	unknown, err = resumed.UnknownOutcomes()
	if err != nil || len(unknown) != 1 || unknown[0].ID != start {
		t.Fatalf("fresh turn resolved or duplicated an unknown outcome: %+v, %v", unknown, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "original" {
		t.Fatalf("recovery replayed the interrupted edit: %q, %v", got, err)
	}
}
