package app

import "thrasymedes/internal/infrastructure/session"

// CodeTrace is the retained Code Mode execution evidence, not a request to run code.
type CodeTrace = session.CodeTrace

// InspectCodeTrace reads a retained trace without opening a session for writing.
func InspectCodeTrace(id string) (CodeTrace, error) {
	return session.InspectCodeTrace(id)
}
