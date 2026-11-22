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
	"reflect"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func pathCall(id, tool, path string) obj {
	args, _ := json.Marshal(map[string]string{"path": path})
	return toolCall(id, tool, string(args))
}

func TestListDirectoryConfinementAndBounds(t *testing.T) {
	c := newCLI(t)
	c.file("src/useful.txt", "contents must not be listed")
	c.file("src/sub/deeper.txt", "not an immediate child")
	c.file("src/.hidden/secret.txt", "hidden")
	c.file("src/.git/HEAD", "Git metadata")
	c.file("src/GIT~1/hidden.txt", "metadata alias")
	c.file("src/bare/HEAD", "ref: refs/heads/main")
	c.file("src/bare/objects/keep", "")
	c.file("src/bare/refs/keep", "")
	c.file("src/unsafe\nname.txt", "unsafe name")
	c.file("src/bad�name.txt", "not a usable tool argument")
	c.file("src/"+testKey+".txt", "credential in name")
	c.file(testKey+"/visible.txt", "credential in parent name")
	if err := os.Symlink(t.TempDir(), filepath.Join(c.workspace, "src/link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(c.workspace, "src/useful.txt"), filepath.Join(c.workspace, "src/hard")); err != nil {
		t.Fatal(err)
	}
	c.file("src/ordinary.txt", "private contents")
	if err := syscall.Mkfifo(filepath.Join(c.workspace, "src/pipe"), 0600); err != nil {
		t.Fatal(err)
	}
	for i := range 256 {
		c.file(fmt.Sprintf("exact/.%03d", i), "")
		c.file(fmt.Sprintf("overflow/.%03d", i), "")
	}
	c.file("overflow/.256", "")
	for i := range 64 {
		c.file(fmt.Sprintf("long/%03d%s.txt", i, strings.Repeat("<", 200)), "")
	}
	calls := []obj{
		pathCall("root", "list_directory", "."),
		pathCall("src", "list_directory", "src"),
		pathCall("exact", "list_directory", "exact"),
		pathCall("overflow", "list_directory", "overflow"),
		pathCall("bytes", "list_directory", "long"),
		pathCall("absolute", "list_directory", c.workspace),
		pathCall("parent", "list_directory", "src/../src"),
		pathCall("hidden", "list_directory", "src/.hidden"),
		pathCall("git", "list_directory", "src/.git"),
		pathCall("alias", "list_directory", "src/GIT~1"),
		pathCall("link", "list_directory", "src/link"),
		pathCall("bare", "list_directory", "src/bare"),
	}
	var rounds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch rounds.Add(1) {
		case 1:
			complete(w, calls[:6], nil)
		case 2:
			results := toolResults(t, body)
			for _, tc := range []struct {
				id        string
				want      map[string]string
				truncated bool
			}{
				{"root", map[string]string{"src": "directory", "exact": "directory", "overflow": "directory", "long": "directory"}, false},
				{"src", map[string]string{"src/sub": "directory", "src/ordinary.txt": "file"}, false},
				{"exact", map[string]string{}, false},
				{"overflow", map[string]string{}, true},
				{"bytes", nil, true},
			} {
				result, _ := results[tc.id].(obj)
				content, _ := result["content"].(string)
				var entries []struct{ Path, Kind string }
				if err := json.Unmarshal([]byte(content), &entries); err != nil || result["error"] != nil || (result["truncated"] == true) != tc.truncated {
					t.Errorf("%s: result=%v decode=%v", tc.id, result, err)
					continue
				}
				got := map[string]string{}
				for _, entry := range entries {
					got[entry.Path] = entry.Kind
				}
				if tc.want != nil && !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s: listed %v, want %v", tc.id, got, tc.want)
				}
				if tc.id == "bytes" && (len(entries) == 0 || len(entries) >= 64 || codeProviderResultBytes(t, body, tc.id) > 8192) {
					t.Errorf("serialized listing exceeded its bound or was not a usable partial list")
				}
			}
			complete(w, calls[6:], nil)
		case 3:
			results := toolResults(t, body)
			for _, id := range []string{"absolute", "parent", "hidden", "git", "alias", "link", "bare"} {
				result, _ := results[id].(obj)
				if result["error"] == nil || result["content"] != nil {
					t.Errorf("%s: unsafe listing was not denied: %v", id, result)
				}
			}
			answer(w, "Listings checked.", nil)
		default:
			t.Error("unexpected round")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	out := expectExit(t, c.cmd(server.URL, "run", "--workflow", "direct", "--non-interactive", "--output", "jsonl", "Inspect directory listings."), 0)
	id := finishedSession(t, out, "Listings checked.")
	_, journal := c.session(id)
	if strings.Contains(journal, `"type":"approval.requested"`) || strings.Contains(journal, testKey) {
		t.Fatal("listing prompted for approval or disclosed credentials")
	}
}

func TestBUG04MissingPathDiscovery(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("BUG-04 acceptance test requires Node.js 20+")
	}
	for _, tc := range []struct{ profile, choice string }{{"git", "yes"}, {"plain", "no"}} {
		t.Run(tc.profile+"/"+tc.choice, func(t *testing.T) {
			tmp := t.TempDir()
			eval := func(args ...string) ([]byte, error) {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, node, args...)
				cmd.Dir = "../../evals/bug-04"
				cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + tmp}
				return cmd.CombinedOutput()
			}
			prepared, err := eval("prepare.mjs")
			var fixture struct{ Workspace, StartingRevision string }
			if err != nil || json.Unmarshal(prepared, &fixture) != nil || fixture.StartingRevision != "7fe4d463191f3d68f929ec4194f36838888a152a" {
				t.Fatalf("fixture: %s (%v)", prepared, err)
			}
			if tc.profile == "plain" {
				if err := os.Rename(filepath.Join(fixture.Workspace, ".git"), filepath.Join(tmp, "held-git")); err != nil {
					t.Fatal(err)
				}
			}
			c := cliFixture{t, fixture.Workspace, t.TempDir()}
			const reply = "Attempt ended."
			var rounds atomic.Int32
			type proposal struct{ path, before, after string }
			proposed := make(chan proposal, 1)
			var source string // used only by the sequential provider rounds
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := readRequest(t, r)
				results := toolResults(t, body)
				field := func(id, key string) string {
					result, _ := results[id].(obj)
					value, _ := result[key].(string)
					return value
				}
				fail := func(message string) {
					t.Error(message)
					answer(w, "Discovery failed.", nil)
				}
				switch rounds.Add(1) {
				case 1:
					complete(w, []obj{pathCall("miss", "read_file", "src/paginate.cjs")}, nil)
				case 2:
					if !strings.Contains(field("miss", "error"), "list_directory") || !strings.Contains(body, `"name":"list_directory"`) {
						fail("missing read did not point to an advertised discovery tool")
						return
					}
					complete(w, []obj{pathCall("listing", "list_directory", ".")}, nil)
				case 3:
					var entries []struct{ Path, Kind string }
					if err := json.Unmarshal([]byte(field("listing", "content")), &entries); err != nil {
						fail("listing did not return structured entries")
						return
					}
					for _, entry := range entries {
						if entry.Kind == "file" && strings.HasSuffix(entry.Path, ".cjs") && !strings.HasSuffix(entry.Path, ".test.cjs") {
							source = entry.Path
						}
					}
					if source == "" {
						fail("listing did not reveal the source")
						return
					}
					complete(w, []obj{pathCall("source", "read_file", source)}, nil)
				case 4:
					before := field("source", "content")
					after := strings.Replace(before, "Math.max(0, offset - 1)", "offset", 1)
					if before == after {
						fail("discovered source did not contain the buggy expression")
						return
					}
					proposed <- proposal{source, before, after}
					complete(w, []obj{editCall("edit", source, after)}, nil)
				case 5:
					answer(w, reply, nil)
				default:
					fail("unexpected round")
				}
			}))
			defer server.Close()
			terminal, review, wait := startTTYRun(t, c.cmd(server.URL, "run", "--workflow", "direct", "--output", "jsonl", "Fix the overlapping pagination boundary."))
			if shown := review(); !strings.Contains(shown, `Edit "pagination.cjs"`) {
				t.Fatalf("expected the discovered edit as the first approval prompt: %q", shown)
			}
			p := <-proposed
			c.content(p.path, p.before)
			if _, err := terminal.WriteString(tc.choice + "\n"); err != nil {
				t.Fatal(err)
			}
			events := wait(0)
			id := events[len(events)-1]["session_id"].(string)
			journal, _ := c.session(id)
			var approvals []string
			for _, event := range journal {
				if event["type"] == "approval.decided" {
					approvals = append(approvals, event["data"].(obj)["decision"].(string))
				}
			}
			out, err := eval("verify.mjs", c.workspace)
			if tc.choice == "yes" {
				c.content(p.path, p.after)
				if strings.Join(approvals, ",") != "approved" || err != nil || strings.TrimSpace(string(out)) != "BUG-04 verifier: PASS" {
					t.Fatalf("approved repair: %v, verifier: %s (%v)", approvals, out, err)
				}
			} else {
				c.content(p.path, p.before)
				if strings.Join(approvals, ",") != "denied" || err == nil || !strings.Contains(string(out), "duplicate item") {
					t.Fatalf("denied repair: %v, verifier: %s (%v)", approvals, out, err)
				}
			}
			if tc.profile == "plain" {
				if err := os.Rename(filepath.Join(tmp, "held-git"), filepath.Join(c.workspace, ".git")); err != nil {
					t.Fatal(err)
				}
			}
			git := func(args ...string) string {
				t.Helper()
				cmd := exec.Command("/usr/bin/git", append([]string{"--no-optional-locks"}, args...)...)
				cmd.Dir = c.workspace
				cmd.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("git inspection: %s (%v)", out, err)
				}
				return string(out)
			}
			wantStatus := ""
			if tc.choice == "yes" {
				wantStatus = " M " + p.path + "\n"
			}
			if head := git("rev-parse", "HEAD"); strings.TrimSpace(head) != fixture.StartingRevision {
				t.Fatalf("BUG-04 HEAD changed: %q", head)
			}
			if status := git("status", "--porcelain", "--untracked-files=all", "--ignored"); status != wantStatus {
				t.Fatalf("unexpected workspace changes: %q, want %q", status, wantStatus)
			}
		})
	}
}
