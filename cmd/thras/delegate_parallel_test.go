package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDelegatedExplorersOverlapAndRespectAdmissionCap(t *testing.T) {
	c := newCLI(t)
	c.file("example.ts", "export const example = 17\n")
	const parent = "parallel parent marker"
	const batch = `{"explorers":[{"assignment":"left child","context":"left-only"},{"assignment":"right child","context":"right-only"}]}`
	overlap := make(chan struct{})
	var calls, arrived, children atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if strings.Contains(body, parent) {
			switch calls.Add(1) {
			case 1:
				complete(w, []obj{toolCall("wide", "delegate", `{"explorers":[{"assignment":"a"},{"assignment":"b"},{"assignment":"c"}]}`)}, nil)
			case 2:
				complete(w, []obj{toolCall("first_batch", "delegate", batch)}, nil)
			case 3:
				if !strings.Contains(body, "left finished") || !strings.Contains(body, "right finished") {
					t.Errorf("parent resumed early: %s", body)
				}
				complete(w, []obj{toolCall("second_batch", "delegate", batch)}, nil)
			case 4:
				complete(w, []obj{toolCall("fifth_child", "delegate", `{"explorers":[{"assignment":"fifth"}]}`)}, nil)
			case 5:
				if !strings.Contains(body, "admission limit reached") {
					t.Errorf("cap did not deny the fifth child: %s", body)
				}
				answer(w, "all batches done", nil)
			default:
				t.Error("unexpected parent request")
				w.WriteHeader(400)
			}
			return
		}
		left, right := strings.Contains(body, "left-only"), strings.Contains(body, "right-only")
		if left == right {
			t.Errorf("unexpected child or inherited sibling context: %s", body)
			w.WriteHeader(400)
			return
		}
		if strings.Contains(body, "export const example") {
			if left {
				answer(w, "left finished", nil)
			} else {
				answer(w, "right finished", nil)
			}
			return
		}
		children.Add(1)
		if arrived.Add(1) == 2 {
			close(overlap)
		}
		select {
		case <-overlap:
			complete(w, []obj{toolCall("read", "read_file", `{"path":"example.ts"}`)}, nil)
		case <-r.Context().Done():
			t.Error("explorer streams did not overlap")
		}
	}))
	defer server.Close()
	parentID := finishedSession(t, expectExit(t, c.cmd(server.URL, "run", "--delegate", "--output", "jsonl", parent), 0), "all batches done")
	status := expectExit(t, c.cmd("", "delegate", "status", parentID), 0)
	var report struct {
		Children []struct {
			ID       string `json:"session_id"`
			Status   string
			Requests []json.RawMessage
		}
	}
	if err := json.Unmarshal(status, &report); err != nil || len(report.Children) != 4 || children.Load() != 4 {
		t.Fatalf("expected four children: %s (%v)", status, err)
	}
	seen := map[string]bool{parentID: true, "": true}
	for _, child := range report.Children {
		if seen[child.ID] || child.Status != "completed" || len(child.Requests) != 2 {
			t.Fatalf("unexpected child: %s", status)
		}
		seen[child.ID] = true
	}
	c.content("example.ts", "export const example = 17\n")
}

func TestDelegatedWriterWaitsBehindReaders(t *testing.T) {
	readers, writer := newCLI(t), newCLI(t)
	writer.workspace = readers.workspace
	readers.file("fixture.ts", "export const untouched = true;\n")
	overlap, release := make(chan struct{}), make(chan struct{})
	var arrived atomic.Int32
	readServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if strings.Contains(body, "hold read leases") {
			if strings.Contains(body, "released reader") {
				answer(w, "reader parent finished", nil)
				return
			}
			complete(w, []obj{toolCall("readers", "delegate", `{"explorers":[{"assignment":"hold first reader"},{"assignment":"hold second reader"}]}`)}, nil)
			return
		}
		if arrived.Add(1) == 2 {
			close(overlap)
		}
		select {
		case <-release:
			answer(w, "released reader", nil)
		case <-r.Context().Done():
		}
	}))
	defer readServer.Close()
	var readOut strings.Builder
	reading := readers.cmdFor(time.Minute, readServer.URL, "run", "--delegate", "--output", "jsonl", "hold read leases")
	reading.Stdout = &readOut
	if err := reading.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if reading.ProcessState == nil {
			_ = reading.Process.Kill()
			_ = reading.Wait()
		}
	}()
	select {
	case <-overlap:
	case <-time.After(5 * time.Second):
		t.Fatal("readers did not overlap")
	}
	var writerCalls atomic.Int32
	writeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if !strings.Contains(body, "wait for reader leases") {
			select {
			case <-release:
				answer(w, "writer ran after readers", nil)
			default:
				t.Error("writer reached provider while readers held shared leases")
				w.WriteHeader(400)
			}
			return
		}
		if writerCalls.Add(1) == 1 {
			complete(w, []obj{delegateWriterCall("write only after the readers", "fixture.ts")}, nil)
			return
		}
		if !strings.Contains(body, "writer ran after readers") {
			t.Errorf("writer was not released: %s", body)
		}
		answer(w, "writer parent finished", nil)
	}))
	defer writeServer.Close()
	var writeOut strings.Builder
	writing := writer.cmd(writeServer.URL, "run", "--delegate", "--output", "jsonl", "wait for reader leases")
	writing.Stdout = &writeOut
	if err := writing.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if writing.ProcessState == nil {
			_ = writing.Process.Kill()
			_ = writing.Wait()
		}
	}()
	path := waitForDelegateJournal(t, writer, `"type":"delegation.admitted"`)
	parent := filepath.Base(filepath.Dir(path))
	status := expectExit(t, writer.cmd("", "delegate", "status", parent), 0)
	var report struct {
		Children []struct{ Requests []json.RawMessage }
	}
	if err := json.Unmarshal(status, &report); err != nil || len(report.Children) != 1 || len(report.Children[0].Requests) != 0 {
		t.Fatalf("waiting writer started a request: %s (%v)", status, err)
	}
	close(release)
	waitExit(t, writing, 0, &writeOut)
	finishedSession(t, []byte(writeOut.String()), "writer parent finished")
	waitExit(t, reading, 0, &readOut)
	finishedSession(t, []byte(readOut.String()), "reader parent finished")
	readers.content("fixture.ts", "export const untouched = true;\n")
}

