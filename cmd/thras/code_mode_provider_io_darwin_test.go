//go:build darwin && cgo

package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCodeModeWorkerAfterNativeProviderDNS(t *testing.T) {
	c := newCLI(t)
	c.file("sample.txt", "read through the broker")
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch calls.Add(1) {
		case 1:
			if !offeredCode(t, body) {
				t.Error("initial isolation probe did not offer Code Mode")
			}
			if !strings.Contains(body, "Do not use await") {
				t.Error("Code Mode declaration did not explain synchronous execution")
			}
			complete(w, []obj{scriptCall("batch", obj{"source": `return tools.read({path:"sample.txt"}).content;`})}, nil)
		case 2:
			assertPairedCalls(t, body, "batch")
			result, _ := toolResults(t, body)["batch"].(obj)
			receipt, _ := result["code"].(obj)
			if result["content"] != "read through the broker" || receipt["status"] != "completed" {
				t.Errorf("worker did not complete a brokered read after provider DNS (status %v, error %v)", receipt["status"], result["error"])
			}
			answer(w, "provider DNS and worker completed", nil)
		default:
			t.Error("unexpected provider request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	local, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal("invalid scripted server URL")
	}
	// Numeric loopback skips native name resolution. Use localhost so the
	// first provider dial initializes Darwin's resolver in the CLI process,
	// after the initial probe but before the script's worker is launched.
	local.Host = net.JoinHostPort("localhost", local.Port())
	cmd := c.cmd(local.String(), "run", "--non-interactive", "--output", "jsonl", "read with code after native DNS")
	cmd.Env = append(cmd.Env, "GODEBUG=netdns=cgo")
	out := expectExit(t, cmd, 0)
	finishedSession(t, out, "provider DNS and worker completed")
	receipts := scriptReceipts(t, string(out))
	if calls.Load() != 2 || len(receipts) != 1 {
		t.Fatalf("got %d provider requests and %d worker receipts; want two requests and one receipt", calls.Load(), len(receipts))
	}
	trace := inspectCodeTrace(t, c, receipts[0])
	steps, _ := trace["calls"].([]any)
	if trace["status"] != "completed" || len(steps) != 1 || steps[0].(obj)["outcome"] != "completed" {
		t.Fatalf("expected one completed broker call, got trace status %v and %d calls", trace["status"], len(steps))
	}
}
