package session

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type setupPlanAccount string

func (a setupPlanAccount) AccountID() string { return string(a) }
func (setupPlanAccount) RequirePlan() error  { return nil }
func (setupPlanAccount) Secrets() []string   { return nil }

func TestReviewSetupRefusesChangedPlanAccount(t *testing.T) {
	cfg := Config{Dependencies: Dependencies{
		CanonicalWorkspace: func(string) (string, error) { return "/workspace", nil },
		LoadPlanConnection: func(string) (PlanConnection, error) { return setupPlanAccount("active-other"), nil },
	}}
	review, err := ReviewSetup(context.Background(), cfg, SetupSelection{Route: "chatgpt", Model: "chosen-model", ExpectedPlanAccount: "confirmed-account"})
	if !errors.Is(err, ErrSetupAccountChanged) || review.Ready || review.Save != nil {
		t.Fatalf("review permitted a different active account: %+v, %v", review, err)
	}
}

type startupRoutes struct {
	CustomRoutes
	model string
}

func (r startupRoutes) HasDefaultRoute() bool { return true }
func (r startupRoutes) ResolveRoute(string, bool) (RouteSelection, bool, error) {
	return RouteSelection{APIModel: r.model}, true, nil
}

func TestOpenStartupRefusesChangedAssessedRoute(t *testing.T) {
	ctx := context.Background()
	model := "first-model"
	cfg := Config{OpenAIKey: "offline-key", Dependencies: Dependencies{
		CanonicalWorkspace: func(string) (string, error) { return "/workspace", nil },
		LoadCustomRoutes:   func(string) (CustomRoutes, error) { return startupRoutes{model: model}, nil },
	}}
	// Workspace and journal ports are intentionally unset: mismatch must be
	// rejected before Open can use either of them.
	assessed, err := AssessStartup(ctx, cfg)
	if err != nil || !assessed.Ready || assessed.Route.Model != "first-model" {
		t.Fatalf("assessment = %+v, %v", assessed, err)
	}
	model = "second-model"
	s, err := OpenAssessedStartup(ctx, cfg, assessed.Route)
	if s != nil || err == nil || !strings.Contains(err.Error(), "route changed") {
		t.Fatalf("open = %v, %v", s, err)
	}
}
