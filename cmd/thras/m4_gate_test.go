package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	ts01Core   = "packages/core/src/index.ts"
	ts01Facade = "packages/facade/src/index.ts"
	ts01App    = "packages/app/src/index.ts"
	ts01Old    = "formatTotal"
	ts01New    = "formatMoney"
)

type ts01Position struct{ Line, Character int }
type ts01Item struct {
	Path       string
	Range      *struct{ Start, End ts01Position }
	Code, Text string
}

func ts01ToolContent(results obj, id string) (string, error) {
	result, _ := results[id].(obj)
	content, ok := result["content"].(string)
	if !ok || result["error"] != nil || result["truncated"] == true {
		return "", fmt.Errorf("%s did not return a complete successful result: %v", id, result)
	}
	return content, nil
}

func ts01Items(results obj, id string) ([]ts01Item, error) {
	content, err := ts01ToolContent(results, id)
	if err != nil {
		return nil, err
	}
	var result struct {
		Items     []ts01Item
		Truncated bool
	}
	if err := json.Unmarshal([]byte(content), &result); err != nil || result.Items == nil || result.Truncated {
		return nil, fmt.Errorf("%s did not return complete LSP items: %s (%v)", id, content, err)
	}
	return result.Items, nil
}

func ts01Call(id, tool string, args obj) obj {
	data, _ := json.Marshal(args)
	return toolCall(id, tool, string(data))
}

// TS-01 sources are ASCII/LF. Validating that assumption keeps the LSP UTF-16
// offsets identical to byte offsets without a second implementation of it.
func ts01Offset(source string, pos ts01Position) (int, bool) {
	for i := range len(source) {
		if source[i] > 127 || source[i] == '\r' {
			return 0, false
		}
	}
	lines := strings.Split(source, "\n")
	if pos.Line < 0 || pos.Line >= len(lines) || pos.Character < 0 || pos.Character > len(lines[pos.Line]) {
		return 0, false
	}
	offset := pos.Character
	for _, line := range lines[:pos.Line] {
		offset += len(line) + 1
	}
	return offset, true
}

func ts01Rename(items []ts01Item, sources map[string]string) (map[string]string, error) {
	type span struct{ start, end int }
	changes := map[string][]span{}
	aliases := 0
	for _, item := range items {
		source, ok := sources[item.Path]
		if !ok || item.Range == nil {
			return nil, fmt.Errorf("unexpected reference target: %+v", item)
		}
		start, startOK := ts01Offset(source, item.Range.Start)
		end, endOK := ts01Offset(source, item.Range.End)
		if !startOK || !endOK || start >= end {
			return nil, fmt.Errorf("invalid reference range: %s %+v", item.Path, item.Range)
		}
		switch source[start:end] {
		case ts01Old:
			changes[item.Path] = append(changes[item.Path], span{start, end})
		case "renderTotal":
			// TypeScript includes the alias declaration and its use when
			// following the exported symbol. Preserve the local name.
			if item.Path != ts01App {
				return nil, fmt.Errorf("alias resolved outside the app: %s", item.Path)
			}
			aliases++
		default:
			return nil, fmt.Errorf("unexpected reference text %q in %s", source[start:end], item.Path)
		}
	}
	if len(changes[ts01Core]) != 1 || len(changes[ts01Facade]) != 1 || len(changes[ts01App]) != 3 || aliases != 2 {
		return nil, fmt.Errorf("incomplete cross-package references: edits %v, alias refs %d", changes, aliases)
	}
	edits := map[string]string{}
	for path, spans := range changes {
		slices.SortFunc(spans, func(a, b span) int { return b.start - a.start })
		source := sources[path]
		previous := len(source)
		for _, s := range spans {
			if s.end > previous {
				return nil, fmt.Errorf("duplicate or overlapping reference ranges: %s", path)
			}
			source = source[:s.start] + ts01New + source[s.end:]
			previous = s.start
		}
		edits[path] = source
	}
	return edits, nil
}

