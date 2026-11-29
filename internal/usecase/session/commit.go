package session

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	session "thrasymedes/internal/domain/session"
)

const CommitGate = "commit"

var ErrNoCommitProposal = ErrNoWorkflowCommitProposal

type CommitRequest = WorkflowCommitRequest

type commitAction struct {
	Checkout             CommitCheckout         `json:"checkout"`
	SourceFinish         string                 `json:"source_finish"`
	ReviewSession        string                 `json:"review_session"`
	ReviewFingerprint    string                 `json:"review_fingerprint"`
	Findings             session.ReviewFindings `json:"advisory_findings"`
	Patch                string                 `json:"attributable_patch"`
	Attribution          string                 `json:"attribution_digest"`
	Tree                 string                 `json:"candidate_tree"`
	Message              string                 `json:"message"`
	CheckoutVerification string                 `json:"historical_checkout_verification"`
	Checks               []session.HandoffCheck `json:"historical_checkout_checks,omitempty"`
	TreeVerification     string                 `json:"candidate_tree_verification"`
}

type CommitOutcome struct {
	Commit string `json:"commit,omitempty"`
	Error  string `json:"error,omitempty"`
}

// CommitProposal is intentionally separate from agent tools. Reviewing or
// inspecting a proposal cannot run it, and its approval has no remote scope.
func CommitProposal(ctx context.Context, req CommitRequest, deps Dependencies) (Gate, error) {
	var gate Gate
	if req.SessionID == "" {
		return gate, errors.New("provide an implementation session ID")
	}
	workspace, err := deps.CanonicalWorkspace(req.Workspace)
	if err != nil {
		return gate, err
	}
	info, err := deps.InspectWorkspace(workspace)
	if err != nil {
		return gate, err
	}
	if req.Operation == "status" {
		header, gates, err := deps.Git.InspectGates(req.SessionID, info)
		if err != nil {
			return gate, err
		}
		if err := deps.VerifyWorkspace(header, workspace, info); err != nil {
			return gate, err
		}
		gate = latestCommitGate(gates)
		if gate.ID == "" {
			return gate, ErrNoCommitProposal
		}
		return gate, nil
	}
	log, err := deps.OpenJournal(req.SessionID, info)
	if err != nil {
		return gate, err
	}
	defer log.Close()
	return commitProposalHeld(ctx, req, deps, workspace, info, log)
}

