package broker_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
)

type autoWriteWorkspace struct {
	t              *testing.T
	dir            string
	tools          *broker.Workspace
	log            *session.Log
	call           agent.Call
	task, response string
	events         []string
	beforeEmit     func(string) error
}

func newAutoWriteWorkspace(t *testing.T) *autoWriteWorkspace {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "work.txt"), []byte("before\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tools, err := broker.Open(dir, "", "fixture-secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tools.Close() })
	identity, err := tools.Identity()
	if err != nil {
		t.Fatal(err)
	}
	fileID := session.IdentifyFile(identity)
	log, err := session.Create(session.Header{Workspace: dir, Device: fileID.Device, Inode: fileID.Inode, Provider: "openai", Model: "fixture"}, identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	tools.SetSessionLog(log)
	tools.SetAutoWrite(true)
	return &autoWriteWorkspace{t: t, dir: dir, tools: tools, log: log}
}
func (f *autoWriteWorkspace) invoke(ctx context.Context, path, content string, approve agent.Approve) (agent.Message, bool, error) {
	f.t.Helper()
	args, _ := json.Marshal(map[string]string{"path": path, "content": content})
	f.call = agent.Call{ID: "edit", Name: "edit_file", Arguments: string(args)}
	f.task = f.log.NextTaskID()
	if _, err := f.log.Record(f.task, "task.started", "", struct{}{}); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.log.Record(f.task, "user.message", f.task, agent.Message{Role: "user", Text: "edit"}); err != nil {
		f.t.Fatal(err)
	}
	response, err := f.log.Record(f.task, "model.response", f.task, &agent.ModelResponse{Message: agent.Message{Role: "assistant", Items: []agent.Item{{Call: &f.call}}}})
	if err != nil {
		f.t.Fatal(err)
	}
	f.response = response.ID
	return f.tools.Invoke(ctx, f.call, f.response, approve, func(kind, parent string, data any) (string, error) {
		if f.beforeEmit != nil {
			if err := f.beforeEmit(kind); err != nil {
				return "", err
			}
		}
		e, err := f.log.Record(f.task, kind, parent, data)
		if err == nil {
			f.events = append(f.events, kind)
		}
		return e.ID, err
	})
}
func (f *autoWriteWorkspace) content(want string) {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, "work.txt"))
	if err != nil || string(data) != want {
		f.t.Fatalf("workspace = %q (%v), want %q", data, err, want)
	}
}
func (f *autoWriteWorkspace) noStart() {
	f.t.Helper()
	for _, kind := range f.events {
		if kind == "tool.started" {
			f.t.Fatalf("refused edit started: %v", f.events)
		}
	}
	cps, err := f.log.Checkpoints()
	if err != nil || len(cps) != 0 {
		f.t.Fatalf("refused edit checkpoint: %+v %v", cps, err)
	}
	if _, unknown, err := f.log.History(); err != nil || len(unknown) != 0 {
		f.t.Fatalf("refused history: %+v %v", unknown, err)
	}
}

func TestAutoWriteBrokerRetainsValidationAndWorkflowBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, path, after, reason string
		setup                     func(*autoWriteWorkspace)
	}{
		{name: "outside", path: "../outside.txt", after: "after\n", reason: "path"},
		{name: "git metadata", path: ".git/config", after: "after\n", reason: "Git"},
		{name: "oversized", path: "work.txt", after: strings.Repeat("x", 8193), reason: "8192"},
		{name: "credential", path: "work.txt", after: "fixture-secret", reason: "credential"},
		{name: "symlink", path: "link", after: "after\n", reason: "link", setup: func(f *autoWriteWorkspace) {
			if err := os.Symlink("work.txt", filepath.Join(f.dir, "link")); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "sensitive workflow", path: "work.txt", after: "after\n", reason: "workflow safety", setup: func(f *autoWriteWorkspace) { f.tools.SetEditBoundary(func(string, string) bool { return true }) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAutoWriteWorkspace(t)
			if tc.setup != nil {
				tc.setup(f)
			}
			m, _, err := f.invoke(t.Context(), tc.path, tc.after, func(context.Context, string) agent.Decision { t.Fatal("invalid edit prompted"); return agent.Approved })
			if err != nil || m.Result == nil || !strings.Contains(m.Result.Error, tc.reason) || m.Result.Edit != nil {
				t.Fatalf("refusal: %+v %v", m.Result, err)
			}
			f.content("before\n")
			f.noStart()
			for _, kind := range f.events {
				if kind == "edit.authorized" {
					t.Fatal("invalid edit consumed auto-write grant")
				}
			}
		})
	}
}

