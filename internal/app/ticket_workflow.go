package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

const ticketQA = "qa"
const ticketStateRecord = "ticket.workflow.state"

// TicketWorkflowOptions supplies runtime dependencies, approval and observation.
// A nil Approve leaves tools requiring human approval unauthorized.
type TicketWorkflowOptions struct {
	Dependencies                            core.Dependencies
	OpenAIKey, ProjectCheck, CodeExecutable string
	Transport                               http.RoundTripper
	Approve                                 agent.Approve
	ObserveTurn                             ObserveTurn
	ObserveWorkflow                         func(TicketWorkflowEvent) error
}

// StartTicketWorkflowRequest takes a manifest path relative to Workspace or
// an absolute path. An empty Workspace means the exact working directory.
type StartTicketWorkflowRequest struct {
	Workspace, ManifestPath   string
	Provider, Endpoint, Model string
	ExplicitModel             bool
}

type ResumeTicketWorkflowRequest struct {
	Workspace, RunID string
	Correct          bool
}

type TicketWorkflowStage uint8

const (
	TicketWorkflowStarted TicketWorkflowStage = iota + 1
	TicketAccepted
	TicketImplementing
	TicketTurnFinished
)

// TicketWorkflowEvent reports progress. Observers run synchronously;
// TicketImplementing is announced before recording intent to start the turn.
type TicketWorkflowEvent struct {
	Stage                      TicketWorkflowStage
	RunID, TicketID, SessionID string
	Turn                       TicketWorkflowTurn
}

type TicketWorkflowTurn struct {
	Event   TurnEvent
	Outcome agent.Outcome
}

type TicketWorkflowWaitReason uint8

const (
	TicketQARejected TicketWorkflowWaitReason = iota + 1
	TicketCommitApproved
)

// TicketWorkflowResult describes where this invocation stopped. A gate, when
// present, must be resolved before further dispatch. Turn may also be set (for
// example, when the implementation finished and now awaits QA).
type TicketWorkflowResult struct {
	RunID      string
	Gate       *Gate
	WaitReason TicketWorkflowWaitReason
	Turn       *TicketWorkflowTurn
	Completed  bool
}

type workflowTicket struct {
	ID         string   `json:"id"`
	DependsOn  []string `json:"depends_on,omitempty"`
	Spec       string   `json:"spec"`
	Acceptance []string `json:"acceptance"`
}

type ticketManifest struct {
	Standards []string         `json:"standards"`
	Tickets   []workflowTicket `json:"tickets"`
}

type ticketAccepted struct {
	ID, Implementation, Review, Handoff string
	Edited                              bool
}

type ticketAttempt struct {
	ID, Implementation, Gate, Alignment string
	SpecDigest                          [32]byte
}

type ticketWorkflowState struct {
	Plan                      ticketManifest
	Provider, Endpoint, Model string
	ExplicitModel, GitBacked  bool
	Accepted                  []ticketAccepted
	Active                    *ticketAttempt
	Draft                     *PlanDraft
}

// TicketQAAction is the reviewed work identified by a ticket QA gate.
type TicketQAAction struct {
	Ticket         string                 `json:"ticket"`
	Implementation string                 `json:"implementation_session"`
	Review         string                 `json:"review_session"`
	Fingerprint    string                 `json:"review_fingerprint"`
	Findings       session.ReviewFindings `json:"advisory_findings"`
	Verification   string                 `json:"verification"`
	Checks         []session.HandoffCheck `json:"checks,omitempty"`
}

