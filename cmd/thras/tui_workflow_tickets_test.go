//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/session"
)

func TestTUIWorkflowRunShowsTicketsAndCommitsOnlySelectedGate(t *testing.T) {
	c := newCommitFixture(t, true)
	c.file("workflow.json", `{"standards":["AGENTS.md"],"tickets":[{"id":"first","spec":"spec.md","acceptance":["updated"]},{"id":"second","depends_on":["first"],"spec":"spec.md","acceptance":["later"]}]}`)
	var rounds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		switch rounds.Add(1) {
		case 1:
			complete(w, []obj{editCall("write", "work.txt", "new\n")}, nil)
		case 2:
			answer(w, "ticket implementation completed", nil)
		case 3:
			answer(w, `{"spec_compliance":"met","code_quality":"no issues"}`, nil)
		default:
			t.Error("unexpected workflow inference")
			http.Error(w, "unexpected", 500)
		}
	}))
	t.Cleanup(server.Close)
	terminal, show, wait := startTTYCommand(t, c.cmd(server.URL, "workflow", "run", "workflow.json"))
	show()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	run, qa := workflowGate(t, c.cliFixture, []byte(wait(3)))
	var action app.TicketQAAction
	if err := json.Unmarshal(qa.Action, &action); err != nil {
		t.Fatal(err)
	}
	gate, _ := c.propose(3, action.Implementation, action.Review)
	head := c.git("rev-parse", "HEAD")
	indexPath := filepath.Join(c.workspace, ".git", "index")
	index := worktreeContents(t, indexPath)
	_, runBefore := c.session(run)
	_, sourceBefore := c.session(action.Implementation)
	offline, calls := workflowOfflineServer(t)
	p := startTUI(t, c.cliFixture, offline.URL)
	p.keys("/workflow " + run + "\r")
	p.see("Workflow")
	p.seeFlow("first: active")
	p.seeFlow("second: waiting")
	p.seeFlow(qa.ID)
	p.keys("y\r")
	if c.git("rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, indexPath), index) {
		t.Fatal("ticket inspection mutated Git")
	}
	if _, after := c.session(run); after != runBefore {
		t.Fatal("ticket inspection advanced workflow")
	}
	if _, after := c.session(action.Implementation); after != sourceBefore {
		t.Fatal("ticket inspection recorded commit consent")
	}
	p.keys("r")
	p.see("Read full review")
	p.keys("\x1b[F")
	p.see("REVIEW commit")
	p.keys("y")
	p.see("Commit gate resolved")
	p.see(string(session.GateFinished))
	p.keys("\x04")
	p.restored(0)
	if calls.Load() != 0 || rounds.Load() != 3 {
		t.Fatal("view/commit dispatched workflow work")
	}
	if _, after := c.session(run); after != runBefore {
		t.Fatal("commit advanced QA or dependent ticket")
	}
	committed, _ := c.runGate(0, "status", action.Implementation)
	if committed.ID != gate.ID || committed.Status != session.GateFinished || c.git("rev-parse", "HEAD^") != head || c.git("diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD") != "work.txt" {
		t.Fatal("wrong selected gate publication")
	}
	shown := expectExit(t, c.cmd("", "gate", "show", qa.ID), 0)
	var stillQA session.Gate
	if json.Unmarshal(shown, &stillQA) != nil || stillQA.Status != session.GatePending {
		t.Fatal("commit granted cross-action QA consent")
	}
}
