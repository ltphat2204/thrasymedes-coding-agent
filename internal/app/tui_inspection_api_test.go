package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

func TestChildInspectionDistinguishesActiveUnknownAndRecordedCompletion(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	ready, release := make(chan struct{}), make(chan struct{})
	var arrived atomic.Int32
	cfg := app.Config{Dependencies: sessionDependencies(), Workspace: t.TempDir(), WorkflowMode: "direct", Delegate: true, Model: "gpt-4.1-mini", OpenAIKey: "sk-scripted", Transport: scriptedModel(func(r *http.Request) (*http.Response, error) {
		var request struct{ Input json.RawMessage }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		if strings.Contains(string(request.Input), "parent inspection marker") {
			if strings.Contains(string(request.Input), "child complete") {
				return response(completed(`[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"parent complete"}]}]`)), nil
			}
			return response(completed(`[{"type":"function_call","id":"fc_child","call_id":"child","name":"delegate","arguments":"{\"explorers\":[{\"assignment\":\"child fixture a\"},{\"assignment\":\"child fixture b\"}]}","status":"completed"}]`)), nil
		}
		if arrived.Add(1) == 2 {
			close(ready)
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		return response(completed(`[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"child complete"}]}]`)), nil
	})}
	s, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, o, err := s.Turn(ctx, "parent inspection marker", nil, nil)
		if err == nil && o.Status != "completed" {
			err = fmt.Errorf("turn: %+v", o)
		}
		done <- err
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("child not active")
	}
	active, err := s.InspectChildren("", 1)
	if err != nil || len(active.Children) != 1 {
		t.Fatalf("active children: %+v %v", active, err)
	}
	child := active.Children[0]
	if active.Next == "" {
		t.Fatal("bounded child list omitted next cursor")
	}
	older, err := s.InspectChildren(active.Next, 1)
	if err != nil || len(older.Children) != 1 || older.Children[0].ID == child.ID || older.Next != "" {
		t.Fatalf("older child page: %+v %v", older, err)
	}
	if !child.ControllerKnown || !child.ControllerActive || !strings.Contains(child.Status, "unknown") {
		t.Fatalf("active does not imply success: %+v", child)
	}
	if _, err := s.InspectChildren("", 21); err == nil {
		t.Fatal("unbounded child page accepted")
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
		done <- nil
	case <-time.After(5 * time.Second):
		t.Fatal("parent did not finish")
	}
	recorded, err := s.InspectChildren("", 1)
	if err != nil || len(recorded.Children) != 1 {
		t.Fatalf("recorded: %+v %v", recorded, err)
	}
	if got := recorded.Children[0]; got.ID != child.ID || !got.ControllerKnown || got.ControllerActive || got.Status != "recorded completed" {
		t.Fatalf("recorded evidence: %+v", got)
	}
	if err := os.RemoveAll(filepath.Join(os.Getenv("XDG_STATE_HOME"), "thras", "sessions", child.ID)); err != nil {
		t.Fatal(err)
	}
	missing, err := s.InspectChildren("", 1)
	if err != nil || len(missing.Children) != 1 || missing.Children[0].ControllerKnown || !strings.Contains(missing.Children[0].Status, "unknown") {
		t.Fatalf("missing child evidence must remain unknown: %+v %v", missing, err)
	}
	// Oversized retained journals are refused before decoding, rather than
	// pulling arbitrary raw output into a secondary view.
	path := filepath.Join(os.Getenv("XDG_STATE_HOME"), "thras", "sessions", s.ID(), "session.jsonl")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString(strings.Repeat(" ", 4<<20))
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.InspectChildren("", 1); err == nil || !strings.Contains(err.Error(), "inspection load limit") {
		t.Fatalf("oversized inspection was not bounded: %v", err)
	}
}

