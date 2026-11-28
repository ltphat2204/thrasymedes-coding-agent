package session

import (
	"encoding/json"
	"os"

	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/resources"
)

// PreferenceEvaluation stores only an allowlisted projection of the evaluation;
// preference text and free-form provenance do not belong in the journal.
type PreferenceEvaluation = values.PreferenceEvaluation
type PreferenceContext = values.PreferenceContext
type PreferenceScope = values.PreferenceScope
type PreferenceDecision = values.PreferenceDecision
type PreferencePin = values.PreferencePin
type TaskPreferences = values.TaskPreferences

type PreferenceHistory = values.PreferenceHistory

func InspectPreferences(id string, workspace os.FileInfo) (Header, resources.RecordedPreferenceTask, error) {
	log, err := openInspection(id, workspace)
	if err != nil {
		return Header{}, resources.RecordedPreferenceTask{}, err
	}
	defer log.Close()
	var report resources.RecordedPreferenceTask
	for i := len(log.events) - 1; i >= 0; i-- {
		event := log.events[i]
		if event.Type != "task.started" {
			continue
		}
		var saved TaskPreferences
		if err := json.Unmarshal(event.Data, &saved); err != nil {
			return Header{}, resources.RecordedPreferenceTask{}, invalidLog
		}
		report.TaskID, report.Preferences = event.TaskID, saved
		break
	}
	return log.Header, report, nil
}
