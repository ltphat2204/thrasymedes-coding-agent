package session

import (
	"context"
	"errors"
	"strings"

	"thrasymedes/internal/domain/modelroute"
)

func customSetupConfig(cfg Config) (CustomRoutes, error) {
	if cfg.Dependencies.CanonicalWorkspace == nil || cfg.Dependencies.LoadCustomRoutes == nil {
		return nil, errors.New("custom setup dependencies are unavailable")
	}
	workspace, err := cfg.Dependencies.CanonicalWorkspace(cfg.Workspace)
	if err != nil {
		return nil, err
	}
	return cfg.Dependencies.LoadCustomRoutes(workspace)
}

func CustomSetupEndpoints(cfg Config) []string {
	config, err := customSetupConfig(cfg)
	if err != nil {
		return nil
	}
	return config.CustomSetupEndpoints()
}

func CustomSetupAccount(cfg Config, endpoint string) (modelroute.CustomSetupChoice, error) {
	config, err := customSetupConfig(cfg)
	if err != nil {
		return modelroute.CustomSetupChoice{}, err
	}
	return config.CustomSetupAccount(endpoint)
}

func ReviewCustomSetup(cfg Config, pin PinnedModelRoute, credentialRef string) (func(context.Context) error, error) {
	if pin.Provider != CustomKind || cfg.Resume || cfg.Dependencies.ReadCustomDefault == nil || cfg.Dependencies.CanonicalWorkspace == nil {
		return nil, errors.New("could not review trusted custom setup route")
	}
	workspace, err := cfg.Dependencies.CanonicalWorkspace(cfg.Workspace)
	if err != nil {
		return nil, err
	}
	return cfg.Dependencies.ReadCustomDefault(workspace, modelroute.CustomDefault{Endpoint: pin.Endpoint, Account: pin.Account, Model: pin.Model}, credentialRef)
}

// OpenCompletedCustomSetup revalidates the explicitly reviewed selection;
// it neither follows a different default nor inherits invocation grants.
func OpenCompletedCustomSetup(ctx context.Context, cfg Config, pin PinnedModelRoute) (*Session, error) {
	endpoint, _, ok := strings.Cut(pin.Endpoint, " ")
	if pin.Provider != CustomKind || !ok || !modelroute.Name.MatchString(endpoint) || cfg.Resume {
		return nil, errors.New("invalid reviewed custom setup route")
	}
	cfg.Provider, cfg.Endpoint, cfg.Model = "", endpoint, pin.Model
	cfg.ExplicitModel, cfg.AutoWrite = true, false
	cfg.customSetupPin = &modelroute.CustomDefault{Endpoint: pin.Endpoint, Account: pin.Account, Model: pin.Model}
	return OpenStartup(ctx, cfg)
}
