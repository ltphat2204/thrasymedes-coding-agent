package tui

import (
	"strings"

	"thrasymedes/internal/domain/modelroute"
)

type customSetup struct {
	endpoints func() []string
	inspect   func(string) (modelroute.CustomSetupChoice, error)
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
