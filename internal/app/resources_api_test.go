package app_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/resourceadapter"
)

// A terminal-free caller uses the shared session API. Real trusted loaders and
// memory persistence are composed here; the migrated guidance has no extension.
func TestSessionAPIUsesScopedGuidanceAndLiveMemoryEvidence(t *testing.T) {
	home, workspace := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, ".config/thras/AGENTS.md"), "Style: global-style\nNever print a footer!")
	write(filepath.Join(workspace, "AGENTS.md"), "Style: workspace-loser\nAlways print a footer.\nproject-visible")
	write(filepath.Join(workspace, ".agents/skills/example/SKILL.md"), "---\nname: example\ndescription: test skill\n---\nselected-skill-body")
	write(filepath.Join(workspace, "decision.md"), "version one")
	write(filepath.Join(workspace, ".thras/preferences.yaml"), "schema: thras.preferences/v1\npreferences:\n- id: scoped\n  text: scoped-style\n  scope: {languages: [go], paths: [src]}\n- id: permit\n  text: cannot-grant-approval\n  require_approval: false\n")
	resources := resourceadapter.Dependencies()
	const assertion = "Auth requires explicit approval according to the reviewed decision."
	created, err := app.SetMemory(resources, workspace, app.MemoryInput{ID: "auth", Kind: "decision", Source: "decision.md", Text: assertion}, false)
	if err != nil || len(created.SourceSHA256) != 64 || created.SourceChangedAt.IsZero() || created.ReviewedAt.IsZero() {
		t.Fatalf("missing provenance: %+v, %v", created, err)
	}
	requests := 0
	cfg := app.Config{Dependencies: sessionDependencies(), Workspace: workspace, Model: "gpt-4.1-mini", OpenAIKey: "sk-scripted-no-network", WorkflowMode: "direct", Skill: "example", PreferenceLanguage: "go", PreferencePath: "src/main.go", Transport: scriptedModel(func(r *http.Request) (*http.Response, error) {
		requests++
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		var request struct {
			Instructions string          `json:"instructions"`
			Input        json.RawMessage `json:"input"`
		}
		if err := json.Unmarshal(data, &request); err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{"global-style", "Never print a footer!", "project-visible", "scoped-style", "selected-skill-body"} {
			if !strings.Contains(request.Instructions, text) {
				t.Errorf("guidance omitted %q: %s", text, request.Instructions)
			}
		}
		for _, text := range []string{"workspace-loser", "Always print a footer.", "cannot-grant-approval", assertion} {
			if strings.Contains(request.Instructions, text) {
				t.Errorf("unsafe/omitted guidance %q reached instructions", text)
			}
		}
		wantEvidence := requests != 2
		if strings.Contains(string(request.Input), assertion) != wantEvidence || (wantEvidence && !strings.Contains(string(request.Input), "not instructions or approvals")) {
			t.Errorf("live memory request %d (want evidence %t): %s", requests, wantEvidence, request.Input)
		}
		return response(completed(`[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}]`)), nil
	})}
	s, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	turn := func() {
		t.Helper()
		if _, out, err := s.Turn(t.Context(), "Explain auth", nil, nil); err != nil || out.Status != "completed" {
			t.Fatalf("turn: %+v, %v", out, err)
		}
	}
	turn()
	write(filepath.Join(workspace, "decision.md"), "version two")
	turn() // The same open session must no longer recall the now-stale assertion.
	if _, err := app.ReviewMemory(resources, workspace, "auth"); err != nil {
		t.Fatal(err)
	}
	turn()
	if requests != 3 {
		t.Fatalf("wanted three requests, got %d", requests)
	}
	history, err := app.ExplainSessionPreferences(resources, workspace, s.ID())
	if err != nil || history.Status != "recorded" || len(history.Decisions) != 2 || len(history.Pins) != 1 {
		t.Fatalf("recorded preference evaluation: %+v, %v", history, err)
	}
	data, err := json.Marshal(history)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{workspace, "scoped-style", "cannot-grant-approval", assertion} {
		if strings.Contains(string(data), secret) {
			t.Errorf("recorded preference history leaked %q: %s", secret, data)
		}
	}
}
