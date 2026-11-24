package broker_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
)

func TestToolHooksCannotAuthorizeOrReplayAnEdit(t *testing.T) {
	for _, decision := range []agent.Decision{agent.Denied, agent.Cancelled, agent.Approved} {
		t.Run(string(decision), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "file.txt")
			if err := os.WriteFile(path, []byte("old\n"), 0600); err != nil {
				t.Fatal(err)
			}
			workspace, err := broker.Open(dir, "")
			if err != nil {
				t.Fatal(err)
			}
			defer workspace.Close()
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			identity, err := workspace.Identity()
			if err != nil {
				t.Fatal(err)
			}
			log, err := session.Create(session.Header{Workspace: dir}, identity)
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			workspace.SetSessionLog(log)
			var order []string
			workspace.SetHooks(agent.Hooks{
				BeforeTool: func(event agent.ToolObservation) {
					order = append(order, "before:"+event.Name)
					panic("observer failure")
				},
				AfterTool: func(event agent.ToolObservation) {
					order = append(order, "after:"+event.Status)
					panic("observer failure")
				},
			})
			fields, _ := json.Marshal(map[string]string{"path": "file.txt", "content": "new\n"})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			starts := 0
			_, _, err = workspace.Invoke(ctx, agent.Call{ID: "edit-1", Name: "edit_file", Arguments: string(fields)}, "request", func(context.Context, string) agent.Decision {
				order = append(order, "approval")
				if decision == agent.Cancelled {
					cancel()
				}
				return decision
			}, func(kind, parent string, data any) (string, error) {
				if kind == "tool.started" {
					starts++
				}
				event, err := log.Record("task-1", kind, parent, data)
				return event.ID, err
			})
			if err != nil {
				t.Fatal(err)
			}
			status, want, wantStarts := string(decision), "old\n", 0
			if decision == agent.Approved {
				status, want, wantStarts = "completed", "new\n", 1
			}
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if expected := []string{"before:edit_file", "approval", "after:" + status}; !reflect.DeepEqual(order, expected) || string(content) != want || starts != wantStarts {
				t.Fatalf("hooks=%v, file=%q, starts=%d; want %v, %q, %d", order, content, starts, expected, want, wantStarts)
			}
		})
	}
}
