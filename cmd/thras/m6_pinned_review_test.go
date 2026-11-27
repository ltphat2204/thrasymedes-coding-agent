package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/infrastructure/session"
)

func TestM6FreshPinnedReviewReceivesEvidenceAndCannotWrite(t *testing.T) {
	c := newCLI(t)
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = c.workspace
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s, %v", args, out, err)
		}
		return string(out)
	}
	git("init", "-q")
	c.file("staged.txt", "unrelated staged work\n")
	git("add", "staged.txt")
	index := git("ls-files", "--stage")
	c.file("untracked.txt", "unrelated untracked work\n")
	c.file("work.txt", "user dirty baseline\noriginal\n")
	c.file("ticket.md", "Feature acceptance: replace original with reviewed.\n")
	c.file("AGENTS.md", "Keep one line in work.txt.\n")
	implementation := editServer(t, []obj{editCall("impl-edit", "work.txt", "user dirty baseline\nreviewed\n")}, func(results obj) {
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
	c.content("work.txt", "user dirty baseline\nreviewed\n")
	// Review the recorded agent patch, not these later user edits or the index.
	c.file("work.txt", "later live user edit\n")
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
			for _, forbidden := range []string{"Implementation transcript marker 7338", "Tool outcome received.", "user dirty baseline", "later live user edit", "unrelated staged work", "unrelated untracked work", `"name":"edit_file"`, `"name":"list_directory"`} {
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
	c.content("work.txt", "later live user edit\n")
	c.content("staged.txt", "unrelated staged work\n")
	c.content("untracked.txt", "unrelated untracked work\n")
	if got := git("ls-files", "--stage"); got != index {
		t.Fatalf("review changed index: %s != %s", got, index)
	}

	t.Run("fingerprint uses exact persisted input bytes", func(t *testing.T) {
		// A compatible saved journal can spell a JSON key with an escape.
		// The decoded evidence is unchanged; only the original bytes may define
		// its fingerprint. Exercise this through normal CLI read, not helpers.
		path := c.logPath(receipt.SessionID)
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var input json.RawMessage
		for _, line := range bytes.Split(original, []byte("\n")) {
			var envelope struct {
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			}
			if json.Unmarshal(line, &envelope) == nil && envelope.Type == "review.inputs" {
				input = envelope.Data
			}
		}
		if len(input) == 0 {
			t.Fatal("missing saved review inputs")
		}
		escaped := bytes.Replace(input, []byte(`"source_session"`), []byte(`"\u0073ource_session"`), 1)
		if bytes.Equal(input, escaped) {
			t.Fatal("fixture did not change serialized input bytes")
		}
		changed := bytes.Replace(original, input, escaped, 1)
		if err := os.WriteFile(path, changed, 0600); err != nil {
			t.Fatal(err)
		}
		expectExit(t, c.cmd("", "review", "show", receipt.SessionID), 1)
		fingerprint := fmt.Sprintf("sha256:%x", sha256.Sum256(escaped))
		changed = bytes.Replace(changed, []byte(receipt.Fingerprint), []byte(fingerprint), 1)
		if err := os.WriteFile(path, changed, 0600); err != nil {
			t.Fatal(err)
		}
		var report session.ReviewReport
		out := expectExit(t, c.cmd("", "review", "show", receipt.SessionID), 0)
		if err := json.Unmarshal(out, &report); err != nil || report.Fingerprint != fingerprint || !reflect.DeepEqual(report.Inputs, receipt.Inputs) {
			t.Fatalf("exact-byte receipt: %s, %v", out, err)
		}
	})
}
