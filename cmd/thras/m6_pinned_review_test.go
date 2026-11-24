package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/infrastructure/session"
)

func TestM6FreshPinnedReviewReceivesEvidenceAndCannotWrite(t *testing.T) {
	c := newCLI(t)
	c.file("work.txt", "original\n")
	c.file("ticket.md", "Feature acceptance: replace original with reviewed.\n")
	c.file("AGENTS.md", "Keep one line in work.txt.\n")
	implementation := editServer(t, []obj{editCall("impl-edit", "work.txt", "reviewed\n")}, func(results obj) {
		if r, _ := results["impl-edit"].(obj); r["error"] != nil {
			t.Errorf("implementation edit: %v", r)
		}
	})
	tty, review, wait := startTTYRun(t, c.cmd(implementation.URL, "run", "--output", "jsonl", "Implementation transcript marker 7338"))
	review()
	if _, err := tty.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	events := wait(0)
	originalID := events[len(events)-1]["session_id"].(string)
	c.content("work.txt", "reviewed\n")
	var rounds atomic.Int32
	const findings = `{"spec_compliance":"Matches the ticket.","code_quality":"One simple line."}`
	reviewer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch rounds.Add(1) {
		case 1:
			for _, want := range []string{"-original", "+reviewed", "Feature acceptance", "Keep one line", "historical"} {
				if !strings.Contains(body, want) {
					t.Errorf("review input missing %q: %s", want, body)
				}
			}
			for _, forbidden := range []string{"Implementation transcript marker 7338", "Tool outcome received.", `"name":"edit_file"`, `"name":"list_directory"`} {
				if strings.Contains(body, forbidden) {
					t.Errorf("unexpected review context %q", forbidden)
				}
			}
			complete(w, []obj{editCall("review-spoof", "work.txt", "unreviewed\n"), pathCall("review-list", "list_directory", ".")}, nil)
		case 2:
			results := toolResults(t, body)
			for _, id := range []string{"review-spoof", "review-list"} {
				result, _ := results[id].(obj)
				if e, _ := result["error"].(string); !strings.Contains(e, "read-only") || result["content"] != nil {
					t.Errorf("reviewer call %s was not refused: %v", id, result)
				}
			}
			answer(w, findings, nil)
		default:
			t.Error("unexpected review round")
		}
	}))
	defer reviewer.Close()
	out := expectExit(t, c.cmd(reviewer.URL, "review", "run", "--spec", "ticket.md", originalID), 0)
	var receipt session.ReviewReport
	if err := json.Unmarshal(out, &receipt); err != nil || !receipt.Advisory || receipt.Inputs.SourceSession != originalID || receipt.SessionID == originalID || receipt.Findings.SpecCompliance == receipt.Findings.CodeQuality {
		t.Fatalf("bad fresh review receipt: %s (%v)", out, err)
	}
	shown := expectExit(t, c.cmd("", "review", "show", receipt.SessionID), 0)
	if string(out) != string(shown) {
		t.Fatalf("review receipt changed: %s", shown)
	}
	c.content("work.txt", "reviewed\n")
}