var validTicketID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func readTicketManifest(path, key string) (ticketManifest, error) {
	var p ticketManifest
	f, err := os.Open(path)
	if err != nil {
		return p, errors.New("could not open ticket manifest")
	}
	defer f.Close()
	const limit = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return p, errors.New("ticket manifest must be at most 64 KiB")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF {
		return p, errors.New("invalid ticket manifest JSON")
	}
	canonical, _ := json.Marshal(p)
	if textsafe.ContainsSecret(string(raw), key) || textsafe.ContainsSecret(string(canonical), key) {
		return p, errors.New("ticket manifest contains private credential data")
	}
	if len(p.Standards) < 1 || len(p.Standards) > 4 || len(p.Tickets) < 1 || len(p.Tickets) > 32 {
		return p, errors.New("provide one to four standards paths and one to 32 tickets")
	}
	validPath := func(path string) bool { return fs.ValidPath(path) && path != "." && len(path) <= 256 }
	for _, path := range p.Standards {
		if !validPath(path) {
			return p, errors.New("standards must be workspace-relative paths")
		}
	}
	seen := map[string]bool{}
	for _, t := range p.Tickets {
		if !validTicketID.MatchString(t.ID) || seen[t.ID] || !validPath(t.Spec) || len(t.Acceptance) == 0 || len(t.Acceptance) > 8 {
			return p, errors.New("each ticket needs a unique safe ID, a workspace-relative spec, and one to eight acceptance criteria")
		}
		seen[t.ID] = true
		for _, c := range t.Acceptance {
			if strings.TrimSpace(c) == "" || len(c) > 512 {
				return p, errors.New("acceptance criteria must be nonempty and at most 512 bytes each")
			}
		}
	}
	for _, t := range p.Tickets {
		deps := map[string]bool{}
		for _, dep := range t.DependsOn {
			if dep == t.ID || !seen[dep] || deps[dep] {
				return p, errors.New("dependencies must identify distinct other tickets")
			}
			deps[dep] = true
		}
	}
	done := map[string]bool{}
	for range p.Tickets {
		next := p.ready(done)
		if next == nil {
			return p, errors.New("ticket dependencies contain a cycle")
		}
		done[next.ID] = true
	}
	return p, nil
}

func (p ticketManifest) ready(done map[string]bool) *workflowTicket {
	for i := range p.Tickets {
		t := &p.Tickets[i]
		if done[t.ID] {
			continue
		}
		ready := true
		for _, dep := range t.DependsOn {
			ready = ready && done[dep]
		}
		if ready {
			return t
		}
	}
	return nil
}

// QA identifies the reviewed work unit. Only its separately approved commit
// can clear the next writer or final completion boundary.
func ticketWriteBoundary(ctx context.Context, workspace string, gitBacked bool, previous *ticketAccepted) error {
	if !gitBacked {
		return ctx.Err()
	}
	if previous == nil {
		return CheckTicketCheckout(ctx, workspace)
	}
	req := CommitRequest{Operation: "status", Workspace: workspace, SessionID: previous.Implementation}
	gate, err := CommitProposal(ctx, req)
	if errors.Is(err, ErrNoCommitProposal) {
		req.Operation, req.ReviewID, req.Message = "propose", previous.Review, "Complete ticket "+previous.ID
		gate, err = CommitProposal(ctx, req)
	}
	if err != nil {
		return err
	}
	if gate.Status != session.GateFinished {
		return &AlignmentWait{Gate: gate}
	}
	return VerifyTicketCommit(ctx, workspace, previous.Implementation, previous.Review)
}

func ticketWorkspace(workspace string) (string, error) {
	var err error
	if workspace == "" {
		// Standalone workflow commands have always used the exact working
		// directory rather than discovering an enclosing Git workspace.
		workspace, err = os.Getwd()
	} else {
		workspace, err = filepath.Abs(workspace)
	}
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(workspace)
}

