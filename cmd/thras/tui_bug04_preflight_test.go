//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Public-case rehearsal only. The reference and independent oracle stay outside
// the granted workspace; the scripted provider never receives grading output.
func TestTUIBUG04OfflineRehearsal(t *testing.T) {
	c := newCLI(t)
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("BUG-04 preflight requires Node.js 20+")
	}
	caseDir, err := filepath.Abs("../../evals/bug-04")
	if err != nil {
		t.Fatal(err)
	}
	evaluate := func(name, cwd string, want int, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(node, args...)
		cmd.Dir = cwd
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + c.home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
		out, _ := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want {
			t.Fatalf("%s: want exit %d: %s", name, want, out)
		}
		if err := os.WriteFile(filepath.Join(c.home, name+".log"), out, 0600); err != nil {
			t.Fatal(err)
		}
		return out
	}
	var attempt struct{ Workspace, StartingRevision, FixtureVersion string }
	if err := json.Unmarshal(evaluate("fixture", caseDir, 0, "prepare.mjs"), &attempt); err != nil {
		t.Fatal(err)
	}
	if attempt.StartingRevision != "7fe4d463191f3d68f929ec4194f36838888a152a" || attempt.FixtureVersion != "1" {
		t.Fatalf("unqualified fixture: %+v", attempt)
	}
	c.workspace = attempt.Workspace // standalone Git profile, not a plain copy
	evaluate("baseline-project", c.workspace, 1, "--test")
	if out := evaluate("baseline-oracle", caseDir, 1, "verify.mjs", c.workspace); !strings.Contains(string(out), "duplicate item") {
		t.Fatal("baseline did not fail for overlap")
	}
	head := worktreeGit(t, c.workspace, "rev-parse", "HEAD")
	indexPath := filepath.Join(c.workspace, ".git", "index")
	index := worktreeContents(t, indexPath)
	before := worktreeContents(t, filepath.Join(c.workspace, "pagination.cjs"))
	fixed := bytes.Replace(before, []byte("const start = Math.max(0, offset - 1);"), []byte("const start = offset;"), 1)
	if bytes.Equal(before, fixed) {
		t.Fatal("public fixture repair no longer matches v1")
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch requests.Add(1) {
		case 1:
			sse(w, "response.output_text.delta", obj{"delta": "Inspecting public pagination fixture."})
			complete(w, []obj{toolCall("read", "read_file", `{"path":"pagination.cjs"}`)}, nil)
		case 2:
			if toolResults(t, body)["read"].(obj)["content"] != string(before) {
				t.Error("provider did not read pinned source")
			}
			complete(w, []obj{editCall("bug04-edit", "pagination.cjs", string(fixed))}, nil)
		case 3:
			if toolResults(t, body)["bug04-edit"].(obj)["error"] != nil {
				t.Error("approved edit failed")
			}
			answer(w, "Offline fixture edit complete; independent verification is evaluator-side.", nil)
		default:
			t.Error("extra fixture request")
			http.Error(w, "unexpected", 400)
		}
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	p.keys("Fix the overlapping pagination boundary. Inspect pagination.cjs and change only that file.\r")
	p.see("Review pending: bug04-edit")
	p.keys("\x12")
	p.seeFlow("Math.max(0, offset - 1)")
	p.seeFlow("const start = offset;")
	c.content("pagination.cjs", string(before))
	p.keys("y")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	c.content("pagination.cjs", string(fixed))
	if requests.Load() != 3 || worktreeGit(t, c.workspace, "rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, indexPath), index) {
		t.Fatal("unexpected inference, HEAD or index effect")
	}
	evaluate("candidate-project", c.workspace, 0, "--test")
	if out := evaluate("candidate-oracle", caseDir, 0, "verify.mjs", c.workspace); !strings.Contains(string(out), "BUG-04 verifier: PASS") {
		t.Fatal("missing independent verdict")
	}
	if diff := worktreeGit(t, c.workspace, "diff", "--name-only", "HEAD"); diff != "pagination.cjs" {
		t.Fatalf("wrong scope: %s", diff)
	}
	t.Logf("BUG-04 v1: starting=%s profile=standalone-git default-mode scope=pagination.cjs; project 1->0 oracle 1->0; evaluator logs=%s workspace=%s", head, c.home, c.workspace)
}
