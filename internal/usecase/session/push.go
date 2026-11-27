package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	values "thrasymedes/internal/domain/session"
)

const PushGate = "push"

type CommitReceiptLookup func(context.Context, string, string) (Gate, error)
type PushRequest struct {
	Operation, Workspace, SessionID, GateID, Fingerprint, Branch string
	CommitSessions                                               []string
}

var pushSessionID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func pushOID(s string) bool { return len(s) == 40 && validObjectID(s) }

// PushProposal operates only on the Git push gate; it cannot open a PR.
func PushProposal(ctx context.Context, req PushRequest, deps Dependencies) (Gate, error) {
	switch req.Operation {
	case "status", "propose", "execute":
	default:
		return Gate{}, errors.New("invalid push operation")
	}
	owner := req.SessionID
	if req.Operation != "propose" {
		id, _, ok := strings.Cut(req.GateID, ":")
		if !ok || id == "" || (owner != "" && owner != id) {
			return Gate{}, errors.New("provide a push gate ID from its owning session")
		}
		owner = id
	}
	if owner == "" {
		return Gate{}, errors.New("provide the owning session ID")
	}
	workspace, err := deps.CanonicalWorkspace(req.Workspace)
	if err != nil {
		return Gate{}, err
	}
	info, err := deps.InspectWorkspace(workspace)
	if err != nil {
		return Gate{}, err
	}
	log, err := deps.OpenJournal(owner, info)
	if err != nil {
		return Gate{}, err
	}
	defer log.Close()
	if err := deps.VerifyWorkspace(log.Metadata(), workspace, info); err != nil {
		return Gate{}, err
	}
	if !log.Metadata().GitBacked {
		return Gate{}, errors.New("push proposals require a session started in a Git checkout")
	}
	var stored Gate
	var approved PushAction
	var receipts map[string]string
	branch := req.Branch
	if req.Operation == "propose" {
		if len(req.CommitSessions) == 0 {
			return stored, errors.New("provide reviewed commit sessions")
		}
		receipts, err = pushReceipts(ctx, log, workspace, owner, req.CommitSessions, func(ctx context.Context, workspace, id string) (Gate, error) {
			return CommitProposal(ctx, CommitRequest{Operation: "status", Workspace: workspace, SessionID: id}, deps)
		})
		if err != nil {
			return stored, err
		}
	} else {
		stored, err = log.Gate(req.GateID)
		if err != nil {
			return stored, err
		}
		if stored.Kind != PushGate {
			return Gate{}, errors.New("not a push approval gate")
		}
		if req.Operation == "status" {
			return stored, nil
		}
		if stored.Fingerprint != req.Fingerprint {
			return stored, errors.New("push fingerprint does not match")
		}
		if stored.Status == values.GateUnknown {
			return stored, errors.New("push outcome UNKNOWN; verify the remote independently; this gate cannot be retried")
		}
		if stored.Status != values.GateApproved {
			return stored, fmt.Errorf("push gate is %s", stored.Status)
		}
		if json.Unmarshal(stored.Action, &approved) != nil {
			return stored, errors.New("invalid approved push action")
		}
		branch = approved.Branch
		receipts = make(map[string]string, len(approved.Outgoing))
		for _, commit := range approved.Outgoing {
			receipts[commit.Commit] = commit.Receipt
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if req.Operation == "execute" {
		release, err := deps.Git.LockMutation(ctx, info)
		if err != nil {
			return stored, err
		}
		defer release()
	}
	git, err := deps.Git.Push(ctx, workspace, log.Metadata())
	if err != nil {
		return stored, err
	}
	defer git.Close()
	stale := func(reason string) (Gate, error) {
		if err := log.InvalidateGate(stored.ID, PushGate, stored.Fingerprint, reason); err != nil {
			return stored, err
		}
		updated, err := log.Gate(stored.ID)
		if err != nil {
			return stored, err
		}
		return updated, errors.New(reason)
	}
	live, err := git.Snapshot(ctx, branch)
	if err != nil {
		return stored, err
	}
	if req.Operation == "execute" && (live.Target != approved.Target || live.Branch != approved.Branch || live.SourceBranch != approved.SourceBranch || live.Head != approved.Head) {
		return stale("push destination or source changed; create a new proposal")
	}
	live.Base, err = git.Observe(ctx, live.Target, live.Branch)
	if err != nil {
		return stored, err
	}
	if req.Operation == "execute" && live.Base != approved.Base {
		return stale("remote branch changed; create a new proposal")
	}
	if live.Base != "" {
		if !pushOID(live.Base) {
			return stored, errors.New("invalid remote branch object ID")
		}
		ancestor, err := git.IsAncestor(ctx, live.Base, live.Head)
		if err != nil || !ancestor {
			return stored, errors.New("push would not be a fast-forward")
		}
	}
	outgoing, err := git.Outgoing(ctx, live.Head, live.Base)
	if err != nil {
		return stored, err
	}
	for _, oid := range outgoing {
		if !pushOID(oid) || receipts[oid] == "" {
			return stored, fmt.Errorf("unreviewed outgoing commit %s; refusing push", oid)
		}
		live.Outgoing = append(live.Outgoing, OutgoingCommit{oid, receipts[oid]})
	}
	if len(live.Outgoing) == 0 {
		return stored, errors.New("no outgoing commits")
	}
	if req.Operation == "propose" {
		return log.RequestGate(log.NextTaskID(), PushGate, live, time.Now().Add(30*time.Minute))
	}
	if !reflect.DeepEqual(live, approved) {
		return stale("push action changed; create a new proposal")
	}
	if err := ctx.Err(); err != nil {
		return stored, err
	}
	finish, err := log.StartGate(stored.ID, PushGate, req.Fingerprint)
	if err != nil {
		return stored, err
	}
	stored.Status = values.GateUnknown
	if err := git.Publish(ctx, live); err != nil {
		return stored, fmt.Errorf("push outcome UNKNOWN; verify the remote independently; this gate cannot be retried: %w", err)
	}
	if err := finish(struct {
		Pushed string `json:"pushed"`
	}{live.Head}); err != nil {
		return stored, errors.New("push outcome UNKNOWN; could not journal completion; verify the remote independently")
	}
	return log.Gate(stored.ID)
}

func pushReceipts(ctx context.Context, log Journal, workspace, owner string, ids []string, lookup CommitReceiptLookup) (map[string]string, error) {
	receipts := make(map[string]string, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if !pushSessionID.MatchString(id) || seen[id] {
			return nil, errors.New("provide distinct explicit commit session IDs")
		}
		seen[id] = true
		var gate Gate
		var err error
		if id == owner {
			// The append-locked owner's receipt must use this handle, never reopen it.
			var gates []Gate
			gates, err = log.Gates()
			gate = latestCommitGate(gates)
		} else if lookup != nil {
			gate, err = lookup(ctx, workspace, id)
		} else {
			return nil, errors.New("cross-session commit receipt lookup is not wired")
		}
		var outcome struct {
			Commit string `json:"commit"`
		}
		if err != nil || gate.Kind != CommitGate || gate.Status != values.GateFinished || !strings.HasPrefix(gate.ID, id+":") || json.Unmarshal(gate.Outcome, &outcome) != nil || !pushOID(outcome.Commit) || receipts[outcome.Commit] != "" {
			return nil, fmt.Errorf("session %s does not supply a distinct finished commit receipt", id)
		}
		receipts[outcome.Commit] = gate.ID
	}
	return receipts, nil
}
