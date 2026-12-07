package tui

import (
	"context"
	"fmt"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/usecase/agent"
	management "thrasymedes/internal/usecase/provider"
	core "thrasymedes/internal/usecase/session"
)

func safeText(text string) string { return textsafe.TerminalText(text) }

type finished struct {
	event   core.TurnEvent
	outcome agent.Outcome
	err     error
}
type exitRequested struct{}

type model struct {
	screen           Screen
	setup            *setupView
	setupConfig      core.Config
	setupCandidate   *core.Session
	cancelSetup      context.CancelFunc
	discoveryWorkers int
	session          *core.Session
	ctx              context.Context
	bridge           bridge
	work             sync.WaitGroup
	cancelTurn       context.CancelFunc
	active, closing  bool
	stopping         bool
	pending          *approval
	reviewFocused    bool
	secondary        localView
	providers        management.Management
	providerConfig   core.Config
	accountAction    *accountAction
	querySessions    func() (core.SavedSessionPage, error)
	openSaved        func(core.SavedSession) (*core.Session, error)
	width, height    int
	terminalSize     func() (int, int, error)
	coalesced        bool
}

func newModel(ctx, lifetime context.Context, s *core.Session) *model {
	m := &model{screen: NewScreen("idle · Ctrl-D exit · PgUp/PgDn scroll"), session: s, ctx: ctx, bridge: newBridge(lifetime), cancelTurn: func() {}}
	return m
}
func (m *model) Init() tea.Cmd {
	return tea.Batch(m.bridge.next, func() tea.Msg { return discoverSetupModels{} }, func() tea.Msg {
		select {
		case <-m.ctx.Done():
			return exitRequested{}
		case <-m.bridge.lifetime.Done():
			return nil
		}
	})
}
func (m *model) start(prompt string) {
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelTurn = cancel
	m.active = true
	m.screen.Append("you: " + safeText(prompt))
	m.screen.SetStatus("working · Ctrl-S Stop · Ctrl-D cancel and exit")
	m.work.Add(1)
	go func() {
		defer m.work.Done()
		defer cancel()
		var request core.TurnEvent
		observe := func(e core.TurnEvent) error {
			if e.Approval != nil {
				request = e
			}
			return m.bridge.observe(e)
		}
		approve := func(approvalCtx context.Context, review string) agent.Decision {
			if request.Approval == nil || request.ID == "" || len(review) > maxReviewBytes {
				return agent.Unavailable
			}
			a := newApproval(approvalCtx, request.ID, request.Approval.CallID, review)
			request = core.TurnEvent{} // A request cannot be reused by another callback.
			if !m.bridge.send(a) {
				return agent.Cancelled
			}
			select {
			case <-approvalCtx.Done():
				return agent.Cancelled
			case <-m.bridge.lifetime.Done():
				return agent.Cancelled
			case decision := <-a.reply:
				if approvalCtx.Err() != nil {
					return agent.Cancelled
				}
				return decision
			}
		}
		e, o, err := m.session.Turn(ctx, prompt, approve, observe)
		m.bridge.publish(finished{e, o, err})
	}()
}

