package tui

import (
	"context"
	"errors"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"thrasymedes/internal/domain/modelroute"
	core "thrasymedes/internal/usecase/session"
)

// setupView owns the non-secret draft and its reviewed completion action.
// There is no composer or credential-entry control.
type setupView struct {
	viewport               viewport.Model
	input                  textinput.Model
	initial, reason, route string
	selected               core.PinnedModelRoute
	review                 func(core.SetupSelection) (core.SetupReview, error)
	save                   func(context.Context) error
	routeCursor            int
	planAccount            string
	activePlanAccount      func() string
	planLoginPending       bool
	pending                string
	custom                 customSetup
	picker                 *modelPicker
}

func newSetupView(reason string, review func(core.SetupSelection) (core.SetupReview, error), activePlanAccount func() string) *setupView {
	v := &setupView{viewport: viewport.New(80, 20), input: textinput.New(), initial: reason, review: review, activePlanAccount: activePlanAccount}
	v.input.CharLimit = 256
	// Never echo accidental credential pastes into the terminal transcript.
	v.input.EchoMode = textinput.EchoNone
	v.reset()
	return v
}

func (v *setupView) reset() {
	v.picker = nil
	v.route, v.reason = "", v.initial
	v.selected = core.PinnedModelRoute{}
	v.routeCursor = 0
	v.viewport.GotoTop()
	v.custom.choice = modelroute.CustomSetupChoice{}
	v.planAccount = v.activePlanAccount()
	v.save = nil
	v.input.Reset()
	v.input.Prompt = "Model ID > "
	v.input.Focus()
	v.refresh()
}

func (v *setupView) refresh() {
	width := v.viewport.Width
	content := ansi.Hardwrap(safeText(v.reason), width, true)
	if v.route == "" {
		content += "\nSelect a connection route:"
		selectedLine := strings.Count(content, "\n") + 1 + v.routeCursor
		for i := 0; i < 2+len(v.custom.endpoints); i++ {
			marker := "  "
			if i == v.routeCursor {
				marker = "> "
			}
			content += "\n" + ansi.Truncate(marker+v.routeLabel(i), width, "")
		}
		v.viewport.SetContent(content)
		if selectedLine < v.viewport.YOffset {
			v.viewport.SetYOffset(selectedLine)
		} else if selectedLine >= v.viewport.YOffset+v.viewport.Height {
			v.viewport.SetYOffset(selectedLine - v.viewport.Height + 1)
		}
		return
	}
	if v.route == "chatgpt" {
		content += "\nDraft route: chatgpt"
	} else {
		content += "\nUse configured credentials; do not enter secrets. Model input is not echoed.\nDraft route: " + safeText(v.route)
	}
	if v.route == "chatgpt" {
		if v.planAccount == "" {
			content += "\nF2: Retry sign-in in browser."
		} else {
			content += "\nF2: Sign in again in browser."
		}
		if v.planAccount != "" && v.selected.Account == "" {
			content += "\nActive ChatGPT account: " + safeText(v.planAccount)
		}
	}
	if v.selected.Model != "" {
		content += "\nDraft model: " + safeText(v.selected.Model)
	}
	if v.selected.Account != "" {
		content += "\nLocal account: " + safeText(v.selected.Account)
	}
	content = ansi.Hardwrap(content, v.viewport.Width, true)
	selectedLine := -1
	if v.route == "chatgpt" && v.picker != nil && v.selected.Model == "" {
		list, row := v.picker.content(width)
		selectedLine = strings.Count(content, "\n") + 1 + row
		content += "\n" + list
	}
	v.viewport.SetContent(content)
	if selectedLine >= 0 {
		if selectedLine < v.viewport.YOffset {
			v.viewport.SetYOffset(selectedLine)
		}
		if selectedLine >= v.viewport.YOffset+v.viewport.Height {
			v.viewport.SetYOffset(selectedLine - v.viewport.Height + 1)
		}
	}
}

func (v *setupView) routeLabel(i int) string {
	switch i {
	case 0:
		if v.planAccount != "" {
			return "ChatGPT — continue with saved account"
		}
		return "ChatGPT — sign in with browser"
	case 1:
		return "OpenAI API — use configured API key"
	default:
		return "endpoint:" + safeText(v.custom.endpoints[i-2])
	}
}

