package tui

import (
	"context"
	"strings"

	"thrasymedes/internal/domain/modelroute"
	core "thrasymedes/internal/usecase/session"
)

type customSetup struct {
	endpoints func() []string
	inspect   func(string) (modelroute.CustomSetupChoice, error)
	review    func(core.PinnedModelRoute, string) (func(context.Context) error, error)
	choice    modelroute.CustomSetupChoice
}

func (v *setupView) chooseCustom(route, endpoint string) {
	choice, err := v.custom.inspect(endpoint)
	if err != nil {
		v.reason = err.Error()
		if choice.CredentialRef != "" {
			v.reason += " · Configured credential reference: " + choice.CredentialRef
		}
		return
	}
	v.custom.choice = choice
	v.route = route
	v.reason = "Configured credential reference: " + choice.CredentialRef
	v.input.Prompt = "Account > " + choice.Account + " (Enter to select)"
}

func (v *setupView) reviewCustom(model string) {
	choice := v.custom.choice
	pin := core.PinnedModelRoute{Provider: core.CustomKind, Endpoint: choice.EndpointIdentity, Account: choice.Account, Model: model}
	save, err := v.custom.review(pin, choice.CredentialRef)
	if err != nil {
		v.reason = err.Error()
		return
	}
	v.selected, v.save = pin, save
	v.reason = "Local prerequisites ready; remote access and tool compatibility not checked."
}

func (v *setupView) customChoices() string {
	if v.custom.inspect == nil || v.route != "" {
		return ""
	}
	endpoints := v.custom.endpoints()
	if len(endpoints) == 0 {
		return ""
	}
	return "\nConfigured custom endpoints: endpoint:" + strings.Join(endpoints, ", endpoint:")
}
