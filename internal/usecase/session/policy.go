package session

import (
	"context"
	"errors"
	"strings"
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/domain/workflow"
	"thrasymedes/internal/usecase/agent"
)

const (
	AlignmentGate     = "alignment"
	escalationGate    = "sensitive_edit"
	PlanAlignmentGate = "plan_alignment"
	CustomKind        = "openai-chat-completions"
	ChatGPTEndpoint   = "https://api.openai.com/v1"
)

type AlignmentAction struct {
	Prompt     string            `json:"prompt"`
	Decision   workflow.Decision `json:"workflow_decision"`
	RiskDigest string            `json:"sensitive_edit_fingerprint,omitempty"`
}
type AlignmentWait struct{ Gate values.Gate }

func (a *AlignmentWait) Error() string { return string(a.Gate.Status) }
func (s *Session) Alignment() (values.Gate, error) {
	gates, err := s.Log.Gates()
	if err != nil {
		return values.Gate{}, err
	}
	for i := len(gates) - 1; i >= 0; i-- {
		if gates[i].Kind == AlignmentGate || gates[i].Kind == escalationGate || gates[i].Kind == PlanAlignmentGate {
			return gates[i], nil
		}
	}
	return values.Gate{}, nil
}
func selectedPlanning(d workflow.Decision) bool {
	for _, p := range d.Phases {
		if p.Phase == workflow.Investigation || p.Phase == workflow.Spec || p.Phase == workflow.Tickets {
			return true
		}
	}
	return false
}
func headerPointer(h values.Header) *values.Header { return &h }
func headerMode(h values.Header) string {
	if h.WorkspaceMode == "" {
		return values.WorkspaceDirect
	}
	return h.WorkspaceMode
}
func (s *Session) Redact(text string) string { return textsafe.Redact(text, s.Secrets...) }
func (s *Session) Provider(ctx context.Context) (agent.Provider, error) {
	model := s.Model
	if s.PrepareModel != nil {
		var err error
		model, err = s.PrepareModel(ctx, s)
		if err != nil {
			return nil, err
		}
	}
	if model != nil && s.Hooks.BeforeModelRequest != nil {
		model = observedModel{model, s.Hooks.BeforeModelRequest}
	}
	return model, nil
}

type observedModel struct {
	agent.Provider
	hook func(agent.ModelObservation)
}

func (m observedModel) Stream(ctx context.Context, r agent.ModelRequest, delta func(string) error) (*agent.ModelResponse, error) {
	agent.Observe(m.hook, agent.ModelObservation{ToolCount: len(r.Tools)})
	return m.Provider.Stream(ctx, r, delta)
}
func (s *Session) loadGuidance(workspace string, cfg Config) error {
	if s.extensions.LoadGuidance == nil {
		return nil
	}
	return s.extensions.LoadGuidance(s, workspace, cfg)
}
func bindHandoff(cfg *Config, workspace string) (values.Handoff, error) {
	info, err := cfg.Dependencies.InspectWorkspace(workspace)
	if err != nil {
		return values.Handoff{}, errors.New("could not identify the workspace directory")
	}
	h, saved, err := cfg.Dependencies.ReadHandoff(cfg.HandoffID, info)
	if err != nil {
		return values.Handoff{}, err
	}
	if err := cfg.Dependencies.VerifyWorkspace(saved, workspace, info); err != nil {
		return values.Handoff{}, err
	}
	endpointName, _, _ := strings.Cut(saved.Endpoint, " ")
	if (cfg.Provider != "" && cfg.Provider != saved.Provider) || (cfg.Endpoint != "" && (saved.Provider != CustomKind || cfg.Endpoint != endpointName)) || (cfg.ExplicitModel && cfg.Model != saved.Model) {
		return values.Handoff{}, errModelRoute
	}
	cfg.Provider, cfg.Endpoint, cfg.Model, cfg.Saved = saved.Provider, "", saved.Model, &saved
	return h, nil
}
