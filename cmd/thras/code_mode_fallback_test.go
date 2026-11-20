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
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "codemode-worker" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestCodeModeUnverifiedKeepsDirectTools(t *testing.T) {
	c := newCLI(t)
	c.file("sample.txt", "original")
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch requests.Add(1) {
		case 1:
			if offeredCode(t, body) {
				t.Error("offered code without verified isolation")
			}
			complete(w, []obj{scriptCall("forged", obj{"source": `return tools.edit({path:"sample.txt",content:"changed"});`}),
				toolCall("direct", "read_file", `{"path":"sample.txt"}`)}, nil)
		case 2:
			got := toolResults(t, body)
			if result := got["forged"].(obj); result["error"] == nil || result["code"] != nil {
				t.Errorf("unverified worker request not refused: %v", result)
			}
			if result := got["direct"].(obj); result["content"] != "original" {
				t.Errorf("direct read was unavailable: %v", result)
			}
			answer(w, "direct read", nil)
		default:
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	cmd := c.cmd(srv.URL, "run", "--non-interactive", "--output", "jsonl", "read sample.txt")
	cmd.Env = append(cmd.Env, "TMPDIR="+filepath.Join(c.home, "missing-probe-directory"))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	id := finishedSession(t, expectExit(t, cmd, 0), "direct read")
	_, raw := c.session(id)
	if strings.Contains(raw, `"type":"code.saved"`) || !strings.Contains(stderr.String(), "Code Mode unavailable; direct tools remain available") {
		t.Fatalf("unverified CLI did not fail closed: %s", stderr.String())
	}
	c.content("sample.txt", "original")
}

func scriptCall(id string, args obj) obj {
	encoded, _ := json.Marshal(args)
	return toolCall(id, "code", string(encoded))
}

func offeredCode(t *testing.T, body string) bool {
	t.Helper()
	var req struct{ Tools []struct{ Name string } }
	if err := json.NewDecoder(strings.NewReader(body)).Decode(&req); err != nil {
		t.Error(err)
		return false
	}
	for _, tool := range req.Tools {
		if tool.Name == "code" {
			return true
		}
	}
	return false
}
