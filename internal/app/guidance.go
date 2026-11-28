package app

import (
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/resources"
)

type PreferenceHistory = values.PreferenceHistory

// ExplainSessionPreferences reads recorded history, never live preference files.
func ExplainSessionPreferences(d ResourceDependencies, start, id string) (PreferenceHistory, error) {
	return resources.ExplainSessionPreferences(d, start, id)
}
