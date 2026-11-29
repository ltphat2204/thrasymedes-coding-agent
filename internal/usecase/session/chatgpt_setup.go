package session

import (
	"context"
	"errors"

	"thrasymedes/internal/domain/modelroute"
)

type SavePlanDefault func(context.Context, modelroute.ChatGPTDefault) error

func ReviewChatGPTSetup(ctx context.Context, cfg Config, pin PinnedModelRoute) (func(context.Context) error, error) {
	route := chatGPTSetupDefault(pin)
	if pin.Provider != "chatgpt" || !route.Valid() || cfg.Dependencies.ReadPlanDefault == nil {
		return nil, errors.New("could not review ChatGPT default")
	}
	cfg = withChatGPTSetup(cfg, pin)
	assessment, err := AssessStartup(ctx, cfg)
	if err != nil || !assessment.Ready || assessment.Route != pin {
		return nil, errors.New("ChatGPT route is not locally ready; reselect the account and model")
	}
	workspace, err := cfg.Dependencies.CanonicalWorkspace(cfg.Workspace)
	if err != nil {
		return nil, errors.New("could not review trusted user configuration")
	}
	save, err := cfg.Dependencies.ReadPlanDefault(workspace)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) error {
		assessment, err := AssessStartup(ctx, cfg)
		if err != nil || !assessment.Ready || assessment.Route != pin {
			return errors.New("reviewed ChatGPT account is no longer locally ready; reselect the account and model")
		}
		return save(ctx, route)
	}, nil
}

func OpenCompletedChatGPTSetup(ctx context.Context, cfg Config, pin PinnedModelRoute) (*Session, error) {
	if pin.Provider != "chatgpt" || !chatGPTSetupDefault(pin).Valid() || cfg.Resume {
		return nil, errors.New("invalid reviewed ChatGPT setup route")
	}
	return OpenStartup(ctx, withChatGPTSetup(cfg, pin))
}

func chatGPTSetupDefault(pin PinnedModelRoute) modelroute.ChatGPTDefault {
	return modelroute.ChatGPTDefault{Endpoint: pin.Endpoint, Account: pin.Account, Model: pin.Model}
}

func withChatGPTSetup(cfg Config, pin PinnedModelRoute) Config {
	cfg.Provider, cfg.Endpoint, cfg.Model = pin.Provider, "", pin.Model
	cfg.ExplicitModel, cfg.AutoWrite, cfg.startupPlanAccount = true, false, pin.Account
	return cfg
}
