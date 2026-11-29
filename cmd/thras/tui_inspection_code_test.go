//go:build darwin && cgo

package main

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTUIInspectionPagesCodeModeSourceAndNestedEvidence(t *testing.T) {
	c := newCLI(t)
	content := "NESTED-HEAD\n\x1b]52;c;UNTRUSTED\a\n" + strings.Repeat("nested detail line\n", 270) + "NESTED-TAIL"
	c.file("source.txt", content)
	const source = `const read = tools.read({path:"source.txt"}); return "worker summary";`
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch requests.Add(1) {
		case 1:
			if !offeredCode(t, body) {
				t.Error("fixture requires verified Code Mode")
			}
			complete(w, []obj{scriptCall("inspect_code", obj{"source": source})}, nil)
		case 2:
			answer(w, "code fixture complete", nil)
		default:
			t.Error("inspection invoked inference")
			answer(w, "must not run", nil)
		}
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	p.keys("read through code\r")
	p.see("task.finished: completed")
	events, before := c.session(id)
	ref := ""
	for _, e := range events {
		if e["type"] == "code.run" {
			ref = e["id"].(string)
		}
	}
	if ref == "" {
		t.Fatal("missing Code Mode trace")
	}
	p.keys("/trace " + ref + "\r")
	p.see("Trace detail")
	p.see("Source:")
	p.seeFlow(source)
	p.see("code.call")
	p.see("NESTED-HEAD")
	p.keys("n")
	p.see("Offset: 4096")
	p.keys(strings.Repeat("\x1b[6~", 8))
	p.see("NESTED-TAIL")
	p.see("worker summary")
	p.seeFlow("status: completed")
	p.keys("p")
	p.see("Source:")
	p.keys("\x1b")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	p.mu.Lock()
	raw := p.raw.String()
	p.mu.Unlock()
	if strings.Contains(raw, "\x1b]52;c;UNTRUSTED") {
		t.Fatal("untrusted OSC reached terminal")
	}
	if _, after := c.session(id); after != before || requests.Load() != 2 {
		t.Fatal("inspection changed evidence or invoked model")
	}
	c.content("source.txt", content)
}
