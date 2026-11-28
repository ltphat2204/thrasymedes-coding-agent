package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
	core "thrasymedes/internal/usecase/session"
)

const maxSummaryHeader = 64 << 10

// ListSavedSessions reads only bounded first records, including held sessions.
// Unsafe/unreadable/unsupported entries are omitted; selecting a summary still
// has to pass the complete resume validation and exclusive writer lease.
func ListSavedSessions(ctx context.Context, limit int) (core.SavedSessionPage, error) {
	var page core.SavedSessionPage
	dir, err := sessionDir(nil, false)
	if err != nil {
		return page, err
	}
	f, err := os.Open(dir)
	if err != nil {
		return page, err
	}
	names, err := f.Readdirnames(core.SavedSessionScanLimit + 1)
	f.Close()
	if err != nil && err != io.EOF {
		return page, err
	}
	if len(names) > core.SavedSessionScanLimit {
		names = names[:core.SavedSessionScanLimit]
		page.Truncated = true
	}
	for _, id := range names {
		if err := ctx.Err(); err != nil {
			return core.SavedSessionPage{}, err
		}
		if !validID.MatchString(id) {
			continue
		}
		log, err := openLogFile(filepath.Join(dir, id), id, unix.O_RDONLY, false)
		if err != nil {
			continue
		}
		line, readErr := bufio.NewReaderSize(log.file, maxSummaryHeader).ReadSlice('\n')
		// Decode before the reader buffer can be reused; no journal history is read.
		var event Event
		var header Header
		valid := readErr == nil && json.Unmarshal(line, &event) == nil &&
			event.Version == version && event.ID == id+":1" && event.SessionID == id && event.Sequence == 1 &&
			event.Type == "session.started" && event.TaskID == "" && event.Parent == "" && !event.Timestamp.IsZero() &&
			len(event.Data) > 0 && !bytes.Equal(event.Data, []byte("null")) && json.Unmarshal(event.Data, &header) == nil
		log.Close()
		if !valid || header.Inode == 0 || !filepath.IsAbs(header.Workspace) || strings.IndexByte(header.Workspace, 0) >= 0 ||
			len(header.Workspace) > 4096 || header.Provider == "" || len(header.Provider) > 200 || header.Model == "" || len(header.Model) > 200 ||
			len(header.Endpoint) > 2048 || len(header.Account) > 200 ||
			header.Delegated != nil || header.PinnedReview || header.TicketWorkflow || header.AdaptiveTicketWorkflow || header.TicketWorkflowOwner != "" ||
			(header.WorkspaceMode != "" && header.WorkspaceMode != WorkspaceDirect && header.WorkspaceMode != WorkspaceWorktree) {
			continue
		}
		mode := header.WorkspaceMode
		if mode == "" {
			mode = WorkspaceDirect
		}
		page.Sessions = append(page.Sessions, core.SavedSession{ID: id, Workspace: header.Workspace, WorkspaceMode: mode,
			Provider: header.Provider, Endpoint: header.Endpoint, Account: header.Account, Model: header.Model, StartedAt: event.Timestamp})
	}
	slices.SortFunc(page.Sessions, func(a, b core.SavedSession) int {
		if n := b.StartedAt.Compare(a.StartedAt); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
	if len(page.Sessions) > limit {
		page.Truncated = true
		page.Sessions = page.Sessions[:limit]
	}
	return page, nil
}
