package tui

import (
	"github.com/charmbracelet/bubbles/textinput"
	core "thrasymedes/internal/usecase/session"
)

func (m *model) resetProvider(v *providerView) {
	if v.picker != nil {
		v.picker.cancel()
	}
	v.picker = nil
	v.route = ""
	v.pin = core.PinnedModelRoute{}
	v.save = nil
	v.detail = ""
	v.input.Reset()
	v.input.Prompt = "Route > "
	v.input.EchoMode = textinput.EchoNone
	// Refresh the intended registration, independently of the current pin.
	v.account = ""
	if m.providers.Accounts != nil {
		_, account, err := m.providers.ListChatGPTRegistrations()
		if err == nil {
			v.account = account
		}
	}
	v.refresh()
}

func (m *model) providerAccountReady(v *providerView) bool {
	if v.route != "chatgpt" {
		return true
	}
	_, account, err := m.providers.ListChatGPTRegistrations()
	if err == nil && account != "" && account == v.account {
		return true
	}
	m.resetProvider(v)
	v.detail = "ChatGPT connection changed. Choose a route again."
	v.refresh()
	return false
}

func (m *model) startProviderDiscovery(v *providerView) {
	v.picker = m.discoverModels(v.account)
	v.refresh()
}

func (m *model) finishProviderDiscovery(result modelsDiscovered) {
	v, ok := m.secondary.(*providerView)
	if !ok || v.picker != result.picker || v.route != "chatgpt" || m.closing {
		return
	}
	if !m.providerAccountReady(v) {
		return
	}
	v.picker.loading = false
	v.picker.failed = result.err != nil
	v.picker.models = result.models
	v.refresh()
}
