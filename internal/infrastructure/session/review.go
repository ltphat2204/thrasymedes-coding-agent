package session

import (
	"context"
	"os"

	values "thrasymedes/internal/domain/session"
	core "thrasymedes/internal/usecase/session"
)

const reviewInputs = "review.inputs"
const reviewFindings = "review.findings"

type ReviewArtifact = values.ReviewArtifact
type ReviewInputs = values.ReviewInputs
type ReviewFindings = values.ReviewFindings
type ReviewReport = values.ReviewReport

// OpenReviewSource opens an adapter-validated read-only snapshot, without
// acquiring the append lock held by an active implementation session.
func OpenReviewSource(id string, workspace os.FileInfo) (*Log, error) {
	return openInspection(id, workspace)
}

// PinReviewSource is the compatibility entry for remaining Git/delegation
// consumers. Selection, attribution and evidence policy are inward-owned.
func PinReviewSource(ctx context.Context, id string, workspace os.FileInfo) (Header, ReviewInputs, error) {
	l, err := OpenReviewSource(id, workspace)
	if err != nil {
		return Header{}, ReviewInputs{}, err
	}
	defer l.Close()
	return core.PinReviewEvidence(ctx, id, l, RenderPatch)
}
func (l *Log) HistoricalTaskChecks(task string) ([]HandoffCheck, error) {
	_, checks, err := l.EvidenceView().ReviewChecks(task, l.seq+1)
	return checks, err
}
func applicationReviewRecord(e Event) core.Record {
	return core.Record{ID: e.ID, SessionID: e.SessionID, TaskID: e.TaskID, Type: e.Type, Parent: e.Parent, Sequence: e.Sequence, Timestamp: e.Timestamp, Data: e.Data}
}
func (l *Log) RecordReviewInputs(inputs ReviewInputs) (Event, error) {
	_, err := l.EvidenceView().RecordReviewInputs(inputs)
	// Return the actual stored envelope, including its schema version.
	if err != nil {
		return Event{}, err
	}
	return l.events[len(l.events)-1], nil
}
func (l *Log) RecordReviewFindings(input Event, findings ReviewFindings) (ReviewReport, error) {
	return l.EvidenceView().RecordReviewFindings(applicationReviewRecord(input), findings)
}
func InspectReview(id string, workspace os.FileInfo) (Header, ReviewReport, error) {
	l, err := OpenReviewSource(id, workspace)
	if err != nil {
		return Header{}, ReviewReport{}, err
	}
	defer l.Close()
	report, err := l.EvidenceView().ReviewReport()
	return l.Header, report, err
}
func assembleReview(input, result Event) (ReviewReport, error) {
	return core.AssembleReview(applicationReviewRecord(input), applicationReviewRecord(result))
}