func TestDelegatedExplorerDeadline(t *testing.T) {
	if os.Getenv("THRAS_M7_DEADLINE") != "1" {
		t.Skip("set THRAS_M7_DEADLINE=1 to run the real 45-second deadline")
	}
	c := newCLI(t)
	var rounds atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch rounds.Add(1) {
		case 1:
			complete(w, []obj{toolCall("dispatch", "delegate", `{"explorers":[{"assignment":"wait for actual deadline"}]}`)}, nil)
		case 2:
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case 3:
			if !strings.Contains(body, "time limit reached") {
				t.Errorf("wrong deadline outcome: %s", body)
			}
			answer(w, "parent recovered from child deadline", nil)
		default:
			t.Error("unexpected deadline request")
			w.WriteHeader(400)
		}
	}))
	defer s.Close()
	started := time.Now()
	id := finishedSession(t, expectExit(t, c.cmdFor(time.Minute, s.URL, "run", "--delegate", "--output", "jsonl", "deadline test"), 0), "parent recovered from child deadline")
	t.Logf("real child deadline completed after %s", time.Since(started).Round(time.Millisecond))
	status := expectExit(t, c.cmd("", "delegate", "status", id), 0)
	var report struct {
		Children []struct {
			Status   string
			Requests []json.RawMessage
		}
	}
	if err := json.Unmarshal(status, &report); err != nil || len(report.Children) != 1 || report.Children[0].Status != "failed" || len(report.Children[0].Requests) != 1 {
		t.Fatalf("deadline status: %s (%v)", status, err)
	}
}

func TestDelegatedExplorerStopNeverReplays(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		stop         func(*os.Process) error
	}{
		{"interrupt", "stopped", func(p *os.Process) error { return p.Signal(os.Interrupt) }},
		{"kill", "interrupted", (*os.Process).Kill},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCLI(t)
			started, disconnected := make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				readRequest(t, r)
				switch calls.Add(1) {
				case 1:
					complete(w, []obj{toolCall("dispatch", "delegate", `{"explorers":[{"assignment":"wait for cancellation"}]}`)}, nil)
				case 2:
					w.Header().Set("Content-Type", "text/event-stream")
					w.WriteHeader(200)
					w.(http.Flusher).Flush()
					close(started)
					<-r.Context().Done()
					close(disconnected)
				default:
					t.Error("unexpected provider request")
					w.WriteHeader(400)
				}
			}))
			defer s.Close()
			var stdout, stderr strings.Builder
			cmd := c.cmd(s.URL, "run", "--delegate", "--output", "jsonl", "stop parent")
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
			}()
			select {
			case <-started:
			case <-time.After(10 * time.Second):
				t.Fatal("child did not reach provider")
			}
			if err := tc.stop(cmd.Process); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Wait(); err == nil || (tc.name == "interrupt" && cmd.ProcessState.ExitCode() != 130) {
				t.Fatalf("unexpected stop: %v %s %s", err, stdout.String(), stderr.String())
			}
			select {
			case <-disconnected:
			case <-time.After(5 * time.Second):
				t.Fatal("child stream did not disconnect")
			}
			events := records(t, stdout.String())
			if len(events) == 0 {
				t.Fatal("no parent journal ID")
			}
			id, _ := events[0]["session_id"].(string)
			status := expectExit(t, c.cmd(s.URL, "delegate", "status", id), 0)
			var report struct {
				Children []struct {
					ID       string `json:"session_id"`
					Status   string
					Requests []json.RawMessage
				}
			}
			if err := json.Unmarshal(status, &report); err != nil || len(report.Children) != 1 || report.Children[0].Status != tc.status || len(report.Children[0].Requests) != 1 {
				t.Fatalf("unexpected child status: %s (%v)", status, err)
			}
			if out, err := c.cmd(s.URL, "resume", "--non-interactive", report.Children[0].ID).CombinedOutput(); err == nil || !strings.Contains(string(out), "cannot be resumed") {
				t.Fatalf("child resume: %s (%v)", out, err)
			}
			if calls.Load() != 2 {
				t.Fatalf("status/resume contacted provider: %d", calls.Load())
			}
		})
	}
}
