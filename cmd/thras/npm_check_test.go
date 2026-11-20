package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func npmCheckCall(id, name string) obj {
	args, _ := json.Marshal(obj{"name": name})
	return toolCall(id, "run_project_check", string(args))
}

func npmManifest(t *testing.T, scripts obj) string {
	t.Helper()
	data, err := json.Marshal(obj{"name": "m2-project", "scripts": scripts})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertNoCheckFile(t *testing.T, c cliFixture, path string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(c.workspace, path)); !os.IsNotExist(err) {
		t.Fatalf("unexpected check effect %q: %v", path, err)
	}
}

func offeredNPMNames(t *testing.T, body string) []string {
	t.Helper()
	var req struct {
		Tools []struct {
			Name       string
			Parameters struct {
				Required             []string
				AdditionalProperties bool `json:"additionalProperties"`
				Properties           map[string]struct{ Enum []string }
			}
		}
	}
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Error(err)
	}
	for _, tool := range req.Tools {
		if tool.Name == "run_project_check" {
			p := tool.Parameters
			if p.AdditionalProperties || len(p.Properties) != 1 || !slices.Equal(p.Required, []string{"name"}) {
				t.Errorf("unexpected npm check tool schema: %+v", p)
			}
			return p.Properties["name"].Enum
		}
	}
	return nil
}

func TestNPMCheckDiscoveryPinsRootDefinitionsWithoutRunning(t *testing.T) {
	c := newCLI(t)
	manifest := npmManifest(t, obj{"test": "touch check-should-not-run", "lint": "exit 0", "start": "touch start-should-not-run", "build": strings.Repeat("long-build-script", 2000)})
	c.file("package.json", manifest)
	c.file("sub/package.json", npmManifest(t, obj{"build": "touch check-should-not-run"}))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if names := offeredNPMNames(t, readRequest(t, r)); !slices.Equal(names, []string{"test", "lint"}) {
			t.Errorf("offered checks = %v", names)
		}
		answer(w, "Discovered only.", nil)
	}))
	defer server.Close()
	cmd := c.cmd(server.URL, "run", "--output", "jsonl", "List available checks")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout := expectExit(t, cmd, 0)
	if !strings.Contains(stderr.String(), `npm check "build" was skipped`) || strings.Contains(stderr.String(), "long-build-script") {
		t.Fatalf("unsafe preview was not reported without leaking the definition: %s", stderr.String())
	}
	id := finishedSession(t, stdout, "Discovered only.")
	history, raw := c.session(id)
	checks, _ := history[0]["data"].(obj)["npm_checks"].([]any)
	if len(checks) != 2 {
		t.Fatalf("saved checks: %s", raw)
	}
	first := checks[0].(obj)
	if first["name"] != "test" || first["definition"] != "touch check-should-not-run" ||
		!slices.Equal(first["argv"].([]any), []any{"/bin/sh", "-c", "touch check-should-not-run"}) {
		t.Fatalf("incorrect persisted command: %v", checks)
	}
	entries, err := os.ReadDir(c.workspace)
	if err != nil || len(entries) != 2 || entries[0].Name() != "package.json" || entries[1].Name() != "sub" {
		t.Fatalf("discovery changed repository entries: %v (%v)", entries, err)
	}
	c.content("package.json", manifest)

	// Resume keeps its saved names even if the root package adds or removes scripts.
	c.file("package.json", npmManifest(t, obj{"build": "exit 0"}))
	resume := c.cmd(server.URL, "resume", "--output", "jsonl", id)
	resume.Stdin = strings.NewReader("List the checks after resume\n")
	finishedSession(t, expectExit(t, resume, 0), "Discovered only.")
}

func TestNPMCheckDiscoverySkipsExplicitNonNPMAndLinkedManifest(t *testing.T) {
	for _, scenario := range []string{"pnpm", "symlink"} {
		t.Run(scenario, func(t *testing.T) {
			c := newCLI(t)
			if scenario == "pnpm" {
				c.file("package.json", `{"packageManager":"pnpm@10.0.0","scripts":{"test":"exit 0"}}`)
			} else {
				c.file("inner/manifest.json", npmManifest(t, obj{"test": "exit 0"}))
				if err := os.Symlink("inner/manifest.json", filepath.Join(c.workspace, "package.json")); err != nil {
					t.Fatal(err)
				}
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if req := readRequest(t, r); strings.Contains(req, `"name":"run_project_check"`) {
					t.Error("non-npm or linked manifest advertised a project check")
				}
				answer(w, "No project check.", nil)
			}))
			defer server.Close()
			expectExit(t, c.cmd(server.URL, "run", "--output", "jsonl", "List checks"), 0)
		})
	}
}

