package session

import (
	"context"
	"errors"

	"thrasymedes/internal/domain/modelroute"
	"thrasymedes/internal/domain/textsafe"
)

var errNoStartupDefault = errors.New("No saved default model route; choose a route to set up")
var errOpenAIKeyRequired = errors.New("set OPENAI_API_KEY to use the OpenAI Responses provider")

type routePrerequisiteError struct{ error }

func (e routePrerequisiteError) Unwrap() error { return e.error }

// StartupAssessment describes local readiness only. It does not contain
// credentials, transport constructors or a session/journal handle.
type StartupAssessment struct {
	Route  PinnedModelRoute
	Ready  bool
	Reason string
}

// AssessStartup checks only bounded local route/config/credential metadata.
// It never opens resources belonging to a session or prepares a remote model.
func AssessStartup(ctx context.Context, cfg Config) (StartupAssessment, error) {
	if err := ctx.Err(); err != nil {
		return StartupAssessment{}, err
	}
	if err := validateExecutionModes(cfg); err != nil {
		return StartupAssessment{}, err
	}
	if cfg.Dependencies.CanonicalWorkspace == nil {
		return StartupAssessment{}, errors.New("session dependencies are required")
	}
	workspace, err := cfg.Dependencies.CanonicalWorkspace(cfg.Workspace)
	if err != nil {
		return StartupAssessment{}, err
	}
	cfg.requireStartupRoute = true
	route, err := resolveRoute(cfg, workspace)
	if err != nil {
		var prerequisite routePrerequisiteError
		explicit := cfg.Provider != "" || cfg.Endpoint != "" || cfg.ExplicitModel
		missingCredential := errors.Is(err, errOpenAIKeyRequired) || errors.Is(err, modelroute.ErrCredentialUnavailable) || errors.As(err, &prerequisite)
		if explicit && !missingCredential {
			return StartupAssessment{}, err
		}
		return StartupAssessment{Reason: err.Error()}, nil
	}
	if textsafe.ContainsSecret(workspace, route.secrets...) {
		return StartupAssessment{}, errors.New("workspace path contains private credential data; choose a different workspace")
	}
	return StartupAssessment{Ready: true, Route: startupRouteIdentity(cfg, route)}, nil
}

func startupRouteIdentity(cfg Config, route resolvedRoute) PinnedModelRoute {
	model := route.model
	if model == "" {
		model = cfg.Model
	}
	if route.provider == "openai" {
		route.endpoint, route.account = modelroute.APIEndpoint, modelroute.APIAccount
	}
	return PinnedModelRoute{Provider: route.provider, Endpoint: route.endpoint, Account: route.account, Model: model}
}

func resolveOpenRoute(cfg Config, workspace string) (resolvedRoute, error) {
	route, err := resolveRoute(cfg, workspace)
	if err != nil || cfg.assessedStartupRoute == nil {
		return route, err
	}
	identity := startupRouteIdentity(cfg, route)
	if identity != *cfg.assessedStartupRoute {
		return resolvedRoute{}, errors.New("startup route changed after assessment; restart and review the route again")
	}
	route.endpoint, route.account = identity.Endpoint, identity.Account
	return route, nil
}

// SaveDefaultRoute is bound to the exact trusted configuration read for review.
type SaveDefaultRoute func(context.Context, modelroute.APIDefault) error

// ReviewAPISetup returns a completion action bound to the reviewed route and
// configuration version. It never transfers invocation editing grants.
func ReviewAPISetup(ctx context.Context, cfg Config, pin PinnedModelRoute) (func(context.Context) error, error) {
	cfg.Provider, cfg.Model, cfg.ExplicitModel = "openai", pin.Model, true
	assessment, err := AssessStartup(ctx, cfg)
	if err != nil || !assessment.Ready || assessment.Route != pin {
		return nil, errors.New("OpenAI route is not locally ready; reselect the account and model")
	}
	workspace, err := cfg.Dependencies.CanonicalWorkspace(cfg.Workspace)
	if err != nil || cfg.Dependencies.ReadDefaultRoute == nil {
		return nil, errors.New("could not review trusted user configuration")
	}
	save, err := cfg.Dependencies.ReadDefaultRoute(workspace)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) error {
		return save(ctx, modelroute.APIDefault{Endpoint: pin.Endpoint, Account: pin.Account, Model: pin.Model})
	}, nil
}

// OpenCompletedAPISetup opens only the explicitly reviewed API route, after
// the caller has confirmed successful publication. A later default edit does
// not redirect this startup. Setup never supplies editing authority.
func OpenCompletedAPISetup(ctx context.Context, cfg Config, pin PinnedModelRoute) (*Session, error) {
	route := modelroute.APIDefault{Endpoint: pin.Endpoint, Account: pin.Account, Model: pin.Model}
	if pin.Provider != "openai" || !route.Valid() || cfg.Resume {
		return nil, errors.New("invalid reviewed OpenAI setup route")
	}
	cfg.Provider, cfg.Endpoint, cfg.Model = pin.Provider, "", pin.Model
	cfg.ExplicitModel, cfg.pinDirectAPI, cfg.AutoWrite = true, true, false
	return OpenStartup(ctx, cfg)
}

// OpenAssessedStartup refuses to create a session if local resolution no
// longer selects the exact identity returned by assessment.
func OpenAssessedStartup(ctx context.Context, cfg Config, pin PinnedModelRoute) (*Session, error) {
	if cfg.Resume || pin.Provider == "" {
		return nil, errors.New("invalid assessed startup route")
	}
	cfg.assessedStartupRoute = &pin
	return OpenStartup(ctx, cfg)
}

// OpenStartup revalidates the route using the fresh-session lifecycle. If the
// saved selection disappears after assessment it must not fall back to the
// CLI's implicit API route.
func OpenStartup(ctx context.Context, cfg Config) (*Session, error) {
	cfg.requireStartupRoute = true
	return Open(ctx, cfg)
}
