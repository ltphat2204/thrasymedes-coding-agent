// Package app opens M0 coding sessions and runs turns without a CLI or terminal.
package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/broker"
	"thrasymedes/internal/provider"
	"thrasymedes/internal/session"
	"thrasymedes/internal/textsafe"
)

var validModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,199}$`)

type Config struct {
	Workspace, Model, OpenAIKey, ProjectCheck string
	ExplicitModel, Resume                     bool
	SessionID                                 string
	Transport                                 http.RoundTripper
}

type Session struct {
	log    *session.Log
	tools  *broker.Workspace
	model  agent.Provider
	secret string
}

func Open(cfg Config) (*Session, error) {
	key := strings.TrimSpace(cfg.OpenAIKey)
	if key == "" {
		return nil, errors.New("set OPENAI_API_KEY to use the OpenAI Responses provider")
	}
	if !validModel.MatchString(cfg.Model) || strings.Contains(cfg.Model, key) {
		return nil, errors.New("invalid OpenAI model ID; specify a supported Responses model with --model")
	}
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
	if err != nil || strings.Contains(workspace, key) {
		return nil, errors.New("could not determine the workspace directory")
	}
	tools, err := broker.Open(workspace, key, cfg.ProjectCheck)
	if err != nil {
		return nil, err
	}
	s := &Session{tools: tools, secret: key}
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
		Provider: "openai", Model: cfg.Model, CheckDigest: tools.CheckDigest(),
		CredentialFingerprint: fmt.Sprintf("%x", sha256.Sum256([]byte("thras/openai/credential/v1\x00"+key)))}
	if cfg.Resume {
		s.log, err = session.Open(cfg.SessionID, identity)
	} else {
		s.log, err = session.Create(header, identity)
	}
	if err != nil {
		return nil, err
	}
	if cfg.Resume {
		if err := checkResume(s.log.Header, header, cfg.ExplicitModel, key); err != nil {
			return nil, err
		}
	}
	s.model = provider.NewOpenAI(s.log.Header.Model, key, cfg.Transport)
	opened = true
	return s, nil
}

func checkResume(saved, selected session.Header, explicitModel bool, key string) error {
	switch {
	case selected.Workspace != saved.Workspace || selected.Device != saved.Device || selected.Inode != saved.Inode:
		return errors.New("session workspace differs; resume from the original workspace directory")
	case selected.CredentialFingerprint != saved.CredentialFingerprint:
		return errors.New("session OpenAI credential differs or is unbound; use the original credential or start a new session")
	case saved.Provider != selected.Provider || !validModel.MatchString(saved.Model) || strings.Contains(saved.Model, key) ||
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
		outcome = agent.Turn(ctx, s.model, s.tools, approve, history, textsafe.Redact(prompt, s.secret), taskID, emit)
	}
	finished, err := s.log.Record(taskID, "task.finished", taskID, outcome)
	return finished, outcome, err
}
