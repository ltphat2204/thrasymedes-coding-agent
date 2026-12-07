package tui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	management "thrasymedes/internal/usecase/provider"
)

// modelPicker contains only provisional live discovery data. Its pointer is the
// generation token; dismissing a picker makes all of its late results inert.
// It is shared presentation machinery, independent of setup persistence.
type modelPicker struct {
	account string
	models  []management.ListedModel
	cursor  int
	loading bool
	failed  bool
	cancel  context.CancelFunc
}

type modelsDiscovered struct {
	picker *modelPicker
	models []management.ListedModel
	err    error
	done   <-chan struct{}
}
type discoverSetupModels struct{}

func (p *modelPicker) content(width int) (string, int) {
	content := "Live ChatGPT models · listing does not verify tool support."
	switch {
	case p.loading:
		return content + "\nLoading models…", 0
	case p.failed:
		return content + "\nCould not load models safely. Retry or Back.", 0
	case len(p.models) == 0:
		return content + "\nNo listable models returned. Retry or Back.", 0
	}
	for i, model := range p.models {
		marker := "  "
		if i == p.cursor {
			marker = "> "
		}
		line := marker + safeText(model.ID)
		if model.DisplayName != "" {
			line += " — " + safeText(model.DisplayName)
		}
		content += "\n" + ansi.Truncate(line, width, "")
	}
	return content, 1 + p.cursor
}

func (m *model) startSetupDiscovery() {
	v := m.setup
	p := &modelPicker{account: v.planAccount, loading: true}
	ctx, cancel := context.WithCancel(m.ctx)
	p.cancel = cancel
	v.picker = p
	v.refresh()
	m.discoveryWorkers++
	m.work.Add(1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer m.work.Done()
		models, err := m.providers.DiscoverChatGPT(ctx, p.account)
		m.bridge.send(modelsDiscovered{p, models, err, done})
	}()
}

func (m *model) updateSetup(msg tea.Msg) tea.Cmd {
	v := m.setup
	old := v.picker
	var cmd tea.Cmd
	if result, ok := msg.(modelsDiscovered); ok {
		// The outcome is queued before the worker returns. Join it before
		// allowing exit (and terminal restoration) or setup completion.
		<-result.done
		result.picker.cancel()
		m.discoveryWorkers--
		if m.closing {
			if m.discoveryWorkers == 0 && m.cancelSetup == nil {
				return tea.Quit
			}
			return m.bridge.next
		}
		if v.picker == result.picker && v.route == "chatgpt" {
			if v.activePlanAccount() != result.picker.account {
				v.reset()
				v.reason = "ChatGPT connection changed. Choose a route again."
			} else {
				v.picker.loading = false
				v.picker.failed = result.err != nil
				v.picker.models = result.models
			}
			v.refresh()
		}
		cmd = m.bridge.next
	} else {
		cmd = m.updateSetupEvent(msg)
	}
	if old != nil && old != v.picker {
		old.cancel()
	}
	if !m.closing && v.route == "chatgpt" && v.planAccount != "" && v.selected.Model == "" && v.picker == nil && v.pending == "" {
		m.startSetupDiscovery()
	}
	return cmd
}

func (v *setupView) pickerKey(key tea.KeyMsg) {
	p := v.picker
	if p == nil || p.loading {
		return
	}
	if p.failed || len(p.models) == 0 {
		if key.Type == tea.KeyEnter || (key.Type == tea.KeyRunes && strings.EqualFold(string(key.Runes), "r")) {
			v.picker = nil
		}
		return
	}
	switch key.Type {
	case tea.KeyUp:
		p.cursor = max(0, p.cursor-1)
	case tea.KeyDown:
		p.cursor = min(len(p.models)-1, p.cursor+1)
	case tea.KeyEnter:
		v.input.SetValue(p.models[p.cursor].ID)
		v.reviewModel()
	}
	v.refresh()
}
