package session

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	values "thrasymedes/internal/domain/session"
	core "thrasymedes/internal/usecase/session"
)

const HandoffTextLimit = 4096
const HandoffCheckLimit = 16

const (
	handoffSaved     = "handoff.saved"
	handoffImported  = "handoff.imported"
	historicalChecks = "historical verification only; does not establish what passes on current files"
)

// Handoff contains developer-authored work context and a bounded snapshot of
// explicitly selected journal receipts, not tool output or approval state.
type Handoff = values.Handoff
type HandoffCheck = values.HandoffCheck

func (l *Log) SaveHandoff(decisions, next string, runIDs []string) (string, error) {
	return l.EvidenceView().SaveHandoff(decisions, next, runIDs)
}
func (l *Log) completedHandoffTurn(before uint64) (core.Record, bool) {
	return l.EvidenceView().CompletedHandoffTurn(before)
}
func (l *Log) handoffChecks(ids []string, before uint64) (string, []HandoffCheck, error) {
	return l.EvidenceView().HandoffChecks(ids, before)
}

// ReadHandoff is local and read-only. A later partial record does not change
// the meaning of an already durable handoff.
func ReadHandoff(id string, workspace os.FileInfo) (Handoff, Header, error) {
	unavailable := errors.New("no saved handoff for that ID")
	sid, suffix, ok := strings.Cut(id, ":")
	seq, err := strconv.ParseUint(suffix, 10, 64)
	if !ok || !validID.MatchString(sid) || err != nil || seq == 0 || strconv.FormatUint(seq, 10) != suffix {
		return Handoff{}, Header{}, errors.New("handoff ID must be a session ID followed by a colon and event sequence")
	}
	dir, err := sessionDir(workspace, false)
	if err != nil {
		return Handoff{}, Header{}, err
	}
	dir = filepath.Join(dir, sid)
	if err := requireOutside(dir, workspace); err != nil {
		return Handoff{}, Header{}, err
	}
	l, err := openLogFile(dir, sid, unix.O_RDONLY, false)
	if err != nil {
		return Handoff{}, Header{}, err
	}
	defer l.Close()
	if err := l.load(true); err != nil {
		return Handoff{}, Header{}, err
	}
	for _, event := range l.events {
		if event.Sequence > seq {
			break
		}
		if event.ID == id && event.Type == handoffSaved {
			var h Handoff
			if event.TaskID != "" || json.Unmarshal(event.Data, &h) != nil || h.ID != id || !validHandoff(h) {
				return Handoff{}, Header{}, invalidLog
			}
			turn, ok := l.completedHandoffTurn(event.Sequence)
			if !ok || turn.ID != event.Parent || turn.TaskID != h.SourceTurn {
				return Handoff{}, Header{}, invalidLog
			}
			var runIDs []string
			for _, check := range h.Checks {
				runIDs = append(runIDs, check.RunID)
			}
			verification, checks, err := l.handoffChecks(runIDs, turn.Sequence)
			if err != nil || verification != h.Verification || !reflect.DeepEqual(checks, h.Checks) {
				return Handoff{}, Header{}, invalidLog
			}
			return h, l.Header, nil
		}
	}
	return Handoff{}, Header{}, unavailable
}

// ImportHandoff persists a local copy so resuming the fresh session never needs
// to read the source journal or reimport its messages.
func (l *Log) ImportHandoff(h Handoff) error {
	if l.seq != 1 || !validHandoff(h) {
		return invalidLog
	}
	_, err := l.Record("", handoffImported, "", h)
	return err
}

func validHandoff(h Handoff) bool {
	return h.ID != "" && h.SourceTurn != "" && strings.TrimSpace(h.Decisions) != "" && len(h.Decisions) <= HandoffTextLimit &&
		strings.TrimSpace(h.NextWork) != "" && len(h.NextWork) <= HandoffTextLimit && len(h.Checks) <= HandoffCheckLimit
}
