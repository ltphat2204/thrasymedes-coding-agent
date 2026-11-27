package app_test

import (
	"testing"

	"thrasymedes/internal/app"
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/resources"
)

// The journal port supplies recorded data, not a fully resolved explanation.
// This public API test prevents legacy/live/status policy hiding in an adapter.
func TestPreferencesAPIExplainsRecordedAndLegacyTurns(t *testing.T) {
	var task resources.RecordedPreferenceTask
	deps := app.ResourceDependencies{
		Workspace: func(string) (string, error) { return "/workspace", nil },
		History:   func(string, string) (resources.RecordedPreferenceTask, error) { return task, nil },
	}
	for _, tc := range []struct {
		name   string
		task   resources.RecordedPreferenceTask
		status string
	}{
		{name: "no turns", status: "not_evaluated"},
		{name: "legacy pins", task: resources.RecordedPreferenceTask{TaskID: "task-1", Preferences: values.TaskPreferences{Pins: []values.PreferencePin{{ID: "style", SHA256: "legacy-fingerprint"}}}}, status: "legacy"},
		{name: "recorded evaluation", task: resources.RecordedPreferenceTask{TaskID: "task-2", Preferences: values.TaskPreferences{Evaluation: &values.PreferenceEvaluation{Context: values.PreferenceContext{Language: "go"}, Decisions: []values.PreferenceDecision{{ID: "style", Decision: "ACTIVE"}}}}}, status: "recorded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task = tc.task
			report, err := app.ExplainSessionPreferences(deps, "", "session-1")
			if err != nil || report.SessionID != "session-1" || report.TaskID != tc.task.TaskID || report.Status != tc.status {
				t.Fatalf("recorded explanation: %+v, %v", report, err)
			}
			if report.Pins == nil {
				t.Fatal("pins must remain an empty JSON array without applied preferences")
			}
			if tc.status == "legacy" && (len(report.Pins) != 1 || report.Pins[0].SHA256 != "legacy-fingerprint" || report.PreferenceEvaluation != nil) {
				t.Fatalf("legacy pins were invented or lost: %+v", report)
			}
			if tc.status == "recorded" && (report.Message != "" || report.Context.Language != "go" || len(report.Decisions) != 1) {
				t.Fatalf("recorded evaluation lost: %+v", report)
			}
		})
	}
}
