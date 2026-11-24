package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
)

const PushGate = "push"

// CommitReceiptLookup returns the commit status gate for a session in workspace.
// The caller must use the commit journal, not a caller-supplied SHA or review.
type CommitReceiptLookup func(ctx context.Context, workspace, sessionID string) (session.Gate, error)

type PushRequest struct {
	Operation, Workspace, SessionID, GateID, Fingerprint, Branch string
	CommitSessions                                               []string
}

type outgoingCommit struct {
	Commit  string `json:"commit"`
	Receipt string `json:"commit_gate"`
}

type pushAction struct {
	Target       string           `json:"target"`
	Branch       string           `json:"branch"`
	SourceBranch string           `json:"source_ref"`
	Head         string           `json:"head"`
	Base         string           `json:"remote_base"` // empty for a new branch
	Outgoing     []outgoingCommit `json:"outgoing"`
}

type pushTransport interface {
	observe(context.Context, pushGit, string, string) (string, error)
	publish(context.Context, pushGit, pushAction) error
}

// PushProposal operates only on the Git push gate; it cannot open a PR.
func PushProposal(ctx context.Context, req PushRequest) (Gate, error) {
	return pushProposal(ctx, req, commitReceiptForPush, githubPush{})
}

func commitReceiptForPush(ctx context.Context, workspace, id string) (session.Gate, error) {
	return CommitProposal(ctx, CommitRequest{Operation: "status", Workspace: workspace, SessionID: id})
}

func pushProposal(ctx context.Context, req PushRequest, lookup CommitReceiptLookup, remote pushTransport) (session.Gate, error) {
	switch req.Operation {
	case "status", "propose", "execute":
	default:
		return session.Gate{}, errors.New("invalid push operation")
	}
	owner := req.SessionID
	if req.Operation != "propose" {
		id, _, ok := strings.Cut(req.GateID, ":")
		if !ok || id == "" || (owner != "" && owner != id) {
			return session.Gate{}, errors.New("provide a push gate ID from its owning session")
		}
		owner = id
	}
	if owner == "" {
		return session.Gate{}, errors.New("provide the owning session ID")
	}
	workspace, err := canonicalWorkspace(req.Workspace)
	if err != nil {
		return session.Gate{}, err
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return session.Gate{}, err
	}
	log, err := session.Open(owner, info)
	if err != nil {
		return session.Gate{}, err
	}
	defer log.Close()
	if err := checkWorkspace(log.Header, workspace, info); err != nil {
		return session.Gate{}, err
	}
	if !log.Header.GitBacked {
		return session.Gate{}, errors.New("push proposals require a session started in a Git checkout")
	}

	var stored session.Gate
	var approved pushAction
	var receipts map[string]string
	branch := req.Branch
	if req.Operation == "propose" {
		if len(req.CommitSessions) == 0 {
			return stored, errors.New("provide reviewed commit sessions")
		}
		receipts, err = pushReceipts(ctx, log, workspace, owner, req.CommitSessions, lookup)
		if err != nil {
			return stored, err
		}
	} else {
		stored, err = log.Gate(req.GateID)
		if err != nil {
			return stored, err
		}
		if stored.Kind != PushGate {
			return session.Gate{}, errors.New("not a push approval gate")
		}
		if req.Operation == "status" {
			return stored, nil
		}
		if stored.Fingerprint != req.Fingerprint {
			return stored, errors.New("push fingerprint does not match")
		}
		if stored.Status == session.GateUnknown {
			return stored, errors.New("push outcome UNKNOWN; verify the remote independently; this gate cannot be retried")
		}
		if stored.Status != session.GateApproved {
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
		release, err := broker.LockWorkspaceMutation(ctx, workspace, info)
		if err != nil {
			return stored, err
		}
		defer release()
	}
	git, err := newPushGit(ctx)
	if err != nil {
		return stored, err
	}
	defer os.RemoveAll(git.dir)
	admin, common := filepath.Join(workspace, ".git"), filepath.Join(workspace, ".git")
	if managed := log.Header.ManagedWorktree; managed != nil {
		admin = managed.GitDir // checkWorkspace verified its registration above.
		common = filepath.Dir(filepath.Dir(admin))
	}
	stale := func(reason string) (session.Gate, error) {
		if err := log.InvalidateGate(stored.ID, PushGate, stored.Fingerprint, reason); err != nil {
			return stored, err
		}
		updated, err := log.Gate(stored.ID)
		if err != nil {
			return stored, err
		}
		return updated, errors.New(reason)
	}
	live, err := git.snapshot(ctx, admin, common, branch)
	if err != nil {
		return stored, err
	}
	if req.Operation == "execute" && (live.Target != approved.Target || live.Branch != approved.Branch || live.SourceBranch != approved.SourceBranch || live.Head != approved.Head) {
		return stale("push destination or source changed; create a new proposal")
	}
	live.Base, err = remote.observe(ctx, git, live.Target, live.Branch)
	if err != nil {
		return stored, err
	}
	if req.Operation == "execute" && live.Base != approved.Base {
		return stale("remote branch changed; create a new proposal")
	}
	live.Outgoing, err = git.outgoing(ctx, live.Head, live.Base, receipts)
	if err != nil {
		return stored, err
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
	stored.Status = session.GateUnknown
	if err := remote.publish(ctx, git, live); err != nil {
		return stored, fmt.Errorf("push outcome UNKNOWN; verify the remote independently; this gate cannot be retried: %w", err)
	}
	if err := finish(struct {
		Pushed string `json:"pushed"`
	}{live.Head}); err != nil {
		return stored, errors.New("push outcome UNKNOWN; could not journal completion; verify the remote independently")
	}
	return log.Gate(stored.ID)
}

func pushReceipts(ctx context.Context, log *session.Log, workspace, owner string, ids []string, lookup CommitReceiptLookup) (map[string]string, error) {
	receipts := make(map[string]string, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if !pushSessionID.MatchString(id) || seen[id] {
			return nil, errors.New("provide distinct explicit commit session IDs")
		}
		seen[id] = true
		var gate session.Gate
		var err error
		if id == owner {
			// Avoid opening the same locked log again. Match the latest commit status.
			var gates []session.Gate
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
		if err != nil || gate.Kind != CommitGate || gate.Status != session.GateFinished || !strings.HasPrefix(gate.ID, id+":") ||
			json.Unmarshal(gate.Outcome, &outcome) != nil || !pushOID(outcome.Commit) || receipts[outcome.Commit] != "" {
			return nil, fmt.Errorf("session %s does not supply a distinct finished commit receipt", id)
		}
		receipts[outcome.Commit] = gate.ID
	}
	return receipts, nil
}