func TestNPMCheckPreviewDenialAndPinnedLifecycle(t *testing.T) {
	c := newCLI(t)
	const definition = `test -z "$OPENAI_API_KEY" && check-fixture && echo reviewed`
	c.file("package.json", npmManifest(t, obj{
		"test": definition, "pretest": "touch pre.marker", "posttest": "touch post.marker",
	}))
	c.file(".npmrc", "script-shell=./unexpected-shell\n")
	c.file("unexpected-shell", "#!/bin/sh\ntouch shell.marker\n")
	c.file("node_modules/.bin/check-fixture", "#!/bin/sh\necho ran > check.marker\n")
	for _, bin := range []string{"unexpected-shell", "node_modules/.bin/check-fixture"} {
		if err := os.Chmod(filepath.Join(c.workspace, bin), 0700); err != nil {
			t.Fatal(err)
		}
	}
	server := toolServer(t, "run_project_check", []obj{
		toolCall("override", "run_project_check", `{"name":"test","args":["surprise"]}`),
		npmCheckCall("denied", "test"), npmCheckCall("approved", "test"),
	}, func(results obj) {
		if r := results["override"].(obj); r["error"] == nil || r["check"] != nil {
			t.Errorf("override was accepted: %v", r)
		}
		if r := results["denied"].(obj); r["error"] != "action denied" || r["check"] != nil {
			t.Errorf("lack of approval did not refuse execution: %v", r)
		}
		r := results["approved"].(obj)
		check, _ := r["check"].(obj)
		if r["error"] != nil || r["content"] != "reviewed\n" || check["status"] != "passed" || check["exit_code"] != float64(0) || check["run_id"] == nil {
			t.Errorf("unexpected direct result: %v", r)
		}
	})
	terminal, review, wait := startTTYRun(t, c.cmd(server.URL, "run", "--output", "jsonl", "Run the check"))
	for _, decision := range []string{"no\n", "yes\n"} {
		shown := review()
		quoted := strconv.QuoteToASCII(definition)
		for _, want := range []string{"package.json scripts.test: " + quoted, `argv: ["/bin/sh", "-c", ` + quoted + "]", "trusted disposable workspace"} {
			if !strings.Contains(shown, want) || strings.Contains(shown, "surprise") {
				t.Fatalf("incorrect command review: %q", shown)
			}
		}
		assertNoCheckFile(t, c, "check.marker")
		if _, err := terminal.WriteString(decision); err != nil {
			t.Fatal(err)
		}
	}
	history := toolHistory(t, c, wait(0), "completed", "tool.completed", "approval.requested", "approval.decided", "tool.completed",
		"approval.requested", "approval.decided", "tool.started", "tool.completed")
	if check := history[7]["data"].(obj)["result"].(obj)["check"].(obj); check["run_id"] != history[6]["id"] {
		t.Fatalf("run ID does not address the durable start: %v", history)
	}
	c.content("check.marker", "ran\n")
	for _, path := range []string{"pre.marker", "post.marker", "shell.marker"} {
		assertNoCheckFile(t, c, path)
	}
}