func TestHeldSessionTraceInspectionPagesRecordedToolDetail(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	workspace := t.TempDir()
	content := "TRACE-HEAD\n" + strings.Repeat("bounded UTF-8 λ detail\n", 260) + "TRACE-TAIL"
	if err := os.WriteFile(filepath.Join(workspace, "source.txt"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	requests := 0
	s, err := app.Open(t.Context(), app.Config{Dependencies: sessionDependencies(), Workspace: workspace, WorkflowMode: "direct", Model: "gpt-4.1-mini", OpenAIKey: "sk-scripted", Transport: scriptedModel(func(*http.Request) (*http.Response, error) {
		requests++
		if requests == 1 {
			return response(completed(`[{"type":"function_call","id":"fc_read","call_id":"read_trace","name":"read_file","arguments":"{\"path\":\"source.txt\"}","status":"completed"},{"type":"function_call","id":"fc_read2","call_id":"read_trace2","name":"read_file","arguments":"{\"path\":\"source.txt\"}","status":"completed"}]`)), nil
		}
		if requests > 2 {
			t.Error("inspection invoked model")
		}
		return response(completed(`[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"read complete"}]}]`)), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, o, err := s.Turn(t.Context(), "read source", nil, nil); err != nil || o.Status != "completed" {
		t.Fatalf("turn: %+v %v", o, err)
	}
	refs, err := s.InspectTraces("", 1)
	if err != nil || len(refs.References) != 1 || refs.References[0].Tool != "read_file" {
		t.Fatalf("refs: %+v %v", refs, err)
	}
	if refs.Next == "" {
		t.Fatal("bounded list omitted its next cursor")
	}
	older, err := s.InspectTraces(refs.Next, 1)
	if err != nil || len(older.References) != 1 || older.References[0].ID == refs.References[0].ID || older.Next != "" {
		t.Fatalf("older references: %+v %v", older, err)
	}
	if _, err := s.InspectTraces("", 21); err == nil {
		t.Fatal("unbounded reference list accepted")
	}
	var detail strings.Builder
	offset := 0
	for pages := 0; pages < 10; pages++ {
		page, err := s.InspectTrace(refs.References[0].ID, offset, 1024)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Text) > 1024 {
			t.Fatal("unbounded detail")
		}
		detail.WriteString(page.Text)
		if !page.More {
			break
		}
		if page.NextOffset <= offset {
			t.Fatal("paging did not advance")
		}
		offset = page.NextOffset
	}
	if !strings.Contains(detail.String(), "TRACE-HEAD") || !strings.Contains(detail.String(), "TRACE-TAIL") || !strings.Contains(detail.String(), "recorded result") {
		t.Fatalf("missing recorded detail: %q", detail.String())
	}
	if _, err := s.InspectTrace(fmt.Sprintf("%s:99999", s.ID()), 0, 4096); err == nil {
		t.Fatal("missing reference accepted")
	}
	if _, err := s.InspectTrace(refs.References[0].ID, 0, core.InspectionPageBytes+1); err == nil {
		t.Fatal("unbounded page accepted")
	}
	if requests != 2 {
		t.Fatal("local reads invoked inference")
	}
}

func TestHeldSessionContextInspectionIsReadOnlyAndLabelsUnknowns(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, ".agents", "skills", "focused"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".agents", "skills", "focused", "SKILL.md"), []byte("---\nname: focused\ndescription: fixture\n---\nInspect only.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := app.Open(t.Context(), app.Config{Dependencies: sessionDependencies(), Workspace: workspace, WorkflowMode: "direct", Skill: "focused", Model: "gpt-4.1-mini", OpenAIKey: "sk-scripted", Transport: scriptedModel(func(*http.Request) (*http.Response, error) {
		t.Error("inspection dispatched inference")
		return nil, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	before, err := os.ReadFile(filepath.Join(os.Getenv("XDG_STATE_HOME"), "thras", "sessions", s.ID(), "session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	view, err := s.InspectContext()
	if err != nil {
		t.Fatal(err)
	}
	if view.EstimatedInput <= 0 || view.ActiveSkill != "focused" || view.ProviderUsage != nil || !strings.Contains(view.MCPResources, "unknown") {
		t.Fatalf("context: %+v", view)
	}
	if !strings.Contains(view.EstimateNote, "not provider usage") {
		t.Fatalf("misleading estimate: %+v", view)
	}
	// The held writer lock must remain exclusive throughout inspection.
	if other, err := app.Open(t.Context(), app.Config{Dependencies: sessionDependencies(), Workspace: workspace, Resume: true, SessionID: s.ID(), OpenAIKey: "sk-scripted"}); err == nil {
		other.Close()
		t.Fatal("inspection released ownership")
	}
	after, err := os.ReadFile(filepath.Join(os.Getenv("XDG_STATE_HOME"), "thras", "sessions", s.ID(), "session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("read-only inspection appended history")
	}
}
