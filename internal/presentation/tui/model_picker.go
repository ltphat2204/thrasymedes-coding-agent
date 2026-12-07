package tui

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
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

// refreshViewport appends the picker and keeps its selected or status row visible.
// The caller wraps its own prefix before handing it to the shared list layout.
func (p *modelPicker) refreshViewport(v *viewport.Model, prefix string) string {
	list, row := p.content(max(1, v.Width))
	selectedLine := strings.Count(prefix, "\n") + 1 + row
	content := prefix + "\n" + list
	v.SetContent(content)
	if selectedLine < v.YOffset {
		v.SetYOffset(selectedLine)
	}
	if selectedLine >= v.YOffset+v.Height {
		v.SetYOffset(selectedLine - v.Height + 1)
	}
	return content
}

type modelsDiscovered struct {
	picker *modelPicker
	models []management.ListedModel
	err    error
	done   <-chan struct{}
}
type discoverSetupModels struct{}

func (p *modelPicker) content(width int) (string, int) {
	content := ansi.Truncate("Live ChatGPT models · listing does not verify tool support.", width, "")
	switch {
	case p.loading:
		return content + "\nLoading models…", 1
	case p.failed:
		return content + "\nCould not load models safely. Retry or Back.", 1
	case len(p.models) == 0:
		return content + "\nNo listable models returned. Retry or Back.", 1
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
	v.picker = m.discoverModels(v.planAccount)
	v.refresh()
}

// discoverModels is the shared asynchronous discovery lifecycle for both
// surfaces. Pointer identity binds every outcome to one picker generation.
func (m *model) discoverModels(account string) *modelPicker {
	p := &modelPicker{account: account, loading: true}
	ctx, cancel := context.WithCancel(m.ctx)
	p.cancel = cancel
	m.discoveryWorkers++
	m.work.Add(1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer m.work.Done()
		models, err := m.providers.DiscoverChatGPT(ctx, p.account)
		m.bridge.send(modelsDiscovered{p, models, err, done})
	}()
	return p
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

// choose keeps loading suppression, navigation and explicit retry identical
// across setup and provider; callers own review and persistence boundaries.
func (p *modelPicker) choose(key tea.KeyMsg) (model string, retry bool) {
	if p == nil || p.loading {
		return "", false
	}
	if p.failed || len(p.models) == 0 {
		return "", key.Type == tea.KeyEnter || (key.Type == tea.KeyRunes && strings.EqualFold(string(key.Runes), "r"))
	}
	switch key.Type {
	case tea.KeyUp:
		p.cursor = max(0, p.cursor-1)
	case tea.KeyDown:
		p.cursor = min(len(p.models)-1, p.cursor+1)
	case tea.KeyEnter:
		return p.models[p.cursor].ID, false
	}
	return "", false
}

func (v *setupView) pickerKey(key tea.KeyMsg) {
	model, retry := v.picker.choose(key)
	if retry {
		v.picker = nil
	}
	if model != "" {
		v.input.SetValue(model)
		v.reviewModel()
	}
	v.refresh()
}
