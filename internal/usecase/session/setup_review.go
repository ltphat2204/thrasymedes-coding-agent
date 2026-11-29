package session

import (
	"context"
	"errors"
	"strings"

	"thrasymedes/internal/domain/modelroute"
)

var ErrSetupAccountChanged = errors.New("Active ChatGPT account changed. Review and select the intended account again.")

type SetupSelection struct {
	Route, Model, ExpectedPlanAccount string
	ConfirmedCustom                   *modelroute.CustomSetupChoice
}

// SetupReview separates opening readiness from publication readiness. An
// unavailable save must not prevent opening a locally ready provider route.
type SetupReview struct {
	StartupAssessment
	Save      func(context.Context) error
	SaveError error
}

// ReviewSetup validates the draft and binds the save action to the reviewed
// account, model, and trusted config snapshot. It does not contact a provider.
func ReviewSetup(ctx context.Context, cfg Config, choice SetupSelection) (SetupReview, error) {
	draft := cfg
	draft.Model, draft.ExplicitModel = choice.Model, true
	endpoint, custom := strings.CutPrefix(choice.Route, "endpoint:")
	if custom {
		draft.Provider, draft.Endpoint = "", endpoint
	} else {
		draft.Provider, draft.Endpoint = choice.Route, ""
	}
	assessment, err := AssessStartup(ctx, draft)
	result := SetupReview{StartupAssessment: assessment}
	if err != nil || !assessment.Ready {
		return result, err
	}
	pin := assessment.Route
	switch pin.Provider {
	case CustomKind:
		confirmed := choice.ConfirmedCustom
		if confirmed == nil {
			current, err := CustomSetupAccount(cfg, endpoint)
			if err != nil {
				result.SaveError = err
				return result, nil
			}
			confirmed = &current
		}
		if confirmed.Account != pin.Account || confirmed.EndpointIdentity != pin.Endpoint {
			result.SaveError = errors.New("custom account or endpoint changed; review the route again")
		} else {
			result.Save, result.SaveError = reviewCustomSetup(cfg, pin, confirmed.CredentialRef)
		}
	case "chatgpt":
		if pin.Account != choice.ExpectedPlanAccount {
			return SetupReview{}, ErrSetupAccountChanged
		}
		result.Save, result.SaveError = reviewChatGPTSetup(ctx, cfg, pin)
	case "openai":
		result.Save, result.SaveError = reviewAPISetup(ctx, cfg, pin)
	default:
		return SetupReview{}, errors.New("unknown setup provider")
	}
	return result, nil
}

// OpenCompletedSetup starts a fresh session on the reviewed route without
// following later defaults or inheriting editing grants.
func OpenCompletedSetup(ctx context.Context, cfg Config, pin PinnedModelRoute) (*Session, error) {
	switch pin.Provider {
	case CustomKind:
		return openCompletedCustomSetup(ctx, cfg, pin)
	case "chatgpt":
		return openCompletedChatGPTSetup(ctx, cfg, pin)
	case "openai":
		return openCompletedAPISetup(ctx, cfg, pin)
	default:
		return nil, errors.New("unknown setup provider")
	}
}