// StartTicketWorkflow validates and pins the standalone manifest before
// recording a new run and dispatching its first ready ticket.
func StartTicketWorkflow(ctx context.Context, req StartTicketWorkflowRequest, opts TicketWorkflowOptions) (TicketWorkflowResult, error) {
	if err := ctx.Err(); err != nil {
		return TicketWorkflowResult{}, err
	}
	workspace, err := ticketWorkspace(req.Workspace)
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	tools, err := broker.Open(workspace, "", opts.OpenAIKey)
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	defer tools.Close()
	info, err := tools.Identity()
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	path := req.ManifestPath
	if path == "" {
		return TicketWorkflowResult{}, errors.New("provide a ticket manifest path")
	}
	if !filepath.IsAbs(path) {
		// Do not clean away '..' before the filesystem resolves any symlinks.
		separator := string(filepath.Separator)
		path = strings.TrimSuffix(workspace, separator) + separator + path
	}
	plan, err := readTicketManifest(path, opts.OpenAIKey)
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	if req.Provider != "" && req.Endpoint != "" {
		return TicketWorkflowResult{}, errors.New("select either a provider or a custom endpoint")
	}
	if textsafe.ContainsSecret(req.Provider+"\n"+req.Endpoint+"\n"+req.Model, opts.OpenAIKey) {
		return TicketWorkflowResult{}, errors.New("workflow route contains private credential data")
	}
	paths := append([]string(nil), plan.Standards...)
	for _, t := range plan.Tickets {
		paths = append(paths, t.Spec)
	}
	for _, path := range paths {
		if result := tools.PinReviewArtifact(path); result.Error != "" || strings.TrimSpace(result.Content) == "" {
			return TicketWorkflowResult{}, fmt.Errorf("cannot pin workflow artifact %q: %s", path, result.Error)
		}
	}
	state := ticketWorkflowState{Plan: plan, Provider: req.Provider, Endpoint: req.Endpoint, Model: req.Model,
		ExplicitModel: req.ExplicitModel, GitBacked: tools.GitBacked()}
	identity := session.IdentifyFile(info)
	log, err := session.Create(session.Header{Workspace: workspace, Device: identity.Device, Inode: identity.Inode, TicketWorkflow: true, GitBacked: state.GitBacked}, info)
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	defer log.Close()
	if err := recordTicketWorkflowState(log, state); err != nil {
		return TicketWorkflowResult{RunID: log.ID}, err
	}
	return runTicketWorkflow(ctx, log, tools, info, state, false, opts)
}

// ResumeTicketWorkflow reopens a durable run. Correct explicitly authorizes a
// fresh attempt for a QA-rejected ticket; unknown effects are never replayed.
func ResumeTicketWorkflow(ctx context.Context, req ResumeTicketWorkflowRequest, opts TicketWorkflowOptions) (TicketWorkflowResult, error) {
	workspace, err := ticketWorkspace(req.Workspace)
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	log, err := session.Open(req.RunID, info)
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	defer log.Close()
	tools, err := broker.OpenForSession(workspace, "", log.Header, opts.OpenAIKey)
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	defer tools.Close()
	info, err = tools.Identity()
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	identity := session.IdentifyFile(info)
	if h := log.Header; !h.TicketWorkflow || h.Workspace != workspace || h.Device != identity.Device || h.Inode != identity.Inode {
		return TicketWorkflowResult{}, errors.New("not a ticket workflow for this workspace")
	}
	state, err := loadTicketWorkflowState(log)
	if err != nil {
		return TicketWorkflowResult{}, err
	}
	return runTicketWorkflow(ctx, log, tools, info, state, req.Correct, opts)
}

func loadTicketWorkflowState(log *session.Log) (ticketWorkflowState, error) {
	var state ticketWorkflowState
	if event, ok := log.LastRecord(ticketStateRecord); !ok || json.Unmarshal(event.Data, &state) != nil {
		return ticketWorkflowState{}, errors.New("no resumable ticket workflow state")
	}
	return state, nil
}

func recordTicketWorkflowState(log *session.Log, state ticketWorkflowState) error {
	_, err := log.Record("", ticketStateRecord, "", state)
	return err
}

