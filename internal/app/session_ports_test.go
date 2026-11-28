package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"thrasymedes/internal/app"
	"thrasymedes/internal/domain"
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// These independent adapters intentionally do not embed runtime adapters. Only
// lifecycle capabilities are implemented; unused turn capabilities cannot mask
// an accidental dependency on the production adapter's concrete type.
type portableJournal struct {
	core.Journal
	header  values.Header
	id      string
	records []core.Record
}

func (j *portableJournal) SessionID() string {
	if j.id != "" {
		return j.id
	}
	return "portable"
}
func (j *portableJournal) Metadata() values.Header { return j.header }
func (j *portableJournal) Close() error            { return nil }
func (j *portableJournal) EvidenceView() *core.EvidenceView {
	return core.NewEvidenceView(j.header, j.records, fmt.Sprintf("%s:%d", j.SessionID(), len(j.records)+1), uint64(len(j.records)+1), j.Record, nil)
}
func (j *portableJournal) ContextHistory() ([]agent.Message, map[string]bool, error) {
	return nil, nil, nil
}
func (j *portableJournal) Gates() ([]domain.Gate, error) { return nil, nil }
func (j *portableJournal) NextTaskID() string {
	return fmt.Sprintf("%s:%d", j.SessionID(), len(j.records)+1)
}
func (j *portableJournal) LastRecord(string) (core.Record, bool) { return core.Record{}, false }
func (j *portableJournal) Record(task, kind, parent string, data any) (core.Record, error) {
	raw, err := json.Marshal(data)
	r := core.Record{ID: fmt.Sprintf("%s:%d", j.SessionID(), len(j.records)+1), SessionID: j.SessionID(), Sequence: uint64(len(j.records) + 1), TaskID: task, Type: kind, Parent: parent, Data: raw}
	j.records = append(j.records, r)
	return r, err
}

type portableWorkspace struct {
	core.Workspace
	path string
}

func (*portableWorkspace) Close() error { return nil }
func (w *portableWorkspace) Identity() (core.WorkspaceIdentity, error) {
	return core.WorkspaceIdentity{Path: w.path, Device: 1, Inode: 2}, nil
}
func (*portableWorkspace) GitBacked() bool                                  { return false }
func (*portableWorkspace) ConfigureDocs([]string) error                     { return nil }
func (*portableWorkspace) EnableMCP(string) error                           { return nil }
func (*portableWorkspace) DiscoverNPMChecks() ([]values.NPMCheck, []string) { return nil, nil }
func (*portableWorkspace) SetNPMChecks([]values.NPMCheck) error             { return nil }
func (*portableWorkspace) CheckDigest() string                              { return "" }
func (*portableWorkspace) SetHooks(agent.Hooks)                             {}
func (*portableWorkspace) SetAutoWrite(bool)                                {}
func (*portableWorkspace) SetEditBoundary(func(string, string) bool)        {}
func (*portableWorkspace) Tools() []agent.Tool                              { return nil }

type scopedPortableWorkspace struct {
	*portableWorkspace
	released *bool
	leased   *bool
}

func (*scopedPortableWorkspace) BindDelegation(parent core.Workspace, paths []string, budget *int) error {
	return nil
}
func (w *scopedPortableWorkspace) LeaseDelegated(ctx context.Context, writer bool) (func(), error) {
	if writer {
		return nil, fmt.Errorf("expected read-only lease")
	}
	*w.leased = true
	return func() { *w.released = true }, nil
}

type portableModel func(context.Context, agent.ModelRequest, func(string) error) (*agent.ModelResponse, error)

func (f portableModel) Stream(ctx context.Context, r agent.ModelRequest, emit func(string) error) (*agent.ModelResponse, error) {
	return f(ctx, r, emit)
}

