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
	saved                                     *session.Header
}

type Session struct {
	log          *session.Log
	tools        *broker.Workspace
	model        agent.Provider
	prepareModel func(context.Context, *Session) (agent.Provider, error)
	secrets      []string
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
	s := &Session{}
	opened := false
	defer func() {
		if !opened {
			s.Close()
		}
	}()
	var workspaceInfo os.FileInfo
	if cfg.Resume {
		workspaceInfo, err = os.Stat(workspace)
		if err != nil {
			return nil, errors.New("could not identify the workspace directory")
		}
		s.log, err = session.Open(cfg.SessionID, workspaceInfo)
		if err != nil {
			return nil, err
		}
		saved := &s.log.Header
		if err := checkWorkspace(*saved, workspace, workspaceInfo); err != nil {
			return nil, err
		}
		if (cfg.Provider != "" && cfg.Provider != saved.Provider) ||
			(cfg.ExplicitModel && cfg.Model != saved.Model) {
			return nil, errModelRoute
		}
		cfg.Provider, cfg.Model, cfg.saved = saved.Provider, saved.Model, saved
	}
	route, err := resolveRoute(cfg, workspace)
	if err != nil {
		return nil, err
	}
	if pool := route.pool; pool.PoolAlias != "" {
		workspaceInfo, err = os.Stat(workspace)
		if err != nil {
			return nil, errors.New("could not identify the workspace directory")
		}
		err = session.AssignPool(workspaceInfo, pool.PoolAlias, func(cursor uint64) (*session.Log, uint64, error) {
			selected, next := pool.NextPoolRoute(cursor)
			if err := selected.CheckCooldown(workspace); err != nil {
				return nil, cursor, err
			}
			err := s.openRoute(cfg, workspace, bindCustomRoute(selected, workspace, cfg.Transport))
			return s.log, next, err
		})
	} else {
		err = s.openRoute(cfg, workspace, route)
	}
	if err != nil {
		return nil, err
	}
	opened = true
	return s, nil
}

func (s *Session) openRoute(cfg Config, workspace string, route resolvedRoute) error {
	if route.model != "" {
		cfg.Model = route.model
	}
	if textsafe.ContainsSecret(workspace, route.secrets...) {
		return errors.New("could not determine the workspace directory")
	}
	tools, err := broker.Open(workspace, cfg.ProjectCheck, route.secrets...)
	if err != nil {
		return err
	}
	s.tools, s.secrets = tools, route.secrets
	identity, err := tools.Identity()
	if err != nil {
		return errors.New("could not identify the workspace directory")
	}
	st := identity.Sys().(*syscall.Stat_t)
	header := session.Header{Workspace: workspace, Device: uint64(st.Dev), Inode: uint64(st.Ino),
		Provider: route.provider, Endpoint: route.endpoint, Account: route.account, Model: cfg.Model,
		CheckDigest: tools.CheckDigest(), CredentialFingerprint: route.credentialFingerprint}
	if cfg.Resume {
		if err := checkWorkspace(*cfg.saved, workspace, identity); err != nil {
			return err
		}
		if err := checkResume(*cfg.saved, header, route.secrets); err != nil {
			return err
		}
	} else {
		s.log, err = session.Create(header, identity)
		if err != nil {
			return err
		}
	}
	if route.newModel != nil {
		s.model = route.newModel(s.log.Header.Model)
	}
	s.prepareModel = route.prepareModel
	return nil
}

var errModelRoute = errors.New("session model route differs; omit --provider and --model or use the original route")

func checkWorkspace(saved session.Header, workspace string, identity os.FileInfo) error {
	st := identity.Sys().(*syscall.Stat_t)
	if workspace != saved.Workspace || uint64(st.Dev) != saved.Device || uint64(st.Ino) != saved.Inode {
		return errors.New("session workspace differs; resume from the original workspace directory")
	}
	return nil
}

func checkResume(saved, selected session.Header, secrets []string) error {
	switch {
	case selected.CredentialFingerprint != saved.CredentialFingerprint:
		return errors.New("session OpenAI credential differs or is unbound; use the original credential or start a new session")
	case saved.Provider != selected.Provider || saved.Endpoint != selected.Endpoint || saved.Account != selected.Account ||
		saved.Model != selected.Model || textsafe.ContainsSecret(saved.Model, secrets...):
		return errModelRoute
	case selected.CheckDigest != saved.CheckDigest:
		return errors.New("session project check differs; set THRAS_PROJECT_CHECK to the original argv or leave it unset if originally disabled")
	}
	return nil
}

func (s *Session) Close() {
	if s.log != nil {
		_ = s.log.Close()
	}
	if s.tools != nil {
		_ = s.tools.Close()
	}
}

func (s *Session) ID() string { return s.log.ID }

func (s *Session) Route() (provider, endpoint, model string) {
	h := s.log.Header
	return h.Provider, h.Endpoint, h.Model
}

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
		model := s.model
		if s.prepareModel != nil {
			model, err = s.prepareModel(ctx, s)
		}
		switch {
		case err != nil && errors.Is(ctx.Err(), context.Canceled):
			outcome = agent.Outcome{Status: "stopped", Error: "turn cancelled"}
		case err != nil:
			outcome = agent.Outcome{Status: "failed", Error: err.Error()}
		default:
			outcome = agent.Turn(ctx, model, s.tools, approve, history, textsafe.Redact(prompt, s.secrets...), taskID, emit)
		}
	}
	finished, err := s.log.Record(taskID, "task.finished", taskID, outcome)
	return finished, outcome, err
}