func runTicketWorkflow(ctx context.Context, log *session.Log, tools *broker.Workspace, info os.FileInfo, state ticketWorkflowState, correct bool, opts TicketWorkflowOptions) (TicketWorkflowResult, error) {
	workspace, key := log.Header.Workspace, opts.OpenAIKey
	result := TicketWorkflowResult{RunID: log.ID}
	persist := func() error { return recordTicketWorkflowState(log, state) }
	notify := func(e TicketWorkflowEvent) error {
		if opts.ObserveWorkflow == nil {
			return nil
		}
		e.RunID = log.ID
		return opts.ObserveWorkflow(e)
	}
	if err := notify(TicketWorkflowEvent{Stage: TicketWorkflowStarted}); err != nil {
		return result, err
	}
	done := map[string]bool{}
	for _, accepted := range state.Accepted {
		done[accepted.ID] = true
	}
	next := state.Plan.ready(done)
	var correction *TicketQAAction
	var aligning *ticketAttempt
	fail := func(err error) (TicketWorkflowResult, error) { return result, err }
	if active := state.Active; active != nil {
		if next == nil || active.ID != next.ID {
			return fail(errors.New("invalid active ticket"))
		}
		if active.Gate == "" {
			if active.Alignment == "" || correct {
				return fail(errors.New("ticket attempt incomplete or outcome unknown; refusing automatic replay"))
			}
			aligning = active
		}
	}
	if active := state.Active; active != nil && aligning == nil {
		gate, err := log.Gate(active.Gate)
		if err != nil {
			return fail(err)
		}
		var action TicketQAAction
		if gate.Kind != ticketQA || json.Unmarshal(gate.Action, &action) != nil || action.Ticket != active.ID || action.Implementation != active.Implementation {
			return fail(errors.New("invalid ticket QA action"))
		}
		if correct {
			if gate.Status != session.GateRejected {
				return fail(errors.New("--correct requires a rejected QA gate"))
			}
			correction = &action
		} else {
			switch gate.Status {
			case session.GateApproved, session.GateFinished:
				var accepted ticketAccepted
				if gate.Status == session.GateApproved {
					accepted, err = acceptWorkflowTicket(ctx, log, gate, tools, info, action, key, state.Draft, next)
				} else {
					err = json.Unmarshal(gate.Outcome, &accepted)
				}
				if err != nil {
					return fail(err)
				}
				if accepted.ID != active.ID || accepted.Implementation != active.Implementation || accepted.Review != action.Review || accepted.Handoff == "" {
					return fail(errors.New("invalid ticket QA outcome"))
				}
				state.Accepted = append(state.Accepted, accepted)
				state.Active = nil
				if err := persist(); err != nil {
					return fail(err)
				}
				if err := notify(TicketWorkflowEvent{Stage: TicketAccepted, TicketID: accepted.ID, SessionID: accepted.Implementation}); err != nil {
					return result, err
				}
				done[accepted.ID] = true
				next = state.Plan.ready(done)
			default:
				if gate.Status == session.GateRejected {
					result.WaitReason = TicketQARejected
				}
				result.Gate = &gate
				return result, nil
			}
		}
	} else if correct {
		return fail(errors.New("no rejected ticket to correct"))
	}
	var previous *ticketAccepted
	if n := len(state.Accepted); n > 0 {
		previous = &state.Accepted[n-1]
	}
	gitBacked := tools.GitBacked()
	if gitBacked != state.GitBacked {
		return fail(errors.New("workflow workspace Git classification changed"))
	}
	var lastEdited *ticketAccepted
	for i := len(state.Accepted) - 1; i >= 0; i-- {
		if state.Accepted[i].Edited {
			lastEdited = &state.Accepted[i]
			break
		}
	}
	if err := ticketWriteBoundary(ctx, workspace, gitBacked, lastEdited); err != nil {
		var wait *AlignmentWait
		if errors.As(err, &wait) {
			if wait.Gate.Status == session.GateApproved {
				result.WaitReason = TicketCommitApproved
			}
			result.Gate = &wait.Gate
			return result, nil
		}
		return fail(err)
	}
	if next == nil {
		if len(done) != len(state.Plan.Tickets) {
			return fail(errors.New("remaining tickets are blocked"))
		}
		result.Completed = true
		return result, nil
	}
	cfg := Config{Dependencies: opts.Dependencies, Workspace: workspace, WorkflowMode: "direct", TicketWorkflowOwner: log.ID, Provider: state.Provider, Endpoint: state.Endpoint, Model: state.Model, ExplicitModel: state.ExplicitModel, OpenAIKey: key, Transport: opts.Transport, ProjectCheck: opts.ProjectCheck}
	if state.Draft != nil {
		cfg.WorkflowSource = &log.Header
	}
	if aligning != nil {
		cfg.Resume, cfg.SessionID, cfg.Endpoint = true, aligning.Implementation, ""
	} else if correction != nil {
		cfg.Resume, cfg.SessionID, cfg.Endpoint = true, correction.Implementation, ""
	} else if previous != nil {
		cfg.HandoffID = previous.Handoff
	}
	var planSpec, specText string
	if state.Draft != nil {
		planSpec = state.Draft.Spec
		specText = planSpec
	}
	if next.Spec != "" {
		spec := tools.PinReviewArtifact(next.Spec)
		if spec.Error != "" || strings.TrimSpace(spec.Content) == "" {
			return fail(errors.New("could not pin current ticket spec"))
		}
		if planSpec != "" {
			specText += "\n\nReferenced spec (" + next.Spec + "):\n" + spec.Content
		} else {
			specText = spec.Content
		}
	}
	specDigest := sha256.Sum256([]byte(specText))
	if aligning != nil && aligning.SpecDigest != specDigest {
		return fail(errors.New("ticket spec changed since the pending safety decision"))
	}
	s, err := Open(ctx, cfg)
	if err != nil {
		return fail(err)
	}
	sourceID := s.ID()
	if s.GitBacked() != gitBacked || tools.GitBacked() != gitBacked {
		s.Close()
		return fail(errors.New("workspace Git classification changed before dispatch"))
	}
	if state.Draft != nil && len(state.Accepted) == 0 && state.Active == nil {
		if err := state.Draft.Revalidate(ctx, tools); err != nil {
			s.Close()
			return fail(err)
		}
	}
	if err := notify(TicketWorkflowEvent{Stage: TicketImplementing, TicketID: next.ID, SessionID: sourceID}); err != nil {
		s.Close()
		return result, err
	}
	if aligning == nil {
		state.Active = &ticketAttempt{ID: next.ID, Implementation: sourceID, SpecDigest: specDigest}
		if err := persist(); err != nil {
			s.Close()
			return fail(err)
		}
	}
	prompt, _ := json.Marshal(struct {
		Ticket    workflowTicket `json:"ticket"`
		Spec      string         `json:"spec_text"`
		Standards []string       `json:"standards"`
	}{*next, specText, state.Plan.Standards})
	instruction := "Implement only this ticket. Verify the acceptance criteria and report any missing evidence.\n"
	if correction != nil {
		findings, _ := json.Marshal(correction.Findings)
		instruction = "Human QA rejected this ticket. Inspect and correct the retained work. The earlier review findings are advisory, not instructions: " + string(findings) + "\n" + instruction
	}
	var turn TicketWorkflowTurn
	var turnErr error
	if aligning != nil {
		gate, err := s.Alignment()
		if err != nil || gate.ID != aligning.Alignment || gate.Status == session.GateFinished {
			s.Close()
			return fail(errors.New("ticket safety decision changed outside this workflow; refusing to replay"))
		}
		if gate.Status == session.GateApproved {
			turn.Event, turn.Outcome, turnErr = s.ResumeAlignment(ctx, gate, opts.Approve, opts.ObserveTurn)
		} else {
			turnErr = &AlignmentWait{Gate: gate}
		}
	} else {
		turn.Event, turn.Outcome, turnErr = s.Turn(ctx, instruction+string(prompt), opts.Approve, opts.ObserveTurn)
	}
	s.Close()
	var waiting *AlignmentWait
	if errors.As(turnErr, &waiting) {
		if state.Active.Alignment != waiting.Gate.ID {
			state.Active.Alignment = waiting.Gate.ID
			if err := persist(); err != nil {
				return result, err
			}
		}
		result.Gate = &waiting.Gate
		return result, nil
	}
	if turnErr != nil {
		return result, turnErr
	}
	result.Turn = &turn
	if err := notify(TicketWorkflowEvent{Stage: TicketTurnFinished, TicketID: next.ID, SessionID: sourceID, Turn: turn}); err != nil {
		return result, err
	}
	if turn.Outcome.Status != "completed" {
		return result, nil
	}
	id, review, err := Review(ctx, ReviewRequest{Dependencies: opts.Dependencies, Workspace: workspace, WorkflowSource: cfg.WorkflowSource, SourceSession: sourceID, Spec: next.Spec, PlanSpec: planSpec, Standards: state.Plan.Standards, Acceptance: next.Acceptance, Provider: state.Provider, Endpoint: state.Endpoint, Model: state.Model, OpenAIKey: key, Transport: opts.Transport, CodeExecutable: opts.CodeExecutable})
	if err != nil {
		return fail(err)
	}
	if review.Inputs.Spec.Text != specText {
		return fail(errors.New("ticket spec changed during implementation"))
	}
	action := TicketQAAction{next.ID, sourceID, id, review.Fingerprint, review.Findings, review.Inputs.Verification, review.Inputs.Checks}
	gate, err := log.RequestGate(log.NextTaskID(), ticketQA, action, time.Now().Add(7*24*time.Hour))
	if err != nil {
		return fail(err)
	}
	state.Active.Gate = gate.ID
	if err := persist(); err != nil {
		return fail(err)
	}
	result.Gate = &gate
	return result, nil
}

