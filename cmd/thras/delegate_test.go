package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDelegationStatusCLIContract(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		answer(w, "done", nil)
	}))
	defer server.Close()
	ordinary := finishedSession(t, expectExit(t, c.cmd(server.URL, "run", "--output", "jsonl", "ordinary"), 0), "done")
	delegated := finishedSession(t, expectExit(t, c.cmd(server.URL, "run", "--delegate", "--output", "jsonl", "no child needed"), 0), "done")
	for _, tc := range []struct {
		name, diagnostic string
		args             []string
		exit             int
	}{
		{"usage", "Usage: thras delegate status SESSION_ID\n", []string{"delegate", "status"}, 2},
		{"invalid ID", "provide a valid session ID\n", []string{"delegate", "status", "invalid"}, 1},
		{"not opted in", "session was not opted into delegation\n", []string{"delegate", "status", ordinary}, 1},
		{"recorded status", "", []string{"delegate", "status", delegated}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			cmd := c.cmd(server.URL, tc.args...)
			cmd.Stderr = &stderr
			stdout := expectExit(t, cmd, tc.exit)
			if stderr.String() != tc.diagnostic {
				t.Fatalf("stderr=%q; want %q", stderr.String(), tc.diagnostic)
			}
			if tc.exit != 0 {
				if len(stdout) != 0 {
					t.Fatalf("error wrote stdout: %s", stdout)
				}
				return
			}
			var report obj
			if err := json.Unmarshal(stdout, &report); err != nil {
				t.Fatal(err)
			}
			run, ok := report["run"].(map[string]any)
			if !ok || run["session_id"] != delegated || run["status"] != "completed" || report["cost"] != "unknown" || report["children"] != nil {
				t.Fatalf("wrong status JSON: %s", stdout)
			}
		})
	}
	if requests.Load() != 2 {
		t.Fatalf("status dispatched provider: %d requests; want only the two fixture runs", requests.Load())
	}
}

func TestDelegatedChildModelAndToolLimits(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		batch, requests, tools int
	}{
		{"oversized batch", 7, 1, 0},
		{"last round cannot start tools", 3, 3, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCLI(t)
			c.file("fixture.txt", "fixture")
			var rounds atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := readRequest(t, r)
				if strings.Contains(body, "parent budget test") {
					if strings.Contains(body, "dispatch_limits") {
						if !strings.Contains(body, "turn model or tool call limit reached") {
							t.Errorf("missing budget refusal: %s", body)
						}
						answer(w, "limit test done", nil)
					} else {
						complete(w, []obj{toolCall("dispatch_limits", "delegate", `{"explorers":[{"assignment":"try repeated reads"}]}`)}, nil)
					}
					return
				}
				n := int(rounds.Add(1))
				if n > tc.requests {
					t.Error("child exceeded model budget")
					w.WriteHeader(400)
					return
				}
				calls := make([]obj, tc.batch)
				for i := range calls {
					calls[i] = toolCall("read"+strconv.Itoa(n*tc.batch+i), "read_file", `{"path":"fixture.txt"}`)
				}
				complete(w, calls, nil)
			}))
			defer server.Close()
			parent := finishedSession(t, expectExit(t, c.cmd(server.URL, "run", "--delegate", "--output", "jsonl", "parent budget test"), 0), "limit test done")
			status := expectExit(t, c.cmd("", "delegate", "status", parent), 0)
			var report struct {
				Children []struct {
					ID string `json:"session_id"`
				}
			}
			if err := json.Unmarshal(status, &report); err != nil || len(report.Children) != 1 || int(rounds.Load()) != tc.requests {
				t.Fatalf("wrong request count: %v %s", err, status)
			}
			journal, _ := c.session(report.Children[0].ID)
			starts := 0
			for _, e := range journal {
				if e["type"] == "tool.started" {
					starts++
				}
			}
			if starts != tc.tools {
				t.Fatalf("started %d tools, want %d", starts, tc.tools)
			}
		})
	}
}

func TestOneShotDelegation(t *testing.T) {
	c := newCLI(t)
	c.file("fixture.txt", "fixture evidence")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch {
		case strings.Contains(body, "child-only assignment") && !strings.Contains(body, "parent-only prompt"):
			if !strings.Contains(body, `"max_output_tokens":512`) || !strings.Contains(body, `"name":"read_file"`) || strings.Contains(body, `"name":"delegate"`) {
				t.Errorf("unexpected child request: %s", body)
			}
			results := toolResults(t, body)
			if results["forbidden"] != nil {
				for _, id := range []string{"forbidden", "check"} {
					result, _ := results[id].(obj)
					if result["error"] != "tool denied by delegated scope" || result["content"] != nil {
						t.Errorf("child call %s was not denied: %v", id, result)
					}
				}
				answer(w, "child finished", obj{"usage": obj{"input_tokens": 42, "output_tokens": 9, "total_tokens": 51}})
			} else {
				if strings.Contains(body, `"name":"list_directory"`) {
					t.Error("listing was advertised to a child")
				}
				complete(w, []obj{pathCall("forbidden", "list_directory", "."), toolCall("check", "run_check", "{}")}, nil)
			}
		case strings.Contains(body, "child finished"):
			answer(w, "parent finished", nil)
		case strings.Contains(body, `"name":"delegate"`):
			complete(w, []obj{toolCall("dispatch", "delegate", `{"explorers":[{"assignment":"child-only assignment"}]}`)}, nil)
		default:
			answer(w, "no delegation", nil)
		}
	}))
	defer server.Close()
	ordinary, err := c.cmd(server.URL, "run", "parent-only prompt").Output()
	if err != nil || !strings.Contains(string(ordinary), "no delegation") {
		t.Fatalf("ordinary: %s (%v)", ordinary, err)
	}
	run, err := c.cmd(server.URL, "run", "--delegate", "--output", "json", "parent-only prompt").Output()
	if err != nil || !strings.Contains(string(run), "parent finished") {
		t.Fatalf("delegated: %s (%v)", run, err)
	}
	var result struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(run, &result); err != nil || result.SessionID == "" {
		t.Fatalf("missing session: %s (%v)", run, err)
	}
	status, err := c.cmd("", "delegate", "status", result.SessionID).CombinedOutput()
	for _, want := range []string{result.SessionID, "child-only assignment", "completed", `"usage":null`, `"total_tokens":51`, `"cost":"unknown"`} {
		if err != nil || !strings.Contains(string(status), want) {
			t.Fatalf("status missing %q: %s (%v)", want, status, err)
		}
	}
}
