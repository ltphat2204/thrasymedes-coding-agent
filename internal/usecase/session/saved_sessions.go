package session

import (
	"context"
	"errors"
	"time"
)

const MaxSavedSessions = 50
const SavedSessionScanLimit = 256

// SavedSession is a non-secret read projection, not an open controller or a
// promise that resume will succeed. Open revalidates workspace, route and lease.
type SavedSession struct {
	ID, Workspace, WorkspaceMode       string
	Provider, Endpoint, Account, Model string
	StartedAt                          time.Time
}

type SavedSessionPage struct {
	Sessions []SavedSession
	// Truncated means more results or directory entries exist. The bounded scan
	// is not an exhaustive archive or a guarantee of globally newest sessions.
	Truncated bool
}

// ListSavedSessions never opens a writable journal, advances a gate or prepares
// inference. The adapter reads at most SavedSessionScanLimit bounded headers.
func ListSavedSessions(ctx context.Context, deps Dependencies, limit int) (SavedSessionPage, error) {
	if limit < 1 || limit > MaxSavedSessions {
		return SavedSessionPage{}, errors.New("saved session limit must be between 1 and 50")
	}
	if err := ctx.Err(); err != nil {
		return SavedSessionPage{}, err
	}
	if deps.ListSavedSessions == nil {
		return SavedSessionPage{}, errors.New("saved session query is unavailable")
	}
	return deps.ListSavedSessions(ctx, limit)
}
