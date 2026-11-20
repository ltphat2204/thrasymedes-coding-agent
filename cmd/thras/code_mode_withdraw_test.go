//go:build darwin && cgo

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCodeModeWithdrawsAfterWorkerVerificationFails(t *testing.T) {
	c := newCLI(t)
	c.file("sample.txt", "original")
	probeDir := t.TempDir()
	const source = `return tools.read({path:"sample.txt"}).content;`
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		round := requests.Add(1)
		if offeredCode(t, body) != (round == 1 || round >= 5) {
			t.Errorf("unexpected Code Mode availability on request %d", round)
		}
		switch round {
		case 1:
			if err := os.Remove(probeDir); err != nil {
				t.Error(err)
			}
			complete(w, []obj{scriptCall("probe-fails", obj{"source": source})}, nil)
		case 2:
			if result := toolResults(t, body)["probe-fails"].(obj); !strings.Contains(result["error"].(string), "isolation probe fixture") {
				t.Errorf("wrong verification failure: %v", result)
			}
			// A retry would now succeed, so this probes dispatch, not just the tool list.
			if err := os.Mkdir(probeDir, 0700); err != nil {
				t.Error(err)
			}
			complete(w, []obj{scriptCall("forged", obj{"source": source}), toolCall("direct", "read_file", `{"path":"sample.txt"}`)}, nil)
		case 3:
			results := toolResults(t, body)
			if result := results["forged"].(obj); result["error"] == nil || result["code"] != nil {
				t.Errorf("unsolicited script was not refused: %v", result)
			}
			if result := results["direct"].(obj); result["content"] != "original" {
				t.Errorf("direct tool no longer works: %v", result)
			}
			answer(w, "direct read", nil)
		case 4:
			answer(w, "another turn", nil)
		case 5:
			complete(w, []obj{scriptCall("fresh", obj{"source": source})}, nil)
		case 6:
			if result := toolResults(t, body)["fresh"].(obj); result["content"] != "original" || result["error"] != nil {
				t.Errorf("fresh invocation did not recover: %v", result)
			}
			answer(w, "verified again", nil)
		default:
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	chat := c.cmd(server.URL, "chat", "--output", "jsonl", "--non-interactive")
	chat.Env = append(chat.Env, "TMPDIR="+probeDir)
	chat.Stdin = strings.NewReader("try Code Mode\nfollow up\n")
	var stderr strings.Builder
	chat.Stderr = &stderr
	out := expectExit(t, chat, 0)
	id := finishedSession(t, out, "direct read", "another turn")
	if !strings.Contains(stderr.String(), "Code Mode unavailable; direct tools remain available") {
		t.Errorf("CLI did not explain withdrawal: %s", stderr.String())
	}
	receipts := scriptReceipts(t, string(out))
	if len(receipts) != 1 {
		t.Fatalf("expected only the original worker attempt, got %d", len(receipts))
	}
	trace := inspectCodeTrace(t, c, receipts[0])
	if trace["status"] != "unavailable" || len(trace["calls"].([]any)) != 0 || trace["source"] != source {
		t.Fatalf("unexpected failed launch trace: %v", trace)
	}
	resume := c.cmd(server.URL, "resume", "--output", "jsonl", "--non-interactive", id)
	resume.Env = append(resume.Env, "TMPDIR="+probeDir)
	resume.Stdin = strings.NewReader("start a fresh invocation\n")
	finishedSession(t, expectExit(t, resume, 0), "verified again")
}
