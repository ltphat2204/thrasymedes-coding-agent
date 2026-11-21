package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestLSPServerProcess(t *testing.T) {
	if len(os.Args) != 6 || os.Args[1] != "-test.run=^TestLSPServerProcess$" || os.Args[2] != "--" {
		return
	}
	if os.Getenv("OPENAI_API_KEY") != "" || os.Getenv("ANTHROPIC_API_KEY") != "" || os.Getenv("NODE_OPTIONS") != "" || os.Getenv("HOME") != "" || os.Args[5] != "--stdio" {
		os.Exit(90)
	}
	if err := os.WriteFile(os.Args[3], []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
		os.Exit(91)
	}
	if os.Args[4] == "hang" {
		for {
			time.Sleep(time.Hour)
		}
	}
	cwd, _ := os.Getwd()
	uri := func(p string) string { return (&url.URL{Scheme: "file", Path: p}).String() }
	a, b := uri(filepath.Join(cwd, "pkg/a.ts")), uri(filepath.Join(cwd, "other/b.ts"))
	span := obj{"start": obj{"line": 0, "character": 8}, "end": obj{"line": 0, "character": 13}}
	loc := func(u string) obj { return obj{"uri": u, "range": span} }
	r := bufio.NewReader(os.Stdin)
	send := func(fields obj) {
		fields["jsonrpc"] = "2.0"
		payload, _ := json.Marshal(fields)
		fmt.Fprintf(os.Stdout, "Content-Length: %d\r\n\r\n%s", len(payload), payload)
	}
	publish := func(u string, version int, items []obj) {
		send(obj{"method": "textDocument/publishDiagnostics", "params": obj{"uri": u, "version": version, "diagnostics": items}})
	}
	var broken bool
	for {
		header, err := r.ReadString('\n')
		if err != nil {
			os.Exit(0)
		}
		blank, _ := r.ReadString('\n')
		n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(header, "Content-Length:")))
		if err != nil || blank != "\r\n" || n < 0 || n > 1<<20 {
			os.Exit(92)
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			os.Exit(93)
		}
		var msg obj
		if err := json.Unmarshal(body, &msg); err != nil {
			os.Exit(94)
		}
		var result any
		switch msg["method"] {
		case "initialize":
			result = obj{"capabilities": obj{"executeCommandProvider": obj{"commands": []string{"typescript.tsserverRequest"}}}}
		case "initialized":
			// A server-initiated mutation is explicitly refused, not dispatched.
			send(obj{"id": "forbidden", "method": "workspace/applyEdit", "params": obj{}})
			continue
		case "textDocument/didOpen":
			doc := msg["params"].(obj)["textDocument"].(obj)
			if doc["uri"] == a {
				problem := obj{"range": span, "severity": 1, "code": 2322, "message": "example type mismatch"}
				publish(a, 0, []obj{problem}) // stale even if no other result follows
				publish(b, 0, []obj{problem}) // unrelated, stale document
				broken = strings.Contains(doc["text"].(string), "broken")
				publish(a, 1, []obj{}) // a current syntax batch is not a clean semantic result
			} else if doc["uri"] == b {
				publish(b, 1, []obj{})
			}
			continue
		case "textDocument/definition":
			pos := msg["params"].(obj)["position"].(obj)
			if pos["line"] != float64(0) || pos["character"] != float64(9) {
				os.Exit(95)
			}
			result = []obj{loc(b), loc(uri(filepath.Join(cwd, "link.ts"))), loc(uri(filepath.Join(cwd, "../outside.ts"))), loc(uri(filepath.Join(cwd, ".git/metadata.ts")))}
		case "textDocument/references":
			result = []obj{loc(a), loc(b)}
		case "textDocument/hover":
			result = obj{"range": span, "contents": obj{"kind": "markdown", "value": "const value: number\n" + testKey + "\n" + strings.Repeat("α", 4000)}}
		case "textDocument/documentSymbol":
			result = []obj{{"name": "value", "kind": 13, "range": span, "selectionRange": span}}
		case "workspace/symbol":
			result = []obj{{"name": "value", "kind": 13, "location": loc(a)}, {"name": "valueFromDependency", "kind": 13, "location": loc(b)}}
		case "workspace/executeCommand":
			p := msg["params"].(obj)
			args := p["arguments"].([]any)
			if p["command"] != "typescript.tsserverRequest" || args[1].(obj)["file"] != a {
				os.Exit(98)
			}
			items := []obj{}
			switch args[0] {
			case "semanticDiagnosticsSync":
				if broken {
					time.Sleep(400 * time.Millisecond) // beyond the old quiet period
					items = append(items, obj{"startLocation": obj{"line": 1, "offset": 9}, "endLocation": obj{"line": 1, "offset": 14}, "category": "error", "code": 2322, "message": "example type mismatch"})
				}
			case "syntacticDiagnosticsSync", "suggestionDiagnosticsSync":
			default:
				os.Exit(99)
			}
			result = obj{"success": true, "body": items}
		default:
			if msg["id"] != "forbidden" || msg["error"].(obj)["code"] != float64(-32601) {
				os.Exit(96)
			}
			continue
		}
		send(obj{"id": msg["id"], "result": result})
	}
}