func TestM4TS01IndependentGate(t *testing.T) {
	prefix := os.Getenv("THRAS_TS01_TOOLCHAIN")
	if prefix == "" {
		t.Skip("real TS-01 exit gate not run: set THRAS_TS01_TOOLCHAIN (see evals/ts-01/README.md)")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	caseDir, err := filepath.Abs("../../evals/ts-01")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	evaluate := func(args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, node, append(args, prefix)...)
		cmd.WaitDelay = 5 * time.Second
		cmd.Dir = caseDir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + tmp, "TMPDIR=" + tmp}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", args[0], err, out)
		}
		return out
	}
	var fixture struct {
		Workspace, Bin, StartingRevision, FixtureVersion string
		Versions                                         map[string]string
	}
	meta := evaluate("prepare.mjs")
	if err := json.Unmarshal(meta, &fixture); err != nil || fixture.Workspace == "" || fixture.Bin == "" ||
		fixture.FixtureVersion != "1" || fixture.StartingRevision != "3ce51fcb1b6d7e52c44703ea330e39a706338e54" {
		t.Fatalf("not the pinned TS-01 fixture: %s (%v)", meta, err)
	}
	// M6 permits the real language server only outside a Git-backed task.
	metadata := filepath.Join(fixture.Workspace, ".git")
	baseline := filepath.Join(tmp, "baseline.git")
	if err := os.Rename(metadata, baseline); err != nil {
		t.Fatal(err)
	}
	c := cliFixture{t: t, workspace: fixture.Workspace, home: t.TempDir()}
	paths := []string{ts01Core, ts01Facade, ts01App}
	ids := []string{"core", "facade", "app"}
	const finalReply = "Renamed the exported symbol without changing the local alias or audit label."
	var mu sync.Mutex
	var rounds int
	var edits map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		body := readRequest(t, r)
		rounds++
		var request struct{ Tools []struct{ Name string } }
		fail := func(err error) {
			t.Errorf("TS-01 provider round %d: %v", rounds, err)
			w.WriteHeader(http.StatusBadRequest)
		}
		if err := json.Unmarshal([]byte(body), &request); err != nil {
			fail(err)
			return
		}
		for _, name := range []string{"lsp_definition", "lsp_references", "lsp_diagnostics", "read_file", "edit_file"} {
			if !slices.ContainsFunc(request.Tools, func(tool struct{ Name string }) bool { return tool.Name == name }) {
				fail(fmt.Errorf("CLI did not advertise %s", name))
				return
			}
		}
		results := toolResults(t, body)
		switch rounds {
		case 1:
			// Definition starts at the app's aliased import, through its barrel.
			calls := []obj{ts01Call("definition", "lsp_definition", obj{"path": ts01App, "line": 1, "character": 10})}
			for i, path := range paths {
				calls = append(calls, ts01Call("read-"+ids[i], "read_file", obj{"path": path}))
			}
			complete(w, calls, nil)
		case 2:
			definition, err := ts01Items(results, "definition")
			if err != nil || len(definition) != 1 || definition[0].Path != ts01Core || definition[0].Range == nil {
				fail(fmt.Errorf("expected app-to-core definition: %v (%v)", definition, err))
				return
			}
			d := definition[0]
			source, err := ts01ToolContent(results, "read-core")
			start, startOK := ts01Offset(source, d.Range.Start)
			end, endOK := ts01Offset(source, d.Range.End)
			if err != nil || !startOK || !endOK || start >= end || source[start:end] != ts01Old {
				fail(fmt.Errorf("definition did not resolve to %s in %s (%v)", ts01Old, d.Path, err))
				return
			}
			t.Logf("definition: %s → %s %+v", ts01App, d.Path, d.Range)
			complete(w, []obj{ts01Call("references", "lsp_references", obj{
				"path": d.Path, "line": d.Range.Start.Line, "character": d.Range.Start.Character,
			})}, nil)
		case 3:
			references, err := ts01Items(results, "references")
			if err != nil {
				fail(err)
				return
			}
			sources := map[string]string{}
			for i, path := range paths {
				sources[path], err = ts01ToolContent(results, "read-"+ids[i])
				if err != nil {
					fail(err)
					return
				}
			}
			edits, err = ts01Rename(references, sources)
			if err != nil {
				fail(err)
				return
			}
			t.Logf("references: %d actual ranges; 5 exported-symbol occurrences edited across %d files, 2 local alias references retained", len(references), len(edits))
			complete(w, []obj{editCall("edit-core", ts01Core, edits[ts01Core])}, nil)
		case 4:
			if _, err := ts01ToolContent(results, "edit-core"); err != nil {
				fail(err)
				return
			}
			complete(w, []obj{ts01Call("diagnostics", "lsp_diagnostics", obj{"path": ts01Facade})}, nil)
		case 5:
			diagnostics, err := ts01Items(results, "diagnostics")
			if err != nil {
				fail(err)
				return
			}
			if !slices.ContainsFunc(diagnostics, func(item ts01Item) bool {
				return item.Path == ts01Facade && item.Code == "2305" && strings.Contains(item.Text, ts01Old)
			}) {
				fail(fmt.Errorf("expected current TS2305 on the not-yet-renamed barrel: %+v", diagnostics))
				return
			}
			for _, item := range diagnostics {
				t.Logf("diagnostic after declaration edit: %s %+v TS%s %s", item.Path, item.Range, item.Code, item.Text)
			}
			complete(w, []obj{editCall("edit-facade", ts01Facade, edits[ts01Facade]), editCall("edit-app", ts01App, edits[ts01App])}, nil)
		case 6:
			for _, id := range ids {
				if _, err := ts01ToolContent(results, "edit-"+id); err != nil {
					fail(err)
					return
				}
			}
			answer(w, finalReply, nil)
		default:
			fail(fmt.Errorf("unexpected request"))
		}
	}))
	defer server.Close()

	started := time.Now()
	cmd := c.cmd(server.URL, "run", "--enable-lsp", "--output", "jsonl", "Rename the exported TypeScript symbol formatTotal to formatMoney. Preserve the local alias and unrelated string.")
	cmd.Env = append(cmd.Env, "PATH="+fixture.Bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	terminal, review, wait := startTTYCommand(t, cmd)
	for _, path := range paths {
		if shown := review(); !strings.Contains(shown, `Edit "`+path+`"`) || !strings.Contains(shown, ts01New) {
			t.Fatalf("expected a rename review for %s, got %q", path, shown)
		}
		before, err := os.ReadFile(filepath.Join(caseDir, "baseline", path))
		if err != nil {
			t.Fatal(err)
		}
		c.content(path, string(before))
		if _, err := terminal.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
	}
	id := finishedSession(t, []byte(wait(0)), finalReply)
	mu.Lock()
	count := rounds
	mu.Unlock()
	if count != 6 {
		t.Fatalf("expected six scripted provider requests, got %d", count)
	}
	history, _ := c.session(id)
	var editEvents []obj
	for _, e := range history {
		d := e["data"].(obj)
		kind := e["type"].(string)
		callID, _ := d["call_id"].(string)
		if strings.HasPrefix(kind, "approval.") || kind == "tool.started" && d["name"] == "edit_file" ||
			kind == "tool.completed" && strings.HasPrefix(callID, "edit-") {
			editEvents = append(editEvents, e)
		}
	}
	if !slices.Equal(eventTypes(editEvents), slices.Repeat([]string{"approval.requested", "approval.decided", "tool.started", "tool.completed"}, len(ids))) {
		t.Fatalf("expected an individual approval and completed edit for each path: %v", editEvents)
	}
	for i, id := range ids {
		chain := editEvents[4*i : 4*i+4]
		for j := 1; j < len(chain); j++ {
			if chain[j]["parent"] != chain[j-1]["id"] {
				t.Fatalf("edit records are not correlated: %v", chain)
			}
		}
		if chain[1]["data"].(obj)["decision"] != "approved" || chain[2]["data"].(obj)["id"] != "edit-"+id ||
			chain[3]["data"].(obj)["call_id"] != "edit-"+id {
			t.Fatalf("expected a recorded approval and completion for edit-%s: %v", id, chain)
		}
	}
	// Restore the pinned metadata for the independent verifier's scope checks.
	if err := os.Rename(baseline, metadata); err != nil {
		t.Fatal(err)
	}
	verified := evaluate("verify.mjs", c.workspace)
	if !strings.Contains(string(verified), "TS-01 verifier: PASS") {
		t.Fatalf("expected the independent verifier to pass: %s", verified)
	}
	t.Logf("%s", verified)
	t.Logf("TS-01 v%s %s (%v): %d scripted requests; %d individually approved edit successes; CLI + verifier %s (fixture setup excluded)",
		fixture.FixtureVersion, fixture.StartingRevision, fixture.Versions, count, len(ids), time.Since(started).Round(time.Millisecond))
}
