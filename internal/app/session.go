// Package app opens coding sessions and runs turns without a CLI or terminal.
package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"syscall"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/broker"
	"thrasymedes/internal/session"
	"thrasymedes/internal/textsafe"
)

var validModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,199}$`)

type Config struct {
	Workspace, Model, OpenAIKey, ProjectCheck string
	Provider                                  string
	ExplicitModel, Resume                     bool
	SessionID                                 string
	Transport                                 http.RoundTripper
}

type Session struct {
	log     *session.Log
	tools   *broker.Workspace
	model   agent.Provider
	secrets []string
}

func Open(cfg Config) (*Session, error) {
	workspace := cfg.Workspace
	var err error
	if workspace == "" {
		workspace, err = os.Getwd()
	}
	if err == nil {
		workspace, err = filepath.Abs(workspace)
	}
	if err == nil {
		workspace, err = filepath.EvalSymlinks(workspace)
	}
	if err != nil {
		return nil, errors.New("could not determine the workspace directory")
	}
	route, err := resolveRoute(cfg, workspace)
	if err != nil {
		return nil, err
	}
	if route.model != "" {
		cfg.Model = route.model
	}
	if textsafe.ContainsSecret(workspace, route.secrets...) {
		return nil, errors.New("could not determine the workspace directory")
	}
	tools, err := broker.Open(workspace, cfg.ProjectCheck, route.secrets...)
	if err != nil {
		return nil, err
	}
	s := &Session{tools: tools, secrets: route.secrets}
	opened := false
	defer func() {
		if !opened {
			s.Close()
		}
	}()
	identity, err := tools.Identity()
	if err != nil {
		return nil, errors.New("could not identify the workspace directory")
	}
	st := identity.Sys().(*syscall.Stat_t)
	header := session.Header{Workspace: workspace, Device: uint64(st.Dev), Inode: uint64(st.Ino),
		Provider: route.provider, Endpoint: route.endpoint, Account: route.account, Model: cfg.Model,
		CheckDigest: tools.CheckDigest(), CredentialFingerprint: route.credentialFingerprint}
	if cfg.Resume {
		s.log, err = session.Open(cfg.SessionID, identity)
	} else {
		s.log, err = session.Create(header, identity)
	}
	if err != nil {
		return nil, err
	}
	if cfg.Resume {
		if err := checkResume(s.log.Header, header, cfg.ExplicitModel, route.secrets); err != nil {
			return nil, err
		}
	}
	s.model = route.newModel(s.log.Header.Model)
	opened = true
	return s, nil
}

func checkResume(saved, selected session.Header, explicitModel bool, secrets []string) error {
	switch {
	case selected.Workspace != saved.Workspace || selected.Device != saved.Device || selected.Inode != saved.Inode:
		return errors.New("session workspace differs; resume from the original workspace directory")
	case selected.CredentialFingerprint != saved.CredentialFingerprint:
		return errors.New("session OpenAI credential differs or is unbound; use the original credential or start a new session")
	case saved.Provider != selected.Provider || !validModel.MatchString(saved.Model) || textsafe.ContainsSecret(saved.Model, secrets...) ||
		(explicitModel && selected.Model != saved.Model):
		return errors.New("session model route differs; omit --model or use the original model")
	case selected.CheckDigest != saved.CheckDigest:
		return errors.New("session project check differs; set THRAS_PROJECT_CHECK to the original argv or leave it unset if originally disabled")
	}
	return nil
}

func (s *Session) Close() {
	if s.log != nil {
		_ = s.log.Close()
	}
	_ = s.tools.Close()
}

func (s *Session) ID() string { return s.log.ID }

func (s *Session) UnknownOutcomes() ([]session.Unknown, error) {
	_, unknown, err := s.log.History()
	return unknown, err
}

// Turn restores context and records the task and its outcome. It returns an
// error instead of a finish event if the session could not be read or written.
func (s *Session) Turn(ctx context.Context, prompt string, approve agent.Approve,
	present func(session.Event, any) error) (session.Event, agent.Outcome, error) {
	history, _, err := s.log.History()
	if err != nil {
		return session.Event{}, agent.Outcome{}, err
	}
	taskID := s.log.NextTaskID()
	emit := func(kind, parent string, data any) (string, error) {
		event, err := s.log.Record(taskID, kind, parent, data)
		if err != nil {
			return "", err
		}
		if present != nil && present(event, data) != nil {
			return "", errors.New("could not present task event")
		}
		return event.ID, nil
	}
	header := s.log.Header
	_, err = emit("task.started", "", struct {
		Workspace string `json:"workspace"`
		Provider  string `json:"provider"`
		Model     string `json:"model"`
	}{header.Workspace, header.Provider, header.Model})
	var outcome agent.Outcome
	if err != nil {
		outcome = agent.Outcome{Status: "failed", Error: err.Error()}
	} else {
		outcome = agent.Turn(ctx, s.model, s.tools, approve, history, textsafe.Redact(prompt, s.secrets...), taskID, emit)
	}
	finished, err := s.log.Record(taskID, "task.finished", taskID, outcome)
	return finished, outcome, err
}
