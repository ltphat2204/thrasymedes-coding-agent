package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/domain/workflow"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

const delegateTool = "delegate"

// DelegationReport is a read-only view of the recorded child session.
type DelegationReport = session.DelegationReport

func DelegationStatus(id string) (DelegationReport, error) {
	return WorkspaceDelegationStatus("", id)
}

// WorkspaceDelegationStatus reads the recorded outcome without resuming the child.
func WorkspaceDelegationStatus(path, id string) (DelegationReport, error) {
	workspace, info, err := reviewWorkspace(path)
	if err != nil {
		return DelegationReport{}, err
	}
	h, report, err := session.InspectDelegation(id, info)
	if err == nil {
		err = checkWorkspace(h, workspace, info)
	}
	return report, err
}

const (
	childTime   = 45 * time.Second
	childModels = 3
	childCalls  = 6
	childOutput = 512
	maxChildren = 4
)

type delegateBroker struct {
	agent.Broker
	parent   *Session
	model    agent.Provider
	task     string
	admitted int
	writers  map[string]bool
}

type assignment struct {
	Assignment string   `json:"assignment"`
	Context    string   `json:"context,omitempty"`
	Paths      []string `json:"paths,omitempty"`
	role       string
	reviewer   *delegatedReview
}

type delegatedReview struct {
	Source     string   `json:"source_session"`
	Spec       string   `json:"spec"`
	Standards  []string `json:"standards"`
	Acceptance []string `json:"acceptance,omitempty"`
}

type delegationRequest struct {
	Explorers []assignment     `json:"explorers"`
	Writer    *assignment      `json:"writer"`
	Reviewer  *delegatedReview `json:"reviewer"`
}

func (d *delegateBroker) Tools() []agent.Tool {
	tools := d.Broker.Tools()
	if d.admitted == maxChildren {
		return tools
	}
	text := map[string]any{"type": "string"}
	explorer := map[string]any{"type": "object", "required": []string{"assignment"}, "additionalProperties": false,
		"properties": map[string]any{"assignment": text, "context": text}}
	writer := map[string]any{"type": "object", "required": []string{"assignment", "paths"}, "additionalProperties": false,
		"properties": map[string]any{"assignment": text, "context": text, "paths": map[string]any{"type": "array", "items": text}}}
	texts := map[string]any{"type": "array", "items": text}
	reviewer := map[string]any{"type": "object", "required": []string{"source_session", "spec", "standards"}, "additionalProperties": false,
		"properties": map[string]any{"source_session": text, "spec": text, "standards": texts, "acceptance": texts}}
	return append(tools, agent.Tool{Name: delegateTool, NonStrict: true,
		Description: "Run up to two independent read-only jobs concurrently (explorers and/or one fresh reviewer of a completed writer's pinned patch), or one writer restricted to named files. All actions finish before you continue; each edit still requires human approval. Send only the assignment and relevant context.",
		Schema: map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
			"explorers": map[string]any{"type": "array", "minItems": 1, "maxItems": 2, "items": explorer}, "writer": writer, "reviewer": reviewer,
		}},
	})
}