func TestSessionAPIDelegationWithIndependentPorts(t *testing.T) {
	for _, supported := range []bool{true, false} {
		t.Run(fmt.Sprint(supported), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			path := t.TempDir()
			d := sessionDependencies()
			d.CanonicalWorkspace = func(string) (string, error) { return path, nil }
			var journals []*portableJournal
			d.CreateJournal = func(h values.Header, _ core.WorkspaceIdentity) (core.Journal, error) {
				j := &portableJournal{header: h, id: fmt.Sprintf("portable-%d", len(journals))}
				journals = append(journals, j)
				_, _ = j.Record("", "session.started", "", h)
				return j, nil
			}
			var leased, released bool
			d.OpenWorkspace = func(string, string, *values.Header, ...string) (core.Workspace, error) {
				w := &portableWorkspace{path: path}
				if supported {
					return &scopedPortableWorkspace{portableWorkspace: w, leased: &leased, released: &released}, nil
				}
				return w, nil
			}
			d.AttachJournal = func(core.Workspace, core.Journal) {}
			d.LoadContextLimits = func(string) ([]core.ContextLimit, error) { return nil, nil }
			calls := 0
			model := portableModel(func(ctx context.Context, r agent.ModelRequest, emit func(string) error) (*agent.ModelResponse, error) {
				calls++
				msg := agent.Message{Role: "assistant", Text: "done"}
				if calls == 1 {
					msg.Text = ""
					msg.Items = []agent.Item{{Call: &agent.Call{ID: "delegate-1", Name: "delegate", Arguments: `{"explorers":[{"assignment":"inspect"}]}`}}}
				}
				if calls == 2 && supported {
					if !leased || released || r.MaxOutputTokens > 512 {
						t.Errorf("child lease/budget: %v %v %d", leased, released, r.MaxOutputTokens)
					}
					for _, tool := range r.Tools {
						if tool.Name == "delegate" {
							t.Error("child can delegate")
						}
					}
				}
				return &agent.ModelResponse{Message: msg}, nil
			})
			d.NewOpenAI = func(string, string, http.RoundTripper) agent.Provider { return model }
			s, err := app.Open(context.Background(), app.Config{Dependencies: d, Workspace: path, Provider: "openai", Model: "gpt-4.1", OpenAIKey: "test-port-key", Delegate: true})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			_, out, err := s.Turn(context.Background(), "inspect", nil, nil)
			if err != nil || out.Status != "completed" {
				t.Fatalf("turn: %+v %v", out, err)
			}
			if len(journals) != 2 {
				t.Fatalf("children: %d", len(journals))
			}
			var child agent.Outcome
			for _, r := range journals[1].records {
				if r.Type == "task.finished" {
					if err := json.Unmarshal(r.Data, &child); err != nil {
						t.Fatal(err)
					}
				}
			}
			if supported {
				if child.Status != "completed" || !released || calls != 3 {
					t.Fatalf("child %+v released=%v calls=%d", child, released, calls)
				}
			} else if child.Status != "failed" || !strings.Contains(child.Error, "scope and lease capabilities are required") || calls != 2 {
				t.Fatalf("unsupported child %+v calls=%d", child, calls)
			}
		})
	}
}

func TestSessionAPIAcceptsIndependentLifecyclePorts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := t.TempDir()
	d := sessionDependencies()
	d.CanonicalWorkspace = func(string) (string, error) { return path, nil }
	d.OpenWorkspace = func(string, string, *values.Header, ...string) (core.Workspace, error) {
		return &portableWorkspace{path: path}, nil
	}
	d.CreateJournal = func(h values.Header, _ core.WorkspaceIdentity) (core.Journal, error) {
		return &portableJournal{header: h}, nil
	}
	d.AttachJournal = func(core.Workspace, core.Journal) {}
	d.LoadContextLimits = func(string) ([]core.ContextLimit, error) { return nil, nil }
	s, err := app.Open(context.Background(), app.Config{Dependencies: d, Workspace: path, Provider: "openai", Model: "gpt-4.1", OpenAIKey: "test-port-key"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.ID() != "portable" || s.WorkspacePath() != path {
		t.Fatalf("wrong lifecycle identity: %s %s", s.ID(), s.WorkspacePath())
	}
}
