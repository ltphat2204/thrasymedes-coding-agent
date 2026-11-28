package session

// PreferenceHistory is the latest recorded evaluation, not live preferences.
type PreferenceHistory struct {
	Schema    string `json:"schema"`
	SessionID string `json:"session_id"`
	TaskID    string `json:"task_id,omitempty"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
	*PreferenceEvaluation
	Pins []PreferencePin `json:"preference_pins"`
}
