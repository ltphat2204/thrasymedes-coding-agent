package tui

import "thrasymedes/internal/domain/modelroute"

type customSetup struct {
	endpoints []string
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
	v.input.Prompt = "Model ID > "
}
