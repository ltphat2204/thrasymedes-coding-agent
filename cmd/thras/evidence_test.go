package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func evidenceCall(id, ref string, offset int) obj {
	args, _ := json.Marshal(obj{"reference": ref, "offset": offset})
	return toolCall(id, "read_evidence", string(args))
}

func TestResumePagesRetainedResultWithoutRepeatingRead(t *testing.T) {
	c := newCLI(t)
	// Heavy JSON escaping exercises the encoded, not source-byte, page limit.
	original := strings.Repeat("<\n\"é", 360) + "END OF RETAINED OUTPUT" + strings.Repeat("z", 7000)
	c.file("file.txt", original)
	first := toolServer(t, "read_file", []obj{toolCall("original", "read_file", `{"path":"file.txt"}`)}, func(results obj) {
		result := results["original"].(obj)
		if result["content"] != original[:8192] || result["truncated"] != true {
			t.Error("original capture did not stop at 8192 bytes")
		}
	})
	out := expectExit(t, c.cmd(first.URL, "run", "--output", "jsonl", "Read the file"), 0)
	id := finishedSession(t, out, "Tool outcome received.")
	events, _ := c.session(id)
	var ref, start, model string
	for _, e := range events {
		switch e["type"] {
		case "tool.completed":
			ref = e["id"].(string)
		case "tool.started":
			start = e["id"].(string)
		case "model.response":
			model = e["id"].(string)
		}
	}
	if ref == "" || start == "" || model == "" {
		t.Fatalf("missing journal references: result=%q start=%q model=%q", ref, start, model)
	}
	c.file("file.txt", "replacement; must not be read")
	foreignRun := toolServer(t, "read_file", []obj{toolCall("other", "read_file", `{"path":"file.txt"}`)}, func(obj) {})
	foreignID := finishedSession(t, expectExit(t, c.cmd(foreignRun.URL, "run", "--output", "jsonl", "Read in another session"), 0), "Tool outcome received.")
	foreignEvents, _ := c.session(foreignID)
	var foreignRef string
	for _, e := range foreignEvents {
		if e["type"] == "tool.completed" {
			foreignRef = e["id"].(string)
		}
	}
	if foreignRef == "" || foreignID == id {
		t.Fatal("expected a completed result in a different session")
	}
	var document strings.Builder
	offset, page, done := 0, 0, false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if !strings.Contains(body, `"name":"read_evidence"`) {
			t.Error("historical evidence tool not advertised")
		}
		results := toolResults(t, body)
		if page == 0 {
			complete(w, []obj{evidenceCall("page-0", ref, 0), evidenceCall("foreign", foreignRef, 0),
				evidenceCall("start", start, 0), evidenceCall("opaque", model, 0), evidenceCall("bad-offset", ref, -1)}, nil)
			page++
			return
		}
		for _, invalid := range []string{"foreign", "start", "opaque", "bad-offset"} {
			if result, ok := results[invalid].(obj); !ok || result["error"] == nil || result["content"] != nil {
				t.Errorf("%s unexpectedly disclosed evidence: %v", invalid, result)
			}
		}
		result, ok := results[fmt.Sprintf("page-%d", page-1)].(obj)
		fragment, textOK := result["content"].(string)
		meta, metaOK := result["evidence"].(obj)
		encoded, _ := json.Marshal(result)
		if !ok || !textOK || fragment == "" || !metaOK || len(encoded) > 4096 || meta["reference"] != ref ||
			meta["kind"] != "tool_result" || meta["offset"] != float64(offset) {
			t.Errorf("invalid page %d (encoded bytes %d, metadata %v, error %v)", page, len(encoded), meta, result["error"])
			answer(w, "Lookup failed", nil)
			return
		}
		document.WriteString(fragment)
		if meta["next_offset"] == nil {
			done = true
			answer(w, "Evidence retrieved", nil)
			return
		}
		next, _ := meta["next_offset"].(float64)
		if next != float64(offset+len(fragment)) || page > 20 {
			t.Error("continuation did not advance correctly")
			answer(w, "Lookup failed", nil)
			return
		}
		offset = int(next)
		complete(w, []obj{evidenceCall(fmt.Sprintf("page-%d", page), ref, offset)}, nil)
		page++
	}))
	defer server.Close()
	resume := c.cmd(server.URL, "resume", "--output", "jsonl", id)
	resume.Stdin = strings.NewReader("Recover the original evidence by reference\n")
	resumed := expectExit(t, resume, 0)
	server.Close()
	if strings.Contains(string(resumed), `"type":"tool.started"`) || strings.Contains(string(resumed), `"type":"approval.requested"`) {
		t.Fatalf("lookup unexpectedly started an action or requested approval: %s", resumed)
	}
	var recovered obj
	if !done || page < 2 || json.Unmarshal([]byte(document.String()), &recovered) != nil || recovered["content"] != original[:8192] || recovered["truncated"] != true {
		t.Fatalf("pagination did not recover exactly the original captured result (pages=%d, bytes=%d)", page, document.Len())
	}
	c.content("file.txt", "replacement; must not be read")
}