// commitProposalHeld is shared by CLI journal acquisition and a presentation
// already holding the single-controller journal. Neither path bypasses Git,
// review evidence, mutation leases, freshness or durable publication checks.
func commitProposalHeld(ctx context.Context, req CommitRequest, deps Dependencies, workspace string, info WorkspaceIdentity, log Journal) (Gate, error) {
	var gate Gate
	if err := ctx.Err(); err != nil {
		return gate, err
	}
	if err := deps.VerifyWorkspace(log.Metadata(), workspace, info); err != nil {
		return gate, err
	}
	if !log.Metadata().GitBacked {
		return gate, errors.New("commit proposals require a session started in a Git checkout")
	}
	gates, err := log.Gates()
	if err != nil {
		return gate, err
	}
	gate = latestCommitGate(gates)
	var previous commitAction
	switch req.Operation {
	case "propose":
		if gate.ID != "" && gate.Status != session.GateRejected && gate.Status != session.GateExpired {
			var result CommitOutcome
			if gate.Status != session.GateFinished || json.Unmarshal(gate.Outcome, &result) != nil || result.Error == "" || result.Commit != "" {
				return gate, fmt.Errorf("this work unit already has a commit gate: %s", gate.Status)
			}
		}
		req.Message = strings.TrimSpace(req.Message)
		if req.ReviewID == "" || req.Message == "" || len(req.Message) > 8192 || !utf8.ValidString(req.Message) || strings.ContainsRune(req.Message, 0) {
			return gate, errors.New("provide a review session and a nonempty UTF-8 commit message of at most 8192 bytes")
		}
		req.Message += "\n"
	case "approve", "reject":
		if gate.ID == "" || req.Fingerprint != gate.Fingerprint {
			return gate, errors.New("commit proposal or fingerprint does not match")
		}
		if gate.Status != session.GatePending && !(req.Operation == "approve" && gate.Status == session.GateApproved) {
			return gate, fmt.Errorf("commit gate is %s; it will not run", gate.Status)
		}
		if req.Operation == "reject" {
			if err := log.DecideGate(gate.ID, CommitGate, req.Fingerprint, false); err != nil {
				return gate, err
			}
			return log.Gate(gate.ID)
		}
		if err := json.Unmarshal(gate.Action, &previous); err != nil {
			return gate, err
		}
		req.ReviewID, req.Message = previous.ReviewSession, previous.Message
	default:
		return gate, errors.New("invalid commit operation")
	}

	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if req.Operation == "approve" {
		release, err := deps.Git.LockMutation(ctx, info)
		if err != nil {
			return gate, err
		}
		defer release()
	}
	reviewSource, ok := log.(ReviewSource)
	if !ok {
		return gate, errors.New("commit requires held journal review evidence")
	}
	source, inputs, err := PinReviewEvidence(ctx, req.SessionID, reviewSource, deps.Review.RenderPatch)
	if err != nil {
		return gate, err
	}
	review, err := ShowWorkspaceReview(workspace, req.ReviewID, deps)
	if err != nil {
		return gate, err
	}
	pinned := review.Inputs
	if inputs.Patch == "" || pinned.SourceSession != inputs.SourceSession || pinned.SourceFinish != inputs.SourceFinish ||
		pinned.Patch != inputs.Patch || pinned.Verification != inputs.Verification || !sameJSON(pinned.Checks, inputs.Checks) {
		return gate, errors.New("review does not match the current nonempty work unit and its historical evidence")
	}
	checkpoints, err := reviewSource.Checkpoints()
	if err != nil {
		return gate, err
	}
	git := deps.Git.Commit(workspace)
	checkout, err := git.Inspect(ctx)
	if err != nil {
		return gate, err
	}
	if req.Operation == "approve" && previous.Checkout != checkout {
		return gate, errors.New("commit proposal is stale: checkout, base, branch or index changed")
	}
	edits, err := attributableCommitEdits(checkpoints)
	if err != nil {
		return gate, err
	}
	if err := git.ValidateEdits(ctx, checkout, edits); err != nil {
		return gate, err
	}
	digest, err := json.Marshal(edits)
	if err != nil {
		return gate, err
	}
	candidate, err := git.Candidate(ctx, checkout, edits)
	if err != nil {
		return gate, err
	}
	defer candidate.Close()
	verify := func() error {
		current, err := deps.InspectWorkspace(workspace)
		if err != nil || deps.VerifyWorkspace(source, workspace, current) != nil {
			return errors.New("commit proposal is stale: workspace identity changed")
		}
		live, err := git.Inspect(ctx)
		if err != nil || live != checkout {
			return errors.New("commit proposal is stale: checkout, base, branch or index changed")
		}
		return candidate.VerifyFiles()
	}
	if err := verify(); err != nil {
		return gate, err
	}
	action := commitAction{
		Checkout: checkout, SourceFinish: inputs.SourceFinish, ReviewSession: review.SessionID,
		ReviewFingerprint: review.Fingerprint, Findings: review.Findings, Patch: inputs.Patch,
		Attribution: fmt.Sprintf("sha256:%x", sha256.Sum256(digest)), Tree: candidate.Tree(), Message: req.Message,
		CheckoutVerification: inputs.Verification, Checks: inputs.Checks,
		TreeVerification: "No check ran against the exact candidate tree. Historical checkout checks do not verify it.",
	}
	if req.Operation == "propose" {
		return log.RequestGate(inputs.SourceFinish, CommitGate, action, time.Now().Add(30*time.Minute))
	}
	encoded, err := json.Marshal(action)
	if err != nil || !bytes.Equal(encoded, gate.Action) {
		return gate, errors.New("commit proposal is stale: review, attribution, candidate tree or evidence changed")
	}
	if err := publishCommit(ctx, log, gate, action, candidate, verify); err != nil {
		if latest, inspectErr := log.Gate(gate.ID); inspectErr == nil {
			gate = latest
		}
		return gate, err
	}
	return log.Gate(gate.ID)
}

// CheckTicketCheckout refuses a Git workflow before its first writer if the
// selected workspace cannot support the required per-ticket commit boundary.
func CheckTicketCheckout(ctx context.Context, workspace string, deps Dependencies) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := deps.Git.Commit(workspace).Inspect(ctx)
	return err
}