func fakeLSP(t *testing.T, c cliFixture, mode string) (string, string) {
	t.Helper()
	bin := t.TempDir()
	pid := filepath.Join(c.home, "lsp.pid")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	q := func(v string) string { return "'" + strings.ReplaceAll(v, "'", "'\"'\"'") + "'" }
	script := fmt.Sprintf("#!/bin/sh\nexec %s '-test.run=^TestLSPServerProcess$' -- %s %s \"$@\"\n", q(executable), q(pid), q(mode))
	if err := os.WriteFile(filepath.Join(bin, "typescript-language-server"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return bin, pid
}

func lspTestEnv(cmd *exec.Cmd, path string) *exec.Cmd {
	cmd.Env = append(cmd.Env, "PATH="+path, "ANTHROPIC_API_KEY=private-anthropic-key", "NODE_OPTIONS=must-not-inherit")
	return cmd
}

func assertLSPExited(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, 0); err != syscall.ESRCH {
		t.Fatalf("LSP process %d was not reaped: %v", pid, err)
	}
}

func TestLSPStandaloneScopedNavigationAndCurrentDiagnostics(t *testing.T) {
	c := newCLI(t)
	c.file("pkg/a.ts", "/*😀*/ value; // broken\n")
	c.file("other/b.ts", "export const value = 2;\n")
	c.file("pkg/tsconfig.json", "{}")
	c.file("other/tsconfig.json", "{}")
	c.file(".git/metadata.ts", "outside tool scope")
	outside := filepath.Join(filepath.Dir(c.workspace), "outside.ts")
	if err := os.WriteFile(outside, []byte("outside the checkout"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(c.workspace, "link.ts")); err != nil {
		t.Fatal(err)
	}
	bin, pid := fakeLSP(t, c, "ready")
	c.file("node_modules/.bin/typescript-language-server", "#!/bin/sh\nexit 97\n")
	local := filepath.Join(c.workspace, "node_modules/.bin")
	if err := os.Chmod(filepath.Join(local, "typescript-language-server"), 0700); err != nil {
		t.Fatal(err)
	}
	query := func(args ...string) obj {
		t.Helper()
		out := expectExit(t, lspTestEnv(c.cmd("", append([]string{"lsp", "--enable-lsp"}, args...)...), local+":"+bin), 0)
		assertLSPExited(t, pid)
		var result obj
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("non-JSON LSP result: %v\n%s", err, out)
		}
		return result
	}
	def := query("definition", "pkg/a.ts", "0", "9")["items"].([]any)
	if len(def) != 1 || def[0].(obj)["path"] != "other/b.ts" {
		t.Fatalf("definition escaped scope or missed target: %v", def)
	}
	refs := query("references", "pkg/a.ts", "0", "9")["items"].([]any)
	if len(refs) != 2 || refs[0].(obj)["path"] != "pkg/a.ts" || refs[1].(obj)["path"] != "other/b.ts" {
		t.Fatalf("references did not cross packages: %v", refs)
	}
	hover := query("hover", "pkg/a.ts", "0", "9")
	if items := hover["items"].([]any); len(items) != 1 || !strings.HasPrefix(items[0].(obj)["text"].(string), "const value: number\n[REDACTED]") || hover["truncated"] != true {
		t.Fatalf("hover missing or unbounded: %v", hover)
	}
	doc := query("document-symbols", "pkg/a.ts")["items"].([]any)
	if len(doc) != 1 || doc[0].(obj)["path"] != "pkg/a.ts" || doc[0].(obj)["name"] != "value" {
		t.Fatalf("bad document symbols: %v", doc)
	}
	workspace := query("workspace-symbols", "value")["items"].([]any)
	if len(workspace) != 2 || workspace[1].(obj)["path"] != "other/b.ts" || workspace[1].(obj)["name"] != "valueFromDependency" {
		t.Fatalf("bad workspace symbols: %v", workspace)
	}
	broken := query("diagnostics", "pkg/a.ts")["items"].([]any)
	if len(broken) != 1 || broken[0].(obj)["path"] != "pkg/a.ts" || broken[0].(obj)["code"] != "2322" {
		t.Fatalf("bad current diagnostics: %v", broken)
	}
	c.file("pkg/a.ts", "/*😀*/ value; // fixed\n")
	if clean := query("diagnostics", "pkg/a.ts")["items"].([]any); len(clean) != 0 {
		t.Fatalf("returned stale diagnostics: %v", clean)
	}
}

func TestLSPOptInAndUnavailableKeepOrdinaryTools(t *testing.T) {
	c := newCLI(t)
	c.file("pkg/a.ts", "export const value = 1;\n")
	bin, pid := fakeLSP(t, c, "ready")
	expectExit(t, lspTestEnv(c.cmd("", "lsp", "diagnostics", "pkg/a.ts"), bin), 1)
	if _, err := os.Stat(pid); !os.IsNotExist(err) {
		t.Fatalf("disabled invocation started LSP: %v", err)
	}
	bad := t.TempDir()
	c.file("fake/typescript-language-server", "#!/bin/sh\nexit 97\n")
	if err := os.Chmod(filepath.Join(c.workspace, "fake/typescript-language-server"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(c.workspace, "fake/typescript-language-server"), filepath.Join(bad, "typescript-language-server")); err != nil {
		t.Fatal(err)
	}
	cmd := lspTestEnv(c.cmd("", "lsp", "--enable-lsp", "diagnostics", "pkg/a.ts"), bad)
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "unavailable") {
		t.Fatalf("workspace launcher symlink was not rejected: %s (%v)", out, err)
	}
	for _, tc := range []struct {
		name, path    string
		flag, offered bool
	}{
		{"disabled", bin, false, false}, {"unavailable", bad, true, false}, {"direct", bin, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rounds atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := readRequest(t, r)
				var request struct{ Tools []struct{ Name string } }
				if err := json.Unmarshal([]byte(body), &request); err != nil {
					t.Errorf("decode provider request: %v", err)
				}
				for _, name := range []string{"lsp_document_symbols", "lsp_workspace_symbols", "lsp_hover"} {
					if offered := slices.ContainsFunc(request.Tools, func(tool struct{ Name string }) bool { return tool.Name == name }); offered != tc.offered {
						t.Errorf("%s offer=%v, want %v", name, offered, tc.offered)
					}
				}
				switch rounds.Add(1) {
				case 1:
					complete(w, []obj{
						toolCall("read", "read_file", `{"path":"pkg/a.ts"}`),
						toolCall("symbols", "lsp_document_symbols", `{"path":"pkg/a.ts"}`),
						toolCall("workspace", "lsp_workspace_symbols", `{"query":"value"}`),
						toolCall("hover", "lsp_hover", `{"path":"pkg/a.ts","line":0,"character":15}`),
					}, nil)
				case 2:
					results := toolResults(t, body)
					if got := results["read"].(obj)["content"]; got != "export const value = 1;\n" {
						t.Errorf("ordinary read unavailable: %v", got)
					}
					for id, want := range map[string]string{"symbols": `"name":"value"`, "workspace": `"name":"value"`, "hover": "const value: number"} {
						res := results[id].(obj)
						if tc.offered {
							if content, ok := res["content"].(string); !ok || !strings.Contains(content, want) || res["error"] != nil {
								t.Errorf("direct broker %s did not return expected content: %v", id, res)
							}
						} else if res["error"] == nil {
							t.Errorf("unoffered broker tool %s ran: %v", id, res)
						}
					}
					answer(w, "ordinary tools work", nil)
				default:
					t.Error("unexpected round")
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer srv.Close()
			args := []string{"run", "--non-interactive", "--output", "jsonl"}
			if tc.flag {
				args = append(args, "--enable-lsp")
			}
			out := expectExit(t, lspTestEnv(c.cmd(srv.URL, append(args, "Read or inspect the source")...), tc.path), 0)
			finishedSession(t, out, "ordinary tools work")
			if tc.offered {
				assertLSPExited(t, pid)
			}
		})
	}
}

func TestLSPCancellationReapsServerWithoutCleanResult(t *testing.T) {
	c := newCLI(t)
	c.file("pkg/a.ts", "const value=1;\n")
	bin, pid := fakeLSP(t, c, "hang")
	cmd := lspTestEnv(c.cmd("", "lsp", "--enable-lsp", "diagnostics", "pkg/a.ts"), bin)
	stdout, stderr := new(strings.Builder), new(strings.Builder)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	deadline := time.Now().Add(4 * time.Second)
	for {
		if _, err := os.Stat(pid); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("LSP did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil || stdout.Len() != 0 || !strings.Contains(stderr.String(), "cancelled") {
		t.Fatalf("cancelled diagnostics looked clean: %v\nstdout=%s\nstderr=%s", err, stdout, stderr)
	}
	assertLSPExited(t, pid)
}