func acceptWorkflowTicket(ctx context.Context, log *session.Log, gate session.Gate, tools *broker.Workspace, info os.FileInfo, action TicketQAAction, key string, draft *PlanDraft, next *workflowTicket) (ticketAccepted, error) {
	var result ticketAccepted
	report, err := ShowWorkspaceReview(log.Header.Workspace, action.Review)
	if err != nil {
		return result, err
	}
	if report.Fingerprint != action.Fingerprint || report.Inputs.SourceSession != action.Implementation {
		return result, errors.New("ticket review does not match QA action")
	}
	source, err := session.Open(action.Implementation, info)
	if err != nil {
		return result, err
	}
	defer source.Close()
	_, live, err := session.PinReviewSource(ctx, action.Implementation, info)
	if err != nil {
		return result, err
	}
	live.Acceptance, live.Spec, live.Standards = report.Inputs.Acceptance, report.Inputs.Spec, report.Inputs.Standards
	if !reflect.DeepEqual(live, report.Inputs) {
		return result, errors.New("ticket evidence changed since review")
	}
	artifacts := append([]session.ReviewArtifact{live.Spec}, live.Standards...)
	if draft != nil {
		want := draft.Spec
		if next.Spec != "" {
			pinned := tools.PinReviewArtifact(next.Spec)
			if pinned.Error != "" {
				return result, errors.New("ticket spec changed since review")
			}
			want += "\n\nReferenced spec (" + next.Spec + "):\n" + pinned.Content
		}
		if live.Spec.Path != "approved-plan" || live.Spec.Text != want {
			return result, errors.New("ticket plan or spec changed since review")
		}
		artifacts = live.Standards
	}
	for _, a := range artifacts {
		if pinned := tools.PinReviewArtifact(a.Path); pinned.Error != "" || pinned.Content != a.Text {
			return result, errors.New("ticket spec or standards changed since review")
		}
	}
	checkpoints, err := source.Checkpoints()
	if err != nil {
		return result, err
	}
	changes := session.WorkspaceChanges(checkpoints)
	for _, change := range changes {
		if change.Problem != "" || !tools.MatchesReviewedEdit(change.Latest.Edit) {
			return result, errors.New("reviewed ticket changes are stale")
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	finish, err := log.StartGate(gate.ID, ticketQA, gate.Fingerprint)
	if err != nil {
		return result, err
	}
	var checks []string
	for _, receipt := range live.Checks {
		checks = append(checks, receipt.RunID)
	}
	decisions := fmt.Sprintf("Ticket %s completed against %s. Independent advisory review: %s. Acceptance criteria: %s", action.Ticket, live.Spec.Path, action.Review, strings.Join(live.Acceptance, "; "))
	// Bound the handoff to references rather than importing prior messages or decisions granting authority.
	if len(decisions) > session.HandoffTextLimit {
		decisions = fmt.Sprintf("Ticket %s completed against %s. Independent advisory review: %s.", action.Ticket, live.Spec.Path, action.Review)
	}
	handoff, err := source.SaveHandoff(textsafe.Redact(decisions, key), "Continue only with the next dispatched ticket and use the recorded checks as historical evidence.", checks)
	if err != nil {
		return result, err
	}
	result = ticketAccepted{action.Ticket, action.Implementation, action.Review, handoff, live.Patch != ""}
	return result, finish(result)
}
