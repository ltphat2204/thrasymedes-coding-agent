package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"thrasymedes/internal/provider"
	"thrasymedes/internal/session"
	"thrasymedes/internal/textsafe"
)

// SaveHandoff is deliberately local: publishing a developer-authored record
// does not need the source provider or a valid provider credential.
func SaveHandoff(sourceID, decisions, next string, checks []string, openAIKey string) (string, error) {
	workspace, err := os.Getwd()
	if err == nil {
		workspace, err = filepath.EvalSymlinks(workspace)
	}
	if err != nil {
		return "", errors.New("could not determine the workspace directory")
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return "", errors.New("could not identify the workspace directory")
	}
	if sourceID == "" {
		return "", errors.New("provide the source session ID")
	}
	log, err := session.Open(sourceID, info)
	if err != nil {
		return "", err
	}
	defer log.Close()
	if err := checkWorkspace(log.Header, workspace, info); err != nil {
		return "", err
	}
	key := strings.TrimSpace(openAIKey)
	return log.SaveHandoff(textsafe.Redact(decisions, key), textsafe.Redact(next, key), checks)
}

func bindHandoff(cfg *Config, workspace string) (session.Handoff, error) {
	info, err := os.Stat(workspace)
	if err != nil {
		return session.Handoff{}, errors.New("could not identify the workspace directory")
	}
	h, saved, err := session.ReadHandoff(cfg.HandoffID, info)
	if err != nil {
		return session.Handoff{}, err
	}
	if err := checkWorkspace(saved, workspace, info); err != nil {
		return session.Handoff{}, err
	}
	endpointName, _, _ := strings.Cut(saved.Endpoint, " ")
	if (cfg.Provider != "" && cfg.Provider != saved.Provider) ||
		(cfg.Endpoint != "" && (saved.Provider != provider.CustomKind || cfg.Endpoint != endpointName)) ||
		(cfg.ExplicitModel && cfg.Model != saved.Model) {
		return session.Handoff{}, errModelRoute
	}
	cfg.Provider, cfg.Endpoint, cfg.Model, cfg.saved = saved.Provider, "", saved.Model, &saved
	return h, nil
}
