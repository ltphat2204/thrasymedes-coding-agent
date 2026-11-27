package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	core "thrasymedes/internal/usecase/session"
)

const CommitGate = "commit"

var ErrNoCommitProposal = core.ErrNoWorkflowCommitProposal

// Git policy remains transitional until ticket 06, behind the explicit
// workflow commit port selected by the executable.
type CommitRequest = core.WorkflowCommitRequest

type commitAction struct {
	Checkout             commitCheckout         `json:"checkout"`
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
func CommitProposal(ctx context.Context, req CommitRequest) (Gate, error) {
	var gate session.Gate
	if req.SessionID == "" {
		return gate, errors.New("provide an implementation session ID")
	}
	workspace, err := canonicalWorkspace(req.Workspace)
	if err != nil {
		return gate, err
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return gate, err
	}
	if req.Operation == "status" {
		header, gates, err := session.InspectGates(req.SessionID, info)
		if err != nil {
			return gate, err
		}
		if err := checkWorkspace(header, workspace, info); err != nil {
			return gate, err
		}
		gate = latestCommitGate(gates)
		if gate.ID == "" {
			return gate, ErrNoCommitProposal
		}
		return gate, nil
	}
	log, err := session.Open(req.SessionID, info)
	if err != nil {
		return gate, err
	}
	defer log.Close()
	if err := checkWorkspace(log.Header, workspace, info); err != nil {
		return gate, err
	}
	if !log.Header.GitBacked {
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
		release, err := broker.LockWorkspaceMutation(ctx, workspace, info)
		if err != nil {
			return gate, err
		}
		defer release()
	}
	source, inputs, err := session.PinReviewSource(ctx, req.SessionID, info)
	if err != nil {
		return gate, err
	}
	reviewHeader, review, err := session.InspectReview(req.ReviewID, info)
	if err != nil {
		return gate, err
	}
	if err := checkWorkspace(reviewHeader, workspace, info); err != nil {
		return gate, err
	}
	pinned := review.Inputs
	if inputs.Patch == "" || pinned.SourceSession != inputs.SourceSession || pinned.SourceFinish != inputs.SourceFinish ||
		pinned.Patch != inputs.Patch || pinned.Verification != inputs.Verification || !sameJSON(pinned.Checks, inputs.Checks) {
		return gate, errors.New("review does not match the current nonempty work unit and its historical evidence")
	}
	checkpoints, err := log.Checkpoints()
	if err != nil {
		return gate, err
	}
	git := commitGit{workspace: workspace}
	checkout, index, err := git.inspect(ctx)
	if err != nil {
		return gate, err
	}
	if req.Operation == "approve" && previous.Checkout != checkout {
		return gate, errors.New("commit proposal is stale: checkout, base, branch or index changed")
	}
	edits, err := git.attributableEdits(ctx, checkout, checkpoints)
	if err != nil {
		return gate, err
	}
	digest, err := json.Marshal(edits)
	if err != nil {
		return gate, err
	}
	candidate, err := git.candidate(ctx, checkout, index, edits)
	if err != nil {
		return gate, err
	}
	defer os.RemoveAll(candidate.dir)
	verify := func() error {
		current, err := os.Stat(workspace)
		if err != nil || checkWorkspace(source, workspace, current) != nil {
			return errors.New("commit proposal is stale: workspace identity changed")
		}
		live, _, err := git.inspect(ctx)
		if err != nil || live != checkout {
			return errors.New("commit proposal is stale: checkout, base, branch or index changed")
		}
		return verifyCommitFiles(workspace, edits)
	}
	if err := verify(); err != nil {
		return gate, err
	}
	action := commitAction{
		Checkout: checkout, SourceFinish: inputs.SourceFinish, ReviewSession: review.SessionID,
		ReviewFingerprint: review.Fingerprint, Findings: review.Findings, Patch: inputs.Patch,
		Attribution: fmt.Sprintf("sha256:%x", sha256.Sum256(digest)), Tree: candidate.tree, Message: req.Message,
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
	if err := git.publishCommit(ctx, log, gate, action, candidate, verify); err != nil {
		if latest, inspectErr := log.Gate(gate.ID); inspectErr == nil {
			gate = latest
		}
		return gate, err
	}
	return log.Gate(gate.ID)
}

// CheckTicketCheckout refuses a Git workflow before its first writer if the
// selected workspace cannot support the required per-ticket commit boundary.
func CheckTicketCheckout(ctx context.Context, workspace string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, _, err := (commitGit{workspace: workspace}).inspect(ctx)
	return err
}

// VerifyTicketCommit checks that a completed receipt still belongs to the
// accepted review and that its commit is reachable from the approved checkout
// and branch. It grants no approval and does not change Git state.
func VerifyTicketCommit(ctx context.Context, workspace, sourceSessionID, reviewSessionID string) error {
	workspace, err := canonicalWorkspace(workspace)
	if err != nil {
		return err
	}
	gate, err := CommitProposal(ctx, CommitRequest{Operation: "status", Workspace: workspace, SessionID: sourceSessionID})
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
	info, err := os.Stat(workspace)
	if err != nil {
		return err
	}
	header, review, err := session.InspectReview(reviewSessionID, info)
	if err != nil {
		return err
	}
	if checkWorkspace(header, workspace, info) != nil || review.Fingerprint != action.ReviewFingerprint ||
		review.Inputs.SourceSession != sourceSessionID || review.Inputs.SourceFinish != action.SourceFinish {
		return errors.New("ticket commit receipt does not match the accepted review evidence")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	git := commitGit{workspace: workspace}
	live, _, err := git.inspect(ctx)
	approved := action.Checkout
	approved.Base, approved.Index = live.Base, live.Index
	if err != nil || live != approved {
		return errors.New("ticket commit receipt belongs to a different Git checkout or branch")
	}
	raw, err := git.run(ctx, nil, "", "cat-file", "commit", outcome.Commit)
	headers, message, delimiter := strings.Cut(raw, "\n\n")
	if err != nil || !delimiter || message != action.Message || !strings.HasPrefix(headers, "tree "+action.Tree+"\nparent "+action.Checkout.Base+"\n") {
		return errors.New("ticket commit object differs from its approved proposal")
	}
	if _, err := git.run(ctx, nil, "", "merge-base", "--is-ancestor", outcome.Commit, live.Base); err != nil {
		return errors.New("ticket commit is not reachable from the current HEAD")
	}
	if current, _, err := git.inspect(ctx); err != nil || current != live {
		return errors.New("ticket checkout changed during receipt verification")
	}
	return nil
}

func latestCommitGate(gates []session.Gate) session.Gate {
	for i := len(gates) - 1; i >= 0; i-- {
		if gates[i].Kind == CommitGate {
			return gates[i]
		}
	}
	return session.Gate{}
}

func sameJSON(a, b any) bool {
	x, xErr := json.Marshal(a)
	y, yErr := json.Marshal(b)
	return xErr == nil && yErr == nil && bytes.Equal(x, y)
}