func (d *delegateBroker) Invoke(ctx context.Context, call agent.Call, parent string, approve agent.Approve, emit agent.Emit) (agent.Message, bool, error) {
	if call.Name != delegateTool {
		return d.Broker.Invoke(ctx, call, parent, approve, emit)
	}
	finish := func(result agent.ToolResult) (agent.Message, bool, error) {
		msg := agent.Message{Role: "tool", CallID: call.ID, Result: &result}
		_, err := emit("tool.completed", parent, msg)
		return msg, false, err
	}
	request, err := d.parse(call.Arguments)
	if err != nil {
		return finish(agent.ToolResult{Error: err.Error()})
	}
	parent, err = emit("tool.started", parent, call)
	if err != nil {
		return agent.Message{}, false, err
	}
	children := make([]*session.Log, 0, len(request))
	defer func() {
		for _, child := range children {
			_ = child.Close()
		}
	}()
	info, err := d.parent.tools.Identity()
	if err != nil {
		return finish(agent.ToolResult{Error: "could not identify child workspace"})
	}
	header := d.parent.log.Header
	header.DelegationEnabled, header.NPMChecks, header.CheckDigest = false, nil, ""
	for _, job := range request {
		header.PinnedReview = job.role == session.ReviewerChild
		header.Delegated = &session.DelegationScope{Parent: d.parent.ID(), ParentTask: d.task, Mode: job.role, Assignment: job.Assignment, Paths: job.Paths}
		child, err := session.Create(header, info)
		if err != nil {
			return finish(agent.ToolResult{Error: "could not create delegated session"})
		}
		children = append(children, child)
		if _, err := emit("delegation.admitted", parent, child.ID); err != nil {
			return agent.Message{}, false, err
		}
		d.admitted++
	}
	type result struct {
		Session  string `json:"session_id"`
		Evidence string `json:"evidence"`
		agent.Outcome
	}
	results := make([]result, len(children))
	var wait sync.WaitGroup
	deadline := time.Now().Add(childTime)
	for i, child := range children {
		wait.Go(func() {
			ctx, cancel := context.WithDeadline(ctx, deadline)
			defer cancel()
			out, evidence := d.runChild(ctx, child, request[i], approve)
			results[i] = result{child.ID, evidence, out}
		})
	}
	wait.Wait()
	for i, result := range results {
		if request[i].role == session.WriterChild && result.Status == "completed" {
			if d.writers == nil {
				d.writers = make(map[string]bool)
			}
			d.writers[result.Session] = true
		}
	}
	data, _ := json.Marshal(results)
	return finish(agent.ToolResult{Content: string(data)})
}

func (d *delegateBroker) parse(raw string) ([]assignment, error) {
	invalid := errors.New("delegate requires one writer with named paths, one to two explorers, or one reviewer of a completed writer")
	if len(raw) > 16<<10 || textsafe.ContainsSecret(raw, d.parent.Secrets...) {
		return nil, invalid
	}
	var req delegationRequest
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
		return nil, invalid
	}
	jobs := req.Explorers
	for i := range jobs {
		if len(jobs[i].Paths) != 0 {
			return nil, invalid
		}
		jobs[i].role = session.ExplorerChild
	}
	if req.Reviewer != nil {
		review := req.Reviewer
		if len(jobs) > 1 || req.Writer != nil || !d.writers[review.Source] || review.Spec == "" || len(review.Standards) == 0 || len(review.Standards) > 4 {
			return nil, invalid
		}
		for _, value := range append(append([]string{review.Spec}, review.Standards...), review.Acceptance...) {
			if d.parent.redact(value) != value {
				return nil, invalid
			}
		}
		jobs = append(jobs, assignment{Assignment: "Review writer " + review.Source, role: session.ReviewerChild, reviewer: review})
	} else if req.Writer != nil {
		if len(jobs) > 0 || len(req.Writer.Paths) == 0 || len(req.Writer.Paths) > 16 {
			return nil, invalid
		}
		req.Writer.role = session.WriterChild
		jobs = []assignment{*req.Writer}
	}
	if len(jobs) == 0 || len(jobs) > 2 {
		return nil, invalid
	}
	if d.admitted+len(jobs) > maxChildren {
		return nil, errors.New("delegated child admission limit reached")
	}
	for _, job := range jobs {
		if strings.TrimSpace(job.Assignment) == "" || d.parent.redact(job.Assignment) != job.Assignment || d.parent.redact(job.Context) != job.Context {
			return nil, invalid
		}
		for _, path := range job.Paths {
			if d.parent.redact(path) != path {
				return nil, invalid
			}
		}
	}
	return jobs, nil
}

