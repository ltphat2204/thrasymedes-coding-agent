//go:build darwin || linux

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTUIInspectionPagesToolDetailByReferenceWithoutNewWork(t *testing.T) {
	c := newCLI(t)
	content := "TRACE-HEAD\n" + strings.Repeat("bounded detail line\n", 290) + "TRACE-TAIL"
	c.file("source.txt", content)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		switch requests.Add(1) {
		case 1:
			complete(w, []obj{toolCall("read_trace", "read_file", `{"path":"source.txt"}`)}, nil)
		case 2:
			answer(w, "trace fixture complete", obj{"usage": obj{"input_tokens": 11, "output_tokens": 7, "total_tokens": 18}})
		default:
			t.Error("inspection reached model")
			answer(w, "must not run", nil)
		}
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	p.keys("read source\r")
	p.see("task.finished: completed")
	events, before := c.session(id)
	reference := ""
	for _, e := range events {
		if e["type"] == "tool.started" {
			reference = e["id"].(string)
		}
	}
	if reference == "" {
		t.Fatal("missing durable tool start")
	}
	p.keys("/context\r")
	p.see("Context inspection")
	p.see("Estimated input:")
	p.seeFlow("latest recorded response only: input 11 · output 7 · total 18")
	p.keys("\x1b")
	p.see("task.finished: completed")
	p.keys("/trace\r")
	p.see("Tool traces")
	p.see(reference)
	p.keys("\x1b")
	p.see("task.finished: completed")
	p.keys(fmt.Sprintf("/trace %s\r", reference))
	p.see("Trace detail")
	p.see("TRACE-HEAD")
	p.see("n next page")
	p.keys("n")
	p.see("Offset: 4096")
	p.keys(strings.Repeat("\x1b[6~", 8))
	p.see("TRACE-TAIL")
	p.keys("p")
	p.see("TRACE-HEAD")
	p.keys("\x1b")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	if _, after := c.session(id); before != after || requests.Load() != 2 {
		t.Fatal("inspection changed journal or dispatched inference")
	}
	c.content("source.txt", content)
}

func TestTUIInspectionShowsRecordedChildIdentityWithoutResuming(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		requests.Add(1)
		if strings.Contains(body, "parent inspection marker") {
			if strings.Contains(body, "child complete") {
				answer(w, "parent complete", nil)
			} else {
				complete(w, []obj{toolCall("delegate_fixture", "delegate", `{"explorers":[{"assignment":"child inspection fixture"}]}`)}, nil)
			}
		} else {
			answer(w, "child complete", nil)
		}
	}))
	t.Cleanup(server.Close)
	id := finishedSession(t, expectExit(t, c.cmd(server.URL, "run", "--workflow", "direct", "--delegate", "--output", "jsonl", "parent inspection marker"), 0), "parent complete")
	events, before := c.session(id)
	child := ""
	for _, e := range events {
		if e["type"] == "delegation.admitted" {
			child = e["data"].(string)
		}
	}
	if child == "" {
		t.Fatal("no admitted child")
	}
	p := startTUI(t, c, "", resumeTUIArgs(id))
	p.keys("/agents\r")
	p.see("Child sessions")
	p.see(child)
	p.see("recorded completed")
	p.seeFlow("no active controller observed")
	p.keys("\x1b")
	p.see("waiting for a fresh instruction")
	p.keys("\x04")
	p.restored(0)
	if _, after := c.session(id); after != before || requests.Load() != 3 {
		t.Fatal("inspection resumed child or changed parent")
	}
}

func TestTUIInspectionEmptyViewsAreLocalReadOnlyAndEscape(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		t.Error("inspection submitted inference")
		answer(w, "must not run", nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, before := c.session(id)
	p.keys("/context\r")
	p.see("Context inspection")
	p.see("not provider usage")
	p.see("Provider usage: unknown")
	p.see("Active skill: none explicitly selected")
	p.see("MCP resources: unknown")
	p.keys("\x1b")
	p.see("Ctrl-D exit")
	p.keys("/trace\r")
	p.see("Tool traces")
	p.see("No recorded tool traces")
	p.keys("\x1b")
	p.see("Ctrl-D exit")
	p.keys("/agents\r")
	p.see("Child sessions")
	p.see("No admitted child sessions")
	p.keys("\x1b")
	p.see("Ctrl-D exit")
	assertResumeRefused(t, c.cmd("", "resume", id), "lock session log")
	p.keys("\x04")
	p.restored(0)
	if _, after := c.session(id); before != after || requests.Load() != 0 {
		t.Fatal("inspection changed history or dispatched model")
	}
}