// VerifyTicketCommit checks that a completed receipt still belongs to the
// accepted review and that its commit is reachable from the approved checkout
// and branch. It grants no approval and does not change Git state.
func VerifyTicketCommit(ctx context.Context, workspace, sourceSessionID, reviewSessionID string, deps Dependencies) error {
	workspace, err := deps.CanonicalWorkspace(workspace)
	if err != nil {
		return err
	}
	gate, err := CommitProposal(ctx, CommitRequest{Operation: "status", Workspace: workspace, SessionID: sourceSessionID}, deps)
	if err != nil {
		return err
	}
	var outcome CommitOutcome
	var action commitAction
	if gate.Status != session.GateFinished || json.Unmarshal(gate.Outcome, &outcome) != nil ||
		outcome.Error != "" || !validObjectID(outcome.Commit) || json.Unmarshal(gate.Action, &action) != nil {
		return errors.New("ticket has no successful commit receipt")
	}
	if reviewSessionID == "" || action.ReviewSession != reviewSessionID {
		return errors.New("ticket commit receipt does not match the accepted review session")
	}
	review, err := ShowWorkspaceReview(workspace, reviewSessionID, deps)
	if err != nil {
		return err
	}
	if review.Fingerprint != action.ReviewFingerprint ||
		review.Inputs.SourceSession != sourceSessionID || review.Inputs.SourceFinish != action.SourceFinish {
		return errors.New("ticket commit receipt does not match the accepted review evidence")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	git := deps.Git.Commit(workspace)
	live, err := git.Inspect(ctx)
	approved := action.Checkout
	approved.Base, approved.Index = live.Base, live.Index
	if err != nil || live != approved {
		return errors.New("ticket commit receipt belongs to a different Git checkout or branch")
	}
	raw, err := git.ReadCommit(ctx, outcome.Commit)
	headers, message, delimiter := strings.Cut(raw, "\n\n")
	if err != nil || !delimiter || message != action.Message || !strings.HasPrefix(headers, "tree "+action.Tree+"\nparent "+action.Checkout.Base+"\n") {
		return errors.New("ticket commit object differs from its approved proposal")
	}
	if err := git.IsAncestor(ctx, outcome.Commit, live.Base); err != nil {
		return errors.New("ticket commit is not reachable from the current HEAD")
	}
	if current, err := git.Inspect(ctx); err != nil || current != live {
		return errors.New("ticket checkout changed during receipt verification")
	}
	return nil
}

func latestCommitGate(gates []Gate) Gate {
	for i := len(gates) - 1; i >= 0; i-- {
		if gates[i].Kind == CommitGate {
			return gates[i]
		}
	}
	return Gate{}
}

// publishCommit owns consent and every durable outcome. The callback runs under
// the index lock; Prepare additionally holds the compared HEAD/ref locks until
// Publish returns. Never finish an uncertain publication as a known failure.
func publishCommit(ctx context.Context, log Journal, gate Gate, action commitAction, candidate CommitCandidate, verify func() error) error {
	return candidate.WithLock(ctx, verify, func(tx CommitTransaction) error {
		if gate.Status == session.GatePending {
			if err := log.DecideGate(gate.ID, CommitGate, gate.Fingerprint, true); err != nil {
				return err
			}
		}
		finish, err := log.StartGate(gate.ID, CommitGate, gate.Fingerprint)
		if err != nil {
			return err
		}
		failed := func(err error) error {
			if recordErr := finish(CommitOutcome{Error: err.Error()}); recordErr != nil {
				return errors.Join(err, recordErr)
			}
			return err
		}
		commit, err := tx.Prepare(ctx, action.Message)
		if err != nil {
			return failed(err)
		}
		if err := verify(); err != nil {
			return failed(err)
		}
		if err := tx.Publish(ctx); err != nil {
			if errors.Is(err, ErrCommitPublicationUnknown) {
				return err
			}
			return failed(err)
		}
		return finish(CommitOutcome{Commit: commit})
	})
}

func attributableCommitEdits(checkpoints []session.Checkpoint) ([]CommitEdit, error) {
	var edits []CommitEdit
	for path, change := range session.WorkspaceChanges(checkpoints) {
		if change.Problem != "" {
			return nil, errors.New("cannot commit unknown or ambiguous edits")
		}
		first, last := change.First.Edit, change.Latest.Edit
		if first.Before.Bytes == last.After.Bytes && first.Before.Mode == last.After.Mode {
			continue
		}
		if first.Before.Mode != last.After.Mode {
			return nil, fmt.Errorf("cannot commit %q: unreviewed permission change", path)
		}
		edits = append(edits, CommitEdit{path, first.Before, last.After, last.Parent, string(first.Staged)})
	}
	if len(edits) == 0 {
		return nil, errors.New("no attributable changes to commit")
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].Path < edits[j].Path })
	return edits, nil
}

func validObjectID(id string) bool {
	return (len(id) == 40 || len(id) == 64) && strings.Trim(id, "0123456789abcdef") == ""
}

func sameJSON(a, b any) bool {
	x, xErr := json.Marshal(a)
	y, yErr := json.Marshal(b)
	return xErr == nil && yErr == nil && bytes.Equal(x, y)
}
