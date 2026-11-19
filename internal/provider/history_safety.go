package provider

import (
	"encoding/json"

	"thrasymedes/internal/agent"
)

// Redact decoded fields before JSON encoding. Keep the original result and
// its correlation ID intact for the audit log and local history.
func marshalRedactedResult(result *agent.ToolResult, redact func(string) string) ([]byte, error) {
	clean := *result
	clean.Content, clean.Error = redact(clean.Content), redact(clean.Error)
	if clean.Check != nil {
		check := *clean.Check
		check.Status, check.Signal = redact(check.Status), redact(check.Signal)
		clean.Check = &check
	}
	return json.Marshal(clean)
}
