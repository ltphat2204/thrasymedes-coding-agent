package session

import (
	"encoding/json"
	"os"

	values "thrasymedes/internal/domain/session"
)

// PreferenceEvaluation stores only an allowlisted projection of the evaluation;
// preference text and free-form provenance do not belong in the journal.
type PreferenceEvaluation = values.PreferenceEvaluation
type PreferenceContext = values.PreferenceContext
type PreferenceScope = values.PreferenceScope
type PreferenceDecision = values.PreferenceDecision
type PreferencePin = values.PreferencePin
type TaskPreferences = values.TaskPreferences

type PreferenceHistory struct {
	Schema    string `json:"schema"`
	SessionID string `json:"session_id"`
	TaskID    string `json:"task_id,omitempty"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
	*PreferenceEvaluation
	Pins []PreferencePin `json:"preference_pins"`
}

func InspectPreferences(id string, workspace os.FileInfo) (Header, PreferenceHistory, error) {
	log, err := openInspection(id, workspace)
	if err != nil {
		return Header{}, PreferenceHistory{}, err
	}
	defer log.Close()
	report := PreferenceHistory{Schema: "thras.preference-history/v1", SessionID: id, Pins: []PreferencePin{}, Status: "not_evaluated", Message: "No task start is recorded for this session."}
	for i := len(log.events) - 1; i >= 0; i-- {
		event := log.events[i]
		if event.Type != "task.started" {
			continue
		}
		var saved TaskPreferences
		if err := json.Unmarshal(event.Data, &saved); err != nil {
			return Header{}, PreferenceHistory{}, invalidLog
		}
		report.TaskID = event.TaskID
		report.Pins = append(report.Pins, saved.Pins...)
		if saved.Evaluation == nil {
			report.Status, report.Message = "legacy", "Preference decisions were not journaled for this turn; only recorded applied pins are available."
		} else {
			report.Status, report.Message = "recorded", ""
			report.PreferenceEvaluation = saved.Evaluation
		}
		break
	}
	return log.Header, report, nil
}