func TestNPMChecksAndLegacyManualCheckCanCoexist(t *testing.T) {
	c := newCLI(t)
	c.file("package.json", npmManifest(t, obj{"test": "touch unexpected-npm.marker"}))
	calls := []obj{requestCheck("legacy"), npmCheckCall("alias", "manual")}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if names := offeredNPMNames(t, body); !slices.Equal(names, []string{"test", "manual"}) {
			t.Errorf("offered checks = %v", names)
		}
		if results := toolResults(t, body); len(results) != 0 {
			for _, id := range []string{"legacy", "alias"} {
				if result := results[id].(obj); result["check"].(obj)["status"] != "passed" {
					t.Errorf("manual fallback failed: %v", result)
				}
			}
			answer(w, "Ran both manual requests.", nil)
			return
		}
		complete(w, calls, nil)
	}))
	defer server.Close()
	cmd := configuredCheck(c.cmd(server.URL, "run", "--output", "jsonl", "Run the manual check twice"), projectCheckArgv("pass", "manual argv")...)
	terminal, review, wait := startTTYRun(t, cmd)
	for range 2 {
		if shown := review(); !strings.Contains(shown, `"manual argv"`) || strings.Contains(shown, "unexpected-npm") {
			t.Fatalf("manual check review showed a different command: %q", shown)
		}
		if _, err := terminal.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
	}
	wait(0)
	c.content("check.marker", "manual argv")
	assertNoCheckFile(t, c, "unexpected-npm.marker")
}

func TestNPMCheckRefusesApprovalRaceAndStaleResumeThenRediscovers(t *testing.T) {
	c := newCLI(t)
	const original, replacement = "echo original > runs.marker", "echo replacement > runs.marker"
	c.file("package.json", npmManifest(t, obj{"test": original}))
	staleCheck := func(results obj) {
		r := results["check"].(obj)
		if reason, _ := r["error"].(string); r["check"] != nil || !strings.Contains(reason, "start a new session") {
			t.Errorf("missing stale check refusal and guidance: %v", r)
		}
	}
	server := toolServer(t, "run_project_check", []obj{npmCheckCall("check", "test")}, staleCheck)
	terminal, review, wait := startTTYRun(t, c.cmd(server.URL, "run", "--output", "jsonl", "Request check"))
	if shown := review(); !strings.Contains(shown, original) {
		t.Fatalf("incorrect saved definition: %q", shown)
	}
	c.file("package.json", npmManifest(t, obj{"test": replacement}))
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	events := wait(0)
	toolHistory(t, c, events, "completed", "approval.requested", "approval.decided", "tool.completed")
	assertNoCheckFile(t, c, "runs.marker")
	id := events[len(events)-1]["session_id"].(string)

	staleResume := toolServer(t, "run_project_check", []obj{npmCheckCall("resumed", "test")}, func(results obj) {
		staleCheck(obj{"check": results["resumed"]})
	})
	resume := c.cmd(staleResume.URL, "resume", "--output", "jsonl", "--non-interactive", id)
	resume.Stdin = strings.NewReader("Request the now stale check\n")
	stdout := expectExit(t, resume, 0)
	if strings.Contains(string(stdout), `"type":"approval.requested"`) {
		t.Fatalf("stale saved check reached approval: %s", stdout)
	}
	assertNoCheckFile(t, c, "runs.marker")

	for _, run := range []struct{ name, want, id string }{{"unchanged-on-resume", original, id}, {"rediscovered-in-new-session", replacement, ""}} {
		t.Run(run.name, func(t *testing.T) {
			c.file("package.json", npmManifest(t, obj{"test": run.want}))
			server := toolServer(t, "run_project_check", []obj{npmCheckCall("new-check", "test")}, func(results obj) {
				r := results["new-check"].(obj)
				if check, _ := r["check"].(obj); check["status"] != "passed" {
					t.Errorf("check did not use the expected saved definition: %v", r)
				}
			})
			cmd := c.cmd(server.URL, "run", "--output", "jsonl", "Fresh check")
			if run.id != "" {
				cmd = c.cmd(server.URL, "resume", "--output", "jsonl", run.id)
			}
			terminal, review, wait := startTTYRun(t, cmd)
			if run.id != "" {
				_, _ = terminal.WriteString("Request the unchanged check\n")
			}
			if shown := review(); !strings.Contains(shown, run.want) {
				t.Fatalf("incorrect saved definition: %q", shown)
			}
			assertNoCheckFile(t, c, "runs.marker")
			if _, err := terminal.WriteString("yes\n"); err != nil {
				t.Fatal(err)
			}
			if run.id != "" {
				c.waitForFile("runs.marker")
				_, _ = terminal.WriteString("\x04")
			}
			wait(0)
			c.content("runs.marker", strings.Fields(run.want)[1]+"\n")
			if err := os.Remove(filepath.Join(c.workspace, "runs.marker")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