func TestAutoWriteBrokerRechecksStalenessAndWriterLease(t *testing.T) {
	for _, name := range []string{"contents", "identity", "permissions", "writer lease"} {
		t.Run(name, func(t *testing.T) {
			f := newAutoWriteWorkspace(t)
			want := "before\n"
			ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
			defer cancel()
			var release func()
			f.beforeEmit = func(kind string) error {
				if kind != "edit.authorized" {
					return nil
				}
				path := filepath.Join(f.dir, "work.txt")
				switch name {
				case "contents":
					want = "USER SENTINEL\n"
					return os.WriteFile(path, []byte(want), 0600)
				case "identity":
					if err := os.Rename(path, path+".old"); err != nil {
						return err
					}
					return os.WriteFile(path, []byte(want), 0600)
				case "permissions":
					return os.Chmod(path, 0700)
				case "writer lease":
					info, err := os.Stat(f.dir)
					if err != nil {
						return err
					}
					release, err = broker.LockWorkspaceMutation(t.Context(), f.dir, info)
					return err
				}
				return nil
			}
			m, _, err := f.invoke(ctx, "work.txt", "after\n", func(context.Context, string) agent.Decision { t.Fatal("eligible edit prompted"); return agent.Approved })
			if release != nil {
				release()
			}
			if err != nil || m.Result.Error == "" || m.Result.Edit != nil {
				t.Fatalf("stale/leased edit succeeded: %+v %v", m.Result, err)
			}
			f.content(want)
			f.noStart()
		})
	}
}

func TestAutoWriteBrokerRequiresDurableStartAndRetainsUnknownResult(t *testing.T) {
	for _, fail := range []string{"tool.started", "tool.completed"} {
		t.Run(fail, func(t *testing.T) {
			f := newAutoWriteWorkspace(t)
			failure := errors.New("injected durable receipt failure")
			f.beforeEmit = func(kind string) error {
				if kind == fail {
					return failure
				}
				return nil
			}
			_, _, err := f.invoke(t.Context(), "work.txt", "after\n", nil)
			if !errors.Is(err, failure) {
				t.Fatalf("lost durable error: %v", err)
			}
			if fail == "tool.started" {
				f.content("before\n")
				f.noStart()
				return
			}
			f.content("after\n")
			cps, err := f.log.Checkpoints()
			if err != nil || len(cps) != 1 || cps[0].Status != "unknown" {
				t.Fatalf("missing outcome claimed completion: %+v %v", cps, err)
			}
			id := f.log.ID
			f.log.Close()
			info, err := f.tools.Identity()
			if err != nil {
				t.Fatal(err)
			}
			reopened, err := session.Open(id, info)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			_, unknown, err := reopened.History()
			if err != nil || len(unknown) != 1 || unknown[0].Name != "edit_file" || unknown[0].Path != "work.txt" {
				t.Fatalf("unknown did not survive reopen: %+v %v", unknown, err)
			}
			f.content("after\n")
		})
	}
}

func TestAutoWriteBrokerDoesNotAuthorizeDelegatedWriter(t *testing.T) {
	f := newAutoWriteWorkspace(t)
	parent, err := broker.Open(f.dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	parent.SetAutoWrite(true)
	if err := f.tools.RestrictDelegation(parent, []string{"work.txt"}, nil); err != nil {
		t.Fatal(err)
	}
	release, err := f.tools.LeaseDelegated(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	var prompts int
	m, _, err := f.invoke(t.Context(), "work.txt", "after\n", func(context.Context, string) agent.Decision { prompts++; return agent.Denied })
	if err != nil || prompts != 1 || m.Result.Error != "action denied" {
		t.Fatalf("child bypassed approval: prompts=%d result=%+v %v", prompts, m.Result, err)
	}
	f.content("before\n")
	f.noStart()
}
