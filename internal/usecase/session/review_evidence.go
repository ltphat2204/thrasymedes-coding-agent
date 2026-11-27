package session

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
)

type ReviewArtifact = values.ReviewArtifact
type ReviewInputs = values.ReviewInputs
type ReviewFindings = values.ReviewFindings
type ReviewReport = values.ReviewReport

// ReviewSource is a read-only inspection, independent of the append-locked
// lifecycle journal. Its adapter validates persisted envelopes and snapshots.
type ReviewSource interface {
	Close() error
	Metadata() values.Header
	EvidenceView() *EvidenceView
	Checkpoints() ([]values.Checkpoint, error)
}

type ReviewDependencies struct {
	OpenSource  func(string, WorkspaceIdentity) (ReviewSource, error)
	RenderPatch PatchRenderer
}

// PinReviewSource selects only completed implementation evidence, not messages,
// tool parameters or approval decisions. A session is one work unit.
func PinReviewSource(ctx context.Context, id string, identity WorkspaceIdentity, deps Dependencies) (values.Header, ReviewInputs, error) {
	if deps.Review.OpenSource == nil {
		return values.Header{}, ReviewInputs{}, errors.New("review source inspection is required")
	}
	source, err := deps.Review.OpenSource(id, identity)
	if err != nil {
		return values.Header{}, ReviewInputs{}, err
	}
	defer source.Close()
	return PinReviewEvidence(ctx, id, source, deps.Review.RenderPatch)
}

func PinReviewEvidence(ctx context.Context, id string, source ReviewSource, render PatchRenderer) (values.Header, ReviewInputs, error) {
	view := source.EvidenceView()
	finish, completed := view.CompletedHandoffTurn(view.NextSequence)
	if !completed || view.Header.PinnedReview {
		return values.Header{}, ReviewInputs{}, errors.New("review requires a completed implementation session")
	}
	checkpoints, err := source.Checkpoints()
	if err != nil {
		return values.Header{}, ReviewInputs{}, err
	}
	for _, change := range values.WorkspaceChanges(checkpoints) {
		if change.Problem != "" {
			return values.Header{}, ReviewInputs{}, errors.New("cannot pin review: edit attribution is unknown or ambiguous")
		}
	}
	var patch reviewPatch
	if err := WriteCheckpointDiff(ctx, &patch, checkpoints, render, false); err != nil {
		return values.Header{}, ReviewInputs{}, err
	}
	verification, checks, err := view.ReviewChecks("", finish.Sequence)
	if err != nil {
		return values.Header{}, ReviewInputs{}, err
	}
	return source.Metadata(), ReviewInputs{SourceSession: id, SourceFinish: finish.ID, Patch: patch.String(), Verification: verification, Checks: checks}, nil
}

func (l *EvidenceView) ReviewChecks(task string, before uint64) (string, []HandoffCheck, error) {
	var ids []string
	for _, e := range l.events {
		if e.Sequence >= before {
			break
		}
		if e.Type == "tool.started" && (task == "" || task == e.TaskID) {
			var call agent.Call
			if json.Unmarshal(e.Data, &call) == nil && call.Name == "run_project_check" {
				ids = append(ids, e.ID)
			}
		}
	}
	omitted := max(0, len(ids)-HandoffCheckLimit)
	verification, checks, err := l.HandoffChecks(ids[omitted:], before)
	if err != nil {
		return "", nil, err
	}
	if omitted > 0 {
		verification += fmt.Sprintf("; %d older check receipts omitted", omitted)
	}
	return verification, checks, nil
}

type reviewPatch struct{ bytes.Buffer }

func (p *reviewPatch) Write(data []byte) (int, error) {
	if p.Len()+len(data) > 64<<10 {
		return 0, errors.New("pinned patch exceeds 64 KiB; review a smaller work unit")
	}
	return p.Buffer.Write(data)
}
func reviewFingerprint(data []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(data)) }

func (l *EvidenceView) RecordReviewInputs(inputs ReviewInputs) (Record, error) {
	if !l.Header.PinnedReview || l.NextSequence != 2 {
		return Record{}, invalidLog
	}
	return l.Record("", reviewInputs, "", inputs)
}

type reviewReceipt struct {
	Fingerprint string         `json:"input_fingerprint"`
	Findings    ReviewFindings `json:"findings"`
}

func (l *EvidenceView) RecordReviewFindings(input Record, findings ReviewFindings) (ReviewReport, error) {
	if !l.Header.PinnedReview || input.Type != reviewInputs || len(l.events) == 0 || input.SessionID != l.events[0].SessionID || l.events[len(l.events)-1].Type != "task.finished" {
		return ReviewReport{}, invalidLog
	}
	e, err := l.Record("", reviewFindings, input.ID, reviewReceipt{reviewFingerprint(input.Data), findings})
	if err != nil {
		return ReviewReport{}, err
	}
	return AssembleReview(input, e)
}
func (l *EvidenceView) ReviewReport() (ReviewReport, error) {
	if !l.Header.PinnedReview || len(l.events) < 3 || l.events[len(l.events)-1].Type != reviewFindings {
		return ReviewReport{}, errors.New("no completed review for that session")
	}
	return AssembleReview(l.events[1], l.events[len(l.events)-1])
}

// AssembleReview verifies exact persisted input bytes, not a re-encoded DTO.
func AssembleReview(input, result Record) (ReviewReport, error) {
	var inputs ReviewInputs
	var receipt reviewReceipt
	if input.Type != reviewInputs || result.Parent != input.ID || json.Unmarshal(input.Data, &inputs) != nil || json.Unmarshal(result.Data, &receipt) != nil || receipt.Fingerprint != reviewFingerprint(input.Data) {
		return ReviewReport{}, invalidLog
	}
	return ReviewReport{SessionID: input.SessionID, InputID: input.ID, Fingerprint: receipt.Fingerprint, Advisory: true, Inputs: inputs, Findings: receipt.Findings}, nil
}