// Stop only cancels this turn. The bridge and shared session stay open until
// Turn returns; a cancellation request is not evidence of completed cleanup.
func (m *model) stop() {
	if !m.active || m.stopping {
		return
	}
	m.stopping = true
	m.cancelTurn()
	m.pending = nil
	m.reviewFocused = false
	m.screen.Append("Stop requested; waiting for terminal outcome.")
	m.screen.SetStatus("stopping · waiting for terminal outcome · Ctrl-D exit when stopped")
}
func (m *model) exit() tea.Cmd {
	m.closing = true
	m.stop()
	m.cancelAccount()
	if m.setup != nil && m.setup.picker != nil {
		m.setup.picker.cancel()
	}
	if v, ok := m.secondary.(*providerView); ok {
		if v.picker != nil {
			v.picker.cancel()
		}
		m.secondary = nil
	}
	if m.discoveryWorkers > 0 {
		if m.cancelSetup != nil {
			m.cancelSetup()
		}
		if m.setup != nil {
			m.setup.pending = "Waiting for setup operation before exit…"
		} else {
			m.screen.SetStatus("Waiting for model discovery before exit…")
		}
		return nil
	}
	if m.cancelSetup != nil {
		m.cancelSetup()
		if m.setup != nil {
			m.setup.pending = "Waiting for setup operation before exit…"
		}
		return nil
	}
	if !m.active && m.accountAction == nil {
		return tea.Quit
	}
	if m.accountAction != nil {
		m.screen.SetStatus("account cancellation pending · joining before exit")
	} else {
		m.screen.SetStatus("stopping · waiting for terminal outcome before exit")
	}
	return nil
}
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.setup != nil {
		if key, ok := msg.(tea.KeyMsg); ok && (key.Type == tea.KeyCtrlD || key.Type == tea.KeyCtrlC) {
			return m, m.exit()
		}
		if _, ok := msg.(exitRequested); ok {
			return m, m.exit()
		}
		if size, ok := msg.(tea.WindowSizeMsg); ok {
			m.width, m.height = size.Width, size.Height
		}
		return m, m.updateSetup(msg)
	}
	switch v := msg.(type) {
	case modelsDiscovered:
		<-v.done
		v.picker.cancel()
		m.discoveryWorkers--
		m.finishProviderDiscovery(v)
		if m.closing && m.discoveryWorkers == 0 && !m.active && m.cancelSetup == nil && m.accountAction == nil {
			return m, tea.Quit
		}
		return m, m.bridge.next
	case exitRequested:
		return m, m.exit()
	case providerFinished:
		return m, m.finishProvider(v)
	case accountFinished:
		return m, m.finishAccount(v)
	case logoutConsent:
		return m, m.confirmLogout(v)
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		if m.pending != nil {
			m.pending.resize(v.Width, v.Height)
		}
		if m.secondary != nil {
			m.secondary.Update(msg)
		}
	case *approval:
		if m.closing || m.stopping || v.ctx.Err() != nil {
			v.reply <- agent.Cancelled
		} else {
			m.pending = v
			m.reviewFocused = false
			v.resize(m.width, m.height)
			m.screen.Append("Review pending: " + safeText(v.callID) + " · Ctrl-R to inspect exact action")
			m.screen.SetStatus("approval pending · Ctrl-R review · composer Enter never approves")
		}
		return m, m.bridge.next
	case tea.KeyMsg:
		if v.Type == tea.KeyCtrlD || v.Type == tea.KeyCtrlC {
			return m, m.exit()
		}
		if v.Type == tea.KeyCtrlS {
			m.stop()
			return m, nil
		}
		if m.closing || m.stopping || m.cancelSetup != nil {
			return m, nil
		}
		if m.secondary != nil {
			if provider, ok := m.secondary.(*providerView); ok {
				return m, m.providerKey(provider, v)
			}
			if v.Type == tea.KeyEsc {
				m.cancelAccount()
				m.secondary = nil
				return m, nil
			}
			return m, m.secondary.Update(msg)
		}
		if m.pending != nil {
			if v.Type == tea.KeyCtrlR {
				m.reviewFocused = true
				return m, nil
			}
			if m.reviewFocused {
				if v.Type == tea.KeyEsc {
					m.reviewFocused = false
					return m, nil
				}
				// SIGWINCH delivery can lag the next input byte. Refuse approval
				// against stale layout dimensions, even in that race.
				if m.terminalSize != nil {
					w, h, err := m.terminalSize()
					if err != nil || w != m.width || h != m.height {
						if err == nil {
							m.width, m.height = w, h
							m.pending.resize(w, h)
						}
						return m, nil
					}
				}
				decision, cmd := m.pending.update(msg)
				if decision != "" {
					a := m.pending
					m.pending = nil
					m.reviewFocused = false
					m.screen.Append("review response for " + safeText(a.callID) + ": " + string(decision) + " · local reason: " + safeText(a.reason.Value()))
					a.reply <- decision
					m.screen.SetStatus("working · waiting for recorded decision · Ctrl-S Stop")
				}
				return m, cmd
			}
		}
	case workflowCommitFinished:
		return m, m.finishWorkflowCommit(v)
	case sessionChosen:
		if m.secondary == v.view && m.cancelSetup == nil {
			m.switchSession(v.session)
		}
		return m, nil
	case Submitted:
		if _, selecting := m.secondary.(*providerView); selecting || m.cancelSetup != nil {
			return m, nil
		}
		if strings.HasPrefix(strings.TrimSpace(string(v)), "/") {
			return m, m.dispatchLocal(string(v))
		} else if m.accountAction != nil {
			m.screen.Append("Account operation still active; draft was not submitted.")
		} else if m.active || m.closing {
			m.screen.Append("A turn is already active; draft was not submitted.")
		} else if len(v) > 32768 {
			m.screen.Append("Prompt exceeds 32768 bytes.")
		} else {
			m.start(string(v))
		}
		return m, nil
	case deltaBatch:
		m.screen.AppendDelta(safeText(v.text))
		m.coalesced = m.coalesced || v.coalesced
		return m, m.bridge.next
	case progress:
		e := v.event
		if e.Response != nil && m.coalesced {
			m.screen.Append("[transient stream coalesced under presentation pressure]")
			// A capped live preview is not the final answer. The shared typed
			// response is retained reliably and contains the complete public text.
			text := e.Response.Message.Text
			for _, item := range e.Response.Message.Items {
				text += item.Text + item.Refusal
			}
			if text != "" {
				m.screen.Append("assistant (complete response):\n" + safeText(text))
			}
			m.coalesced = false
		}
		switch {
		case e.ApprovalDecision != nil:
			if m.pending != nil && m.pending.id == e.Parent {
				m.pending = nil
				m.reviewFocused = false
			}
			m.screen.Append("decision: " + safeText(string(*e.ApprovalDecision)))
		case e.ToolCall != nil:
			m.screen.Append("tool.started: " + safeText(e.ToolCall.Name))
		case e.ToolResult != nil:
			result := e.ToolResult
			m.screen.Append("tool.completed: " + safeText(result.Error+" "+result.Content))
			if edit := result.Edit; edit != nil && result.Error == "" {
				m.screen.Append(fmt.Sprintf("Completed edit (%s): %q\n- %q\n+ %q", edit.Authorization, edit.Path, edit.Before, edit.After))
			}
			if result.Check != nil {
				check := result.Check
				status := "project check: " + safeText(check.Status)
				if check.ExitCode != nil {
					status += fmt.Sprintf(" · exit code %d", *check.ExitCode)
				}
				if check.Signal != "" {
					status += " · signal " + safeText(check.Signal)
				}
				m.screen.Append(status)
			}
			if result.Truncated {
				m.screen.Append("Tool output truncated; inspect retained evidence if available.")
			}
		}
		return m, m.bridge.next
	case finished:
		m.active = false
		m.stopping = false
		m.pending = nil
		m.reviewFocused = false
		m.cancelTurn()
		// Failed/canceled streams need not have a model.response. The returned
		// outcome retains all received text even if the live preview was capped.
		if m.coalesced && v.outcome.Text != "" {
			m.screen.Append("assistant (received before terminal outcome):\n" + safeText(v.outcome.Text))
		}
		m.coalesced = false
		m.screen.Append("task.finished: " + safeText(v.outcome.Status))
		if v.outcome.Error != "" {
			m.screen.Append(safeText(v.outcome.Error))
		}
		if v.outcome.Status == "failed" {
			m.screen.Append("Review the failure before submitting a fresh instruction. Use /provider to review the route or /accounts for account actions.")
		}
		if v.err != nil {
			m.screen.Append("application error: " + safeText(v.err.Error()))
		}
		m.screen.SetStatus(fmt.Sprintf("idle · %s · Ctrl-D exit", safeText(v.outcome.Status)))
		if m.closing {
			return m, tea.Quit
		}
		return m, m.bridge.next
	}
	var cmd tea.Cmd
	m.screen, cmd = m.screen.Update(msg)
	return m, cmd
}
func (m *model) View() string {
	if m.setup != nil {
		return m.setup.View()
	}
	if m.pending != nil && m.reviewFocused && !m.closing {
		return m.pending.view()
	}
	if m.secondary != nil {
		return m.secondary.View()
	}
	return m.screen.View()
}
