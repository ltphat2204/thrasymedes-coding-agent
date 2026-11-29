package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

func (m *model) browseWorkflow() tea.Cmd { return m.browseWorkflowRun("") }

func (m *model) browseWorkflowRun(id string) tea.Cmd {
	if m.active || m.closing || m.pending != nil || m.accountAction != nil {
		m.screen.Append("/workflow is available only while idle; Stop and wait for the terminal outcome.")
		return nil
	}
	snapshot, err := m.session.InspectWorkflowID(id)
	if err != nil {
		m.screen.Append("Workflow inspection failed: " + safeText(err.Error()))
		return nil
	}
	var lines []string
	lines = append(lines, "Session: "+safeText(snapshot.History.SessionID), "Workflow status: "+safeText(snapshot.History.Status), "", "Profile (recorded selection, not execution evidence):")
	if snapshot.History.Decision == nil {
		lines = append(lines, "No recorded workflow/profile decision.")
	} else {
		raw, _ := json.MarshalIndent(snapshot.History.Decision, "", "  ")
		if len(raw) > 64*1024 {
			lines = append(lines, "Recorded profile exceeds the 64 KiB display limit; unavailable in this view.")
		} else {
			lines = append(lines, safeText(string(raw)))
		}
	}
	lines = append(lines, "", "Tickets (up to 100):")
	if len(snapshot.Tickets) == 0 {
		lines = append(lines, "No recorded ticket workflow for this session.")
	}
	for _, ticket := range snapshot.Tickets {
		lines = append(lines, safeText(ticket.ID+": "+ticket.Status+" · implementation "+ticket.Implementation+" · review "+ticket.Review))
	}
	if snapshot.TicketsTruncated {
		lines = append(lines, "Ticket list truncated; remaining status unknown.")
	}
	if snapshot.LinkedRun != "" {
		lines = append(lines, "Ticket workflow: "+safeText(snapshot.LinkedRun)+" · inspect with /workflow RUN_ID")
	}
	lines = append(lines, "", "Human gates (latest up to 20 non-finished; inspection only):")
	for _, gate := range snapshot.Gates {
		lines = append(lines, safeText(gate.ID+" · "+gate.Kind+" · "+gate.Status))
	}
	if gate := snapshot.Alignment; gate.ID != "" {
		lines = append(lines, "", "Alignment gate: "+safeText(gate.ID+" · "+gate.Kind+" · "+string(gate.Status)))
	}
	if gate := snapshot.Commit; gate.ID != "" {
		lines = append(lines, "", "Commit gate: "+safeText(gate.ID), "Status: "+string(gate.Status), "Fingerprint: "+safeText(gate.Fingerprint), fmt.Sprint("Expires: ", gate.Expires))
	} else {
		lines = append(lines, "", "No commit proposal. Create an exact proposal through the CLI first.")
	}
	lines = append(lines, "", "Inspection grants no authority. Push remains CLI-only with distinct consent.")
	m.showView("Workflow · r review exact pending commit", strings.Join(lines, "\n"))
	m.secondary = &workflowView{textView: m.secondary.(*textView), controller: m, gate: snapshot.Commit, runID: snapshot.History.SessionID}
	return nil
}

// This screen holds only an immutable shared projection. No journal records or
// Git execution policy live in presentation.
type workflowView struct {
	*textView
	controller *model
	gate       core.Gate
	runID      string
	review     *approval
}

func (v *workflowView) Update(msg tea.Msg) tea.Cmd {
	if size, ok := msg.(tea.WindowSizeMsg); ok && v.review != nil {
		v.review.resize(size.Width, size.Height)
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		if v.review != nil {
			// Do not authorize against a stale layout if SIGWINCH lags input.
			m := v.controller
			if m.terminalSize != nil {
				w, h, err := m.terminalSize()
				if err != nil || w != m.width || h != m.height {
					if err == nil {
						m.width, m.height = w, h
						v.review.resize(w, h)
					}
					return nil
				}
			}
			decision, cmd := v.review.update(msg)
			if decision != "" {
				v.review = nil // one response, never a reusable authorization slot
				m.resolveWorkflowCommit(v.runID, v.gate, decision == agent.Approved)
			}
			return cmd
		}
		if key.Type == tea.KeyRunes && !key.Paste && string(key.Runes) == "r" && v.gate.Status == values.GatePending {
			var exact bytes.Buffer
			if len(v.gate.Action) > maxReviewBytes || json.Indent(&exact, v.gate.Action, "", "  ") != nil {
				v.controller.showView("Commit review unavailable", "The complete proposal cannot be inspected. No decision is available.")
				return nil
			}
			text := "Exact commit proposal\nGate: " + v.gate.ID + "\nFingerprint: " + v.gate.Fingerprint + "\nExpires: " + v.gate.Expires.String() + "\n\n" + exact.String() + "\n\nApproval applies only to this commit. Push is CLI-only."
			if len(text) > maxReviewBytes {
				v.controller.showView("Commit review unavailable", "The complete proposal exceeds the review limit. No decision is available.")
				return nil
			}
			v.review = newApproval(v.controller.ctx, v.gate.ID, "commit", text)
			v.review.resize(v.controller.width, v.controller.height)
			return nil
		}
	}
	return v.textView.Update(msg)
}
func (v *workflowView) View() string {
	if v.review != nil {
		return v.review.view()
	}
	return v.textView.View()
}

type workflowCommitFinished struct {
	gate core.Gate
	err  error
}

func (m *model) resolveWorkflowCommit(runID string, reviewed core.Gate, approved bool) {
	if m.active || m.closing || m.pending != nil || m.accountAction != nil {
		return
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelTurn = cancel
	m.active = true
	m.secondary = nil
	m.screen.Append("Resolving exact commit gate; waiting for shared validation and durable outcome.")
	m.screen.SetStatus("resolving commit · Ctrl-S cancel · Ctrl-D cancel and exit")
	m.work.Add(1)
	go func() {
		defer m.work.Done()
		defer cancel()
		gate, err := m.session.ResolveWorkflowCommit(ctx, runID, reviewed, approved)
		m.bridge.publish(workflowCommitFinished{gate, err})
	}()
}

func (m *model) finishWorkflowCommit(result workflowCommitFinished) tea.Cmd {
	m.active, m.stopping = false, false
	m.cancelTurn()
	if result.err != nil {
		m.screen.Append("Commit gate refused or failed: " + safeText(result.err.Error()))
	} else {
		m.screen.Append("Commit gate resolved: " + safeText(result.gate.ID+" · "+string(result.gate.Status)))
	}
	if len(result.gate.Outcome) > 0 {
		m.screen.Append("Commit outcome: " + safeText(string(result.gate.Outcome)))
	}
	m.screen.SetStatus("idle · /workflow refresh · Ctrl-D exit")
	if m.closing {
		return tea.Quit
	}
	return m.bridge.next
}