func (v *setupView) suggestRoute(apiKeyConfigured bool) {
	if v.planAccount != "" {
		v.route = "chatgpt"
		return
	}
	if apiKeyConfigured {
		v.route = "openai"
		return
	}
	var usable string
	for _, endpoint := range v.custom.endpoints {
		if _, err := v.custom.inspect(endpoint); err == nil {
			if usable != "" {
				return
			}
			usable = endpoint
		}
	}
	if usable != "" {
		v.chooseCustom("endpoint:"+usable, usable)
	}
}

func (v *setupView) chooseRoute() {
	v.reason = v.initial
	v.viewport.GotoTop()
	switch v.routeCursor {
	case 0:
		if account := v.activePlanAccount(); account != v.planAccount {
			v.planAccount = account
			v.reason = "ChatGPT connection changed. Review the option and select it again."
			return
		}
		v.route = "chatgpt"
	case 1:
		v.route = "openai"
	default:
		endpoint := v.custom.endpoints[v.routeCursor-2]
		v.chooseCustom("endpoint:"+endpoint, endpoint)
	}
}

func (v *setupView) Update(msg tea.Msg) tea.Cmd {
	switch key := msg.(type) {
	case tea.WindowSizeMsg:
		v.viewport.Width, v.viewport.Height = max(1, key.Width), max(1, key.Height-4)
		v.input.Width = max(1, key.Width-12)
		v.refresh()
	case tea.KeyMsg:
		switch key.Type {
		case tea.KeyEsc:
			if v.pending == "" {
				v.reset()
			}
		case tea.KeyPgUp, tea.KeyPgDown:
			var cmd tea.Cmd
			v.viewport, cmd = v.viewport.Update(msg)
			return cmd
		default:
			if v.pending != "" {
				return nil
			}
			if v.route == "" {
				switch key.Type {
				case tea.KeyUp:
					v.routeCursor = max(0, v.routeCursor-1)
				case tea.KeyDown:
					v.routeCursor = min(1+len(v.custom.endpoints), v.routeCursor+1)
				case tea.KeyEnter:
					v.chooseRoute()
				}
				v.refresh()
				return nil
			}
			if v.route == "chatgpt" && v.selected.Model == "" && v.planAccount != "" {
				v.pickerKey(key)
				return nil
			}
			if v.selected.Model != "" || (v.route == "chatgpt" && v.planAccount == "") {
				return nil
			}
			if key.Type != tea.KeyEnter {
				var cmd tea.Cmd
				v.input, cmd = v.input.Update(msg)
				return cmd
			}
			v.reviewModel()
		}
	}
	return nil
}

func (v *setupView) reviewModel() {
	value := strings.TrimSpace(v.input.Value())
	if value == "" {
		return
	}
	selection := core.SetupSelection{Route: v.route, Model: value, ExpectedPlanAccount: v.planAccount}
	if strings.HasPrefix(v.route, "endpoint:") {
		selection.ConfirmedCustom = &v.custom.choice
	}
	review, err := v.review(selection)
	switch {
	case errors.Is(err, core.ErrSetupAccountChanged):
		v.reset()
		v.reason = err.Error()
	case err != nil:
		v.reason = err.Error()
	case review.SaveError != nil:
		v.reason = review.SaveError.Error()
	case review.Ready:
		v.selected, v.save = review.Route, review.Save
		v.reason = "Local prerequisites ready; remote access and tool compatibility not checked."
	default:
		v.reason = review.Reason
	}
	v.input.Reset()
	v.refresh()
}

func (v *setupView) View() string {
	draft := "Draft checked · Esc choose route"
	switch {
	case v.route == "":
		draft = "↑/↓ Navigate · Enter Select"
	case v.route == "chatgpt" && v.planAccount == "":
		draft = "F2: Retry sign-in · Esc choose route"
	case v.route == "chatgpt" && v.selected.Model == "":
		draft = "↑/↓ Navigate · Enter Review · Esc Back"
		if v.picker != nil && v.picker.loading {
			draft = "Loading models · Esc Back"
		}
		if v.picker != nil && !v.picker.loading && (v.picker.failed || len(v.picker.models) == 0) {
			draft = "Enter/R: Retry · Esc Back"
		}
	case v.selected.Model == "":
		draft = v.input.View()
	}
	if v.save != nil {
		draft = "Enter: Complete setup · Esc choose route"
	}
	if v.pending != "" {
		draft = v.pending
	}
	width := v.viewport.Width
	return ansi.Truncate("Connection setup", width, "") + "\n" + v.viewport.View() + "\n" +
		ansi.Truncate(draft, width, "") + "\n" + ansi.Truncate("Composer disabled", width, "") + "\n" +
		ansi.Truncate("setup · Ctrl-D exit · Esc choose route · PgUp/PgDn scroll", width, "")
}
