package tui

import (
	"context"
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
	assess                 func(route, model string) (core.StartupAssessment, error)
	review                 func(core.PinnedModelRoute) (func(context.Context) error, error)
	save                   func(context.Context) error
	accountConfirmed       bool
	planAccount            string
	activePlanAccount      func() string
	planLoginPending       bool
	pending                string
	custom                 customSetup
}

func newSetupView(reason string, assess func(string, string) (core.StartupAssessment, error)) *setupView {
	v := &setupView{viewport: viewport.New(80, 20), input: textinput.New(), initial: reason, reason: reason, assess: assess}
	v.input.CharLimit = 256
	// Never echo accidental credential pastes into the terminal transcript.
	v.input.EchoMode = textinput.EchoNone
	v.reset()
	return v
}

func (v *setupView) reset() {
	v.route, v.reason = "", v.initial
	v.selected = core.PinnedModelRoute{}
	v.accountConfirmed = false
	v.custom.choice = modelroute.CustomSetupChoice{}
	v.planAccount = ""
	v.save = nil
	v.input.Reset()
	v.input.Prompt = "Route > "
	v.input.Focus()
	v.refresh()
}

func (v *setupView) refresh() {
	content := safeText(v.reason) + "\n" +
		"Choose openai, chatgpt, or endpoint:NAME, then a Model ID.\n" +
		"Use configured credentials; do not enter secrets. Draft input is not echoed." + v.customChoices()
	if v.route != "" {
		content += "\nDraft route: " + safeText(v.route)
	}
	if v.route == "chatgpt" {
		content += "\nF2: Login in browser (optional for a remembered connection)."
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
	v.viewport.SetContent(ansi.Hardwrap(content, v.viewport.Width, true))
}

func (v *setupView) needsAccountConfirmation() bool {
	return !v.accountConfirmed && (v.route == "openai" || strings.HasPrefix(v.route, "endpoint:"))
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
		case tea.KeyEnter:
			if v.pending != "" {
				return nil
			}
			if v.needsAccountConfirmation() {
				v.accountConfirmed = true
				v.input.Prompt = "Model ID > "
				v.refresh()
				return nil
			}
			if v.route == "chatgpt" && !v.accountConfirmed {
				v.confirmPlanAccount()
				return nil
			}
			value := strings.TrimSpace(v.input.Value())
			if v.selected.Model != "" || value == "" {
				return nil
			}
			if v.route == "" {
				if value != "openai" && value != "chatgpt" && !(strings.HasPrefix(value, "endpoint:") && len(value) > len("endpoint:")) {
					v.reason = "Invalid route; choose openai, chatgpt, or endpoint:NAME."
				} else if endpoint, custom := strings.CutPrefix(value, "endpoint:"); custom && v.custom.inspect != nil {
					v.chooseCustom(value, endpoint)
				} else {
					v.route = value
					v.reason = v.initial
					v.input.Prompt = "Model ID > "
					if value == "chatgpt" {
						v.loadPlanAccount()
					}
					if value == "openai" {
						v.input.Prompt = "Account > " + modelroute.APIAccount + " (Enter to select)"
					}
				}
			} else if strings.HasPrefix(v.route, "endpoint:") && v.custom.review != nil {
				v.reviewCustom(value)
			} else {
				assessment, err := v.assess(v.route, value)
				switch {
				case err != nil:
					v.reason = err.Error()
				case assessment.Ready && v.route == "chatgpt" && assessment.Route.Account != v.planAccount:
					v.reason = "Active ChatGPT account changed. Review and select the intended account again."
					v.loadPlanAccount()
					v.refresh()
					return nil
				case assessment.Ready:
					v.selected = assessment.Route
					v.reason = "Local prerequisites ready; remote access and tool compatibility not checked."
					if (v.route == "openai" || v.route == "chatgpt") && v.review != nil {
						v.save, err = v.review(v.selected)
						if err != nil {
							v.reason = err.Error()
						}
					}
				default:
					v.reason = assessment.Reason
				}
			}
			v.input.Reset()
			v.refresh()
		default:
			if v.pending == "" && v.selected.Model == "" && !v.needsAccountConfirmation() && (v.route != "chatgpt" || v.accountConfirmed) {
				var cmd tea.Cmd
				v.input, cmd = v.input.Update(msg)
				return cmd
			}
		}
	}
	return nil
}

func (v *setupView) View() string {
	draft := "Draft checked · Esc reset"
	if v.selected.Model == "" {
		draft = v.input.View()
	}
	if v.save != nil {
		draft = "Enter: Complete setup · Esc reset"
	}
	if v.pending != "" {
		draft = v.pending
	}
	width := v.viewport.Width
	return ansi.Truncate("Connection setup", width, "") + "\n" + v.viewport.View() + "\n" +
		ansi.Truncate(draft, width, "") + "\n" + ansi.Truncate("Composer disabled", width, "") + "\n" +
		ansi.Truncate("setup · Ctrl-D exit · Esc reset · PgUp/PgDn scroll", width, "")
}