func (d *delegateBroker) runChild(ctx context.Context, child *session.Log, job assignment, approve agent.Approve) (agent.Outcome, string) {
	failed := func(message string) agent.Outcome { return agent.Outcome{Status: "failed", Error: message} }
	var pinned session.Event
	var setupErr error
	tools, err := broker.OpenForSession(child.Header.Workspace, "", child.Header, d.parent.Secrets...)
	budget := childCalls
	if err != nil {
		setupErr = errors.New("could not open delegated workspace")
	} else {
		defer tools.Close()
		tools.SetSessionLog(child)
		tools.SetEditBoundary(func(path, _ string) bool { return workflow.SensitiveEditReason(path) != "" })
		setupErr = tools.RestrictDelegation(d.parent.tools, job.Paths, &budget)
		if setupErr == nil {
			var release func()
			release, setupErr = tools.LeaseDelegated(ctx)
			if setupErr == nil && job.reviewer != nil {
				tools.RestrictToPinnedReview()
				pinned, setupErr = d.pinChildReview(ctx, child, tools, *job.reviewer)
				release()
			} else if setupErr == nil {
				defer release()
			}
		}
	}
	task := child.NextTaskID()
	emit := func(kind, parent string, data any) (string, error) {
		event, err := child.Record(task, kind, parent, data)
		return event.ID, err
	}
	if _, err := emit("task.started", "", child.Header.Delegated); err != nil {
		return failed("could not journal delegated task"), ""
	}
	childSession := &Session{Session: &core.Session{Log: sessionruntime.WrapJournal(child), Tools: sessionruntime.WrapWorkspace(tools, child.Header.Workspace), Secrets: slices.Clone(d.parent.Secrets)}, log: child, tools: tools}
	var out agent.Outcome
	var findings *session.ReviewFindings
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		out = agent.Outcome{Status: "stopped", Error: "delegated task cancelled"}
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		out = failed("delegated time limit reached")
	case setupErr != nil:
		out = failed(setupErr.Error())
	default:
		prompt, _ := json.Marshal(job)
		guidance := "\nYou are a delegated coding child. Use only your assignment, selected context and allowed tools. Summarize findings and cite file paths; never output credentials."
		if pinned.ID != "" {
			prompt, guidance, approve = pinned.Data, reviewInstructions, nil
		}
		window := agent.TurnContext{Budget: d.parent.Budget, ModelLimit: childModels, ToolBudget: &budget, OutputBytes: 2048, RecordRequests: true, Guidance: guidance}
		if child.Header.Provider == "chatgpt" {
			window.ResponseBytes = 8 << 10
		}
		if window.Budget.OutputReserve == 0 || window.Budget.OutputReserve > childOutput {
			window.Budget.OutputReserve = childOutput
		}
		model := d.model
		if d.parent.PrepareModel != nil {
			model, err = d.parent.PrepareModel(ctx, childSession.Session)
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			out = agent.Outcome{Status: "stopped", Error: "delegated task cancelled"}
		} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			out = failed("delegated time limit reached")
		} else if err != nil {
			out = failed(childSession.redact(err.Error()))
		} else if childSession.redact(string(prompt)) != string(prompt) {
			out = failed("delegated inputs contain private credential data")
		} else {
			out = agent.Turn(ctx, model, tools, approve, nil, string(prompt), task, emit, window)
		}
		if pinned.ID != "" && out.Status == "completed" {
			parsed, err := parseReview(childSession.redact(out.Text))
			if err != nil {
				out = failed(err.Error())
			} else {
				findings = &parsed
			}
		}
	}
	out.Text, _ = textsafe.CapUTF8(childSession.redact(out.Text), 2048)
	out.Error, _ = textsafe.CapUTF8(childSession.redact(out.Error), 512)
	evidence, err := emit("task.finished", task, out)
	if err != nil {
		return failed("could not journal delegated outcome"), ""
	}
	if findings != nil {
		report, err := child.RecordReviewFindings(pinned, *findings)
		if err != nil {
			return failed("could not journal delegated review"), evidence
		}
		out.Text += "\nPinned input fingerprint: " + report.Fingerprint
	}
	return out, evidence
}

func (d *delegateBroker) pinChildReview(ctx context.Context, child *session.Log, tools *broker.Workspace, review delegatedReview) (session.Event, error) {
	info, err := tools.Identity()
	if err != nil {
		return session.Event{}, err
	}
	header, inputs, err := session.PinReviewSource(ctx, review.Source, info)
	if err != nil {
		return session.Event{}, err
	}
	if header.Delegated == nil || header.Delegated.Mode != session.WriterChild || header.Delegated.Parent != d.parent.ID() || header.Delegated.ParentTask != d.task || inputs.Patch == "" {
		return session.Event{}, errors.New("review requires a nonempty, attributable patch from this task's completed writer")
	}
	inputs.ParentChecks, err = d.parent.log.HistoricalTaskChecks(d.task)
	if err != nil {
		return session.Event{}, err
	}
	return pinReview(child, tools, ReviewRequest{Spec: review.Spec, Standards: review.Standards, Acceptance: review.Acceptance}, inputs, d.parent.redact)
}