func TestRetrieveCheckAndEditEvidenceWithoutAnotherEffect(t *testing.T) {
	c := newCLI(t)
	c.file("file.txt", "original")
	argv := projectCheckArgv("pass", "original process effect")
	first := toolServer(t, "run_project_check", []obj{editCall("edit", "file.txt", "approved edit"), requestCheck("check")}, func(results obj) {
		if results["check"].(obj)["check"].(obj)["status"] != "passed" {
			t.Error("original check did not pass")
		}
	})
	terminal, review, wait := startTTYCommand(t, configuredCheck(c.cmd(first.URL, "run", "--output", "jsonl", "Edit and check"), argv...))
	for range 2 {
		review()
		if _, err := terminal.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
	}
	id := finishedSession(t, []byte(wait(0)), "Tool outcome received.")
	c.content("check.marker", "original process effect")
	c.content("file.txt", "approved edit")
	c.file("check.marker", "manual marker")
	c.file("file.txt", "manual edit")
	var editRef, runID, approvalRef string
	events, _ := c.session(id)
	for _, e := range events {
		switch e["type"] {
		case "tool.completed":
			data := e["data"].(obj)
			switch data["call_id"] {
			case "edit":
				editRef = e["id"].(string)
			case "check":
				runID = data["result"].(obj)["check"].(obj)["run_id"].(string)
			}
		case "approval.requested":
			approvalRef = e["id"].(string)
		}
	}
	if editRef == "" || runID == "" || approvalRef == "" {
		t.Fatal("expected durable edit, check and approval references")
	}
	second := toolServer(t, "read_evidence", []obj{evidenceCall("edit-evidence", editRef, 0), evidenceCall("check-evidence", runID, 0),
		evidenceCall("approval-evidence", approvalRef, 0)}, func(results obj) {
		if result := results["edit-evidence"].(obj); result["error"] != nil || !strings.Contains(fmt.Sprint(result["content"]), "approved edit applied") {
			t.Errorf("missing recorded edit result: %v", result)
		}
		if result := results["check-evidence"].(obj); result["error"] != nil || !strings.Contains(fmt.Sprint(result["content"]), "check stderr") ||
			!strings.Contains(fmt.Sprint(result["content"]), `"status":"passed"`) {
			t.Errorf("missing recorded check result: %v", result)
		}
		if result := results["approval-evidence"].(obj); result["error"] == nil || result["content"] != nil {
			t.Errorf("approval evidence was disclosed: %v", result)
		}
	})
	resume := configuredCheck(c.cmd(second.URL, "resume", "--non-interactive", "--output", "jsonl", id), argv...)
	resume.Stdin = strings.NewReader("Recover the recorded edit and check\n")
	out := expectExit(t, resume, 0)
	if strings.Contains(string(out), `"type":"tool.started"`) || strings.Contains(string(out), `"type":"approval.requested"`) {
		t.Fatalf("lookups unexpectedly started an action or requested an approval: %s", out)
	}
	c.content("check.marker", "manual marker")
	c.content("file.txt", "manual edit")
}
