//go:build darwin && cgo

package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRetrieveRetainedCodeTraceWithoutSourceOrArguments(t *testing.T) {
	c := newCLI(t)
	c.file("private-call-path.txt", "historical nested result")
	const source = `/* private saved source */
return tools.read({path:"private-call-path.txt"}).error || "script completed";`
	args, _ := json.Marshal(obj{"source": source, "script_id": ""})
	first := toolServer(t, "code", []obj{toolCall("batch", "code", string(args))}, func(results obj) {
		if results["batch"].(obj)["content"] != "script completed" {
			t.Error("original script did not complete")
		}
	})
	out := expectExit(t, c.cmd(first.URL, "run", "--output", "jsonl", "Run original script"), 0)
	id := finishedSession(t, out, "Tool outcome received.")
	receipt := scriptReceipts(t, string(out))[0]
	traceID, scriptID := receipt["trace_id"].(string), receipt["script_id"].(string)
	c.file("private-call-path.txt", "replacement")
	second := toolServer(t, "read_evidence", []obj{evidenceCall("trace", traceID, 0), evidenceCall("source", scriptID, 0)}, func(results obj) {
		if source := results["source"].(obj); source["error"] == nil || source["content"] != nil {
			t.Errorf("saved source was addressable: %v", source)
		}
		page := results["trace"].(obj)
		meta, _ := page["evidence"].(obj)
		fragment, _ := page["content"].(string)
		if meta["reference"] != traceID || meta["kind"] != "trace" || meta["next_offset"] != nil ||
			!strings.Contains(fragment, `"outcome":"completed"`) || !strings.Contains(fragment, "historical nested result") {
			t.Errorf("lookup did not return the recorded trace: %v", page)
		}
		for _, forbidden := range []string{"private-call-path.txt", "private saved source", `"approval"`, `"arguments"`} {
			if strings.Contains(fragment, forbidden) {
				t.Errorf("lookup exposed private trace fields: %s", fragment)
			}
		}
	})
	resume := c.cmd(second.URL, "resume", "--output", "jsonl", id)
	resume.Stdin = strings.NewReader("Read the original trace\n")
	out = expectExit(t, resume, 0)
	if strings.Contains(string(out), `"type":"code.run"`) || strings.Contains(string(out), `"type":"tool.started"`) {
		t.Fatalf("lookup started another tool action: %s", out)
	}
	trace := inspectCodeTrace(t, c, receipt)
	if trace["source"] != source {
		t.Fatal("local trace inspection no longer preserves original source")
	}
}
