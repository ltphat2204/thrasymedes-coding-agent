package provider

import (
	"encoding/json"
	"io"
	"strings"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/textsafe"
)

type streamRedactor struct {
	secrets []string
	pending string
}

// Retain any suffix that could start a credential until the next fragment.
func (r *streamRedactor) push(chunk string, flush bool) string {
	clean := textsafe.Redact(r.pending+chunk, r.secrets...)
	hold := 0
	if !flush {
		for _, secret := range r.secrets {
			for n := min(len(clean), len(secret)-1); n > hold; n-- {
				if strings.HasSuffix(clean, secret[:n]) {
					hold = n
					break
				}
			}
		}
	}
	r.pending = clean[len(clean)-hold:]
	return clean[:len(clean)-hold]
}

// Inspect decoded keys and values, including overwritten duplicates. If no
// escapes occur, the caller's raw credential check is sufficient.
func inspectEscapedArguments(args string, hasSecret func(string) bool) (secret, malformed bool) {
	if !strings.Contains(args, `\`) {
		return false, false
	}
	if !json.Valid([]byte(args)) {
		return false, true
	}
	decoder := json.NewDecoder(strings.NewReader(args))
	decoder.UseNumber()
	for {
		token, err := decoder.Token()
		if err != nil {
			return false, err != io.EOF
		}
		if text, ok := token.(string); ok && hasSecret(text) {
			return true, false
		}
	}
}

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
	clean.BoundCodeResult()
	return json.Marshal(clean)
}
