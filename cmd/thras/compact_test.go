package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestManualCompactionUsesPinnedRouteWithoutStartingTurn(t *testing.T) {
	cli := newCLI(t)
	cli.file("source.txt", strings.Repeat("large old evidence\n", 380))
	var requests atomic.Int32
	var sourceEvent, resultEvent atomic.Value
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		var req struct {
			Instructions string
			Model        string
			Tools        []json.RawMessage
		}
		if err := json.Unmarshal([]byte(body), &req); err != nil || req.Model != "gpt-4.1-mini" {
			t.Errorf("wrong pinned route: %+v, %v", req, err)
		}
		switch request := requests.Add(1); request {
		case 1, 2, 3:
			complete(w, []obj{toolCall(fmt.Sprintf("call_%d", request), "read_file", `{"path":"source.txt"}`)}, nil)
		case 4:
			answer(w, "Finished initial turn.", nil)
		case 5, 6:
			source, result := sourceEvent.Load().(string), resultEvent.Load().(string)
			if len(req.Tools) != 0 || !strings.HasPrefix(req.Instructions, "Summarize an older part") || !strings.Contains(body, source) || !strings.Contains(body, result) {
				t.Errorf("manual summary should be tool-free with durable sources: %.300s", body)
			}
			if request == 5 {
				if !strings.Contains(body, "large old evidence") {
					t.Error("first attempt should include a bounded preview")
				}
				close(started)
				<-r.Context().Done()
				return
			}
			if strings.Contains(body, "large old evidence") {
				t.Error("retry should use evidence references in place of old tool output")
			}
			summary, _ := json.Marshal(obj{"objective": "Historical review of source.txt", "source_events": []string{source}})
			answer(w, string(summary), nil)
		case 7:
			if !strings.Contains(body, "[Historical compaction:") || strings.Contains(body, `"call_id":"call_1"`) || !strings.Contains(body, `"call_id":"call_3"`) || !strings.Contains(body, "Fresh instruction") {
				t.Error("resume did not restore the compacted view with its intact tail")
			}
			answer(w, "Finished fresh turn.", nil)
		default:
			t.Errorf("unexpected provider request %d", request)
		}
	}))
	defer server.Close()
	initial, err := cli.cmd(server.URL, "run", "--output", "jsonl", "Original instruction").Output()
	if err != nil {
		t.Fatalf("initial turn: %v: %s", err, initial)
	}
	events := records(t, string(initial))
	id := events[0]["session_id"].(string)
	for _, event := range events {
		switch event["type"] {
		case "model.response":
			if sourceEvent.Load() == nil {
				sourceEvent.Store(event["id"].(string))
			}
		case "tool.completed":
			if resultEvent.Load() == nil {
				resultEvent.Store(event["id"].(string))
			}
		}
	}
	workflowBefore := expectExit(t, cli.cmd("", "workflow", "explain", "--session", id), 0)
	workflowReport(t, workflowBefore)
	interrupted := cli.cmd(server.URL, "compact", id)
	if err := interrupted.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = interrupted.Process.Kill()
		_ = interrupted.Wait()
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("manual compaction didn't reach the provider")
	}
	pending, _ := cli.session(id)
	if last := pending[len(pending)-1]; last["type"] != "compaction.started" || last["task_id"] != nil {
		t.Fatalf("provider reached before a durable attempt, or with a coding task: %+v", last)
	}
	if err := interrupted.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = interrupted.Wait()
	output, err := cli.cmd(server.URL, "compact", id).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Compaction checkpoint:") || !strings.Contains(string(output), "attempts at this boundary: 2") {
		t.Fatalf("manual compaction: %v: %s", err, output)
	}
	if after := expectExit(t, cli.cmd("", "workflow", "explain", "--session", id), 0); !bytes.Equal(after, workflowBefore) {
		t.Fatalf("compaction changed recorded workflow: %s", after)
	}
	sealed, _ := cli.session(id)
	for _, kind := range []string{"task.started", "task.finished", "compaction.started", "compaction.checkpoint"} {
		var count int
		for _, event := range sealed {
			if event["type"] == kind {
				if strings.HasPrefix(kind, "compaction.") && event["task_id"] != nil {
					t.Fatalf("manual compaction event belongs to a coding task: %+v", event)
				}
				count++
			}
		}
		want := 1
		if kind == "compaction.started" {
			want = 2
		}
		if count != want {
			t.Fatalf("got %d %s events, want %d", count, kind, want)
		}
	}
	if output, err := cli.cmd(server.URL, "resume", id).CombinedOutput(); err != nil || requests.Load() != 6 {
		t.Fatalf("idle resume unexpectedly called the provider: %v: %s", err, output)
	}
	resume := cli.cmd(server.URL, "resume", id)
	resume.Stdin = strings.NewReader("Fresh instruction\n")
	if output, err := resume.CombinedOutput(); err != nil || requests.Load() != 7 || !strings.Contains(string(output), "Finished fresh turn.") {
		t.Fatalf("resume %v: %s; provider requests = %d", err, output, requests.Load())
	}
}
