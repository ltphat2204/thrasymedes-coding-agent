package session

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"thrasymedes/internal/usecase/agent"
)

const reviewInputs = "review.inputs"
const reviewFindings = "review.findings"

type ReviewArtifact struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

type ReviewInputs struct {
	SourceSession string           `json:"source_session"`
	SourceFinish  string           `json:"source_finish"`
	Patch         string           `json:"patch"`
	Acceptance    []string         `json:"acceptance_criteria,omitempty"`
	Spec          ReviewArtifact   `json:"spec"`
	Standards     []ReviewArtifact `json:"standards"`
	Verification  string           `json:"verification"`
	Checks        []HandoffCheck   `json:"checks,omitempty"`
	ParentChecks  []HandoffCheck   `json:"parent_historical_checks,omitempty"`
}

type ReviewFindings struct {
	SpecCompliance string `json:"spec_compliance"`
	CodeQuality    string `json:"code_quality"`
}

type ReviewReport struct {
	SessionID   string         `json:"session_id"`
	InputID     string         `json:"input_id"`
	Fingerprint string         `json:"input_fingerprint"`
	Advisory    bool           `json:"advisory"`
	Inputs      ReviewInputs   `json:"inputs"`
	Findings    ReviewFindings `json:"findings"`
}

// PinReviewSource projects a completed implementation session, not its
// messages, tool parameters, or approval decisions. A session is one work unit.
func PinReviewSource(ctx context.Context, id string, workspace os.FileInfo) (Header, ReviewInputs, error) {
	l, err := openInspection(id, workspace)
	if err != nil {
		return Header{}, ReviewInputs{}, err
	}
	defer l.Close()
	finish, completed := l.completedHandoffTurn(l.seq + 1)
	if !completed || l.Header.PinnedReview {
		return Header{}, ReviewInputs{}, errors.New("review requires a completed implementation session")
	}
	checkpoints, err := l.Checkpoints()
	if err != nil {
		return Header{}, ReviewInputs{}, err
	}
	for _, change := range WorkspaceChanges(checkpoints) {
		if change.Problem != "" {
			return Header{}, ReviewInputs{}, errors.New("cannot pin review: edit attribution is unknown or ambiguous")
		}
	}
	var patch reviewPatch
	if err := writeWorkspaceDiff(ctx, &patch, checkpoints, false); err != nil {
		return Header{}, ReviewInputs{}, err
	}
	verification, checks, err := l.reviewChecks("", finish.Sequence)
	if err != nil {
		return Header{}, ReviewInputs{}, err
	}
	return l.Header, ReviewInputs{SourceSession: id, SourceFinish: finish.ID, Patch: patch.String(), Verification: verification, Checks: checks}, nil
}

func (l *Log) HistoricalTaskChecks(task string) ([]HandoffCheck, error) {
	_, checks, err := l.reviewChecks(task, l.seq+1)
	return checks, err
}

func (l *Log) reviewChecks(task string, before uint64) (string, []HandoffCheck, error) {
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
	verification, checks, err := l.handoffChecks(ids[omitted:], before)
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

func (l *Log) RecordReviewInputs(inputs ReviewInputs) (Event, error) {
	if !l.Header.PinnedReview || l.seq != 1 {
		return Event{}, invalidLog
	}
	return l.Record("", reviewInputs, "", inputs)
}

type reviewReceipt struct {
	Fingerprint string         `json:"input_fingerprint"`
	Findings    ReviewFindings `json:"findings"`
}

func (l *Log) RecordReviewFindings(input Event, findings ReviewFindings) (ReviewReport, error) {
	if !l.Header.PinnedReview || input.Type != reviewInputs || input.SessionID != l.ID || l.events[len(l.events)-1].Type != "task.finished" {
		return ReviewReport{}, invalidLog
	}
	receipt := reviewReceipt{reviewFingerprint(input.Data), findings}
	e, err := l.Record("", reviewFindings, input.ID, receipt)
	if err != nil {
		return ReviewReport{}, err
	}
	return assembleReview(input, e)
}

func InspectReview(id string, workspace os.FileInfo) (Header, ReviewReport, error) {
	l, err := openInspection(id, workspace)
	if err != nil {
		return Header{}, ReviewReport{}, err
	}
	defer l.Close()
	if !l.Header.PinnedReview || len(l.events) < 3 || l.events[len(l.events)-1].Type != reviewFindings {
		return Header{}, ReviewReport{}, errors.New("no completed review for that session")
	}
	report, err := assembleReview(l.events[1], l.events[len(l.events)-1])
	return l.Header, report, err
}

func assembleReview(input, result Event) (ReviewReport, error) {
	var inputs ReviewInputs
	var receipt reviewReceipt
	if input.Type != reviewInputs || result.Parent != input.ID || json.Unmarshal(input.Data, &inputs) != nil ||
		json.Unmarshal(result.Data, &receipt) != nil || receipt.Fingerprint != reviewFingerprint(input.Data) {
		return ReviewReport{}, invalidLog
	}
	return ReviewReport{input.SessionID, input.ID, receipt.Fingerprint, true, inputs, receipt.Findings}, nil
}
