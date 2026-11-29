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
	model := route.model
	if model == "" {
		model = cfg.Model
	}
	return StartupAssessment{Ready: true, Route: PinnedModelRoute{
		Provider: route.provider, Endpoint: route.endpoint, Account: route.account, Model: model,
	}}, nil
}

// OpenStartup revalidates the route using the fresh-session lifecycle. If the
// saved selection disappears after assessment it must not fall back to the
// CLI's implicit API route.
func OpenStartup(ctx context.Context, cfg Config) (*Session, error) {
	cfg.requireStartupRoute = true
	return Open(ctx, cfg)
}
