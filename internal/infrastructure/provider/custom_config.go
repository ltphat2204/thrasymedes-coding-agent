package provider

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"
	"thrasymedes/internal/usecase/modelroute"
)

const CustomKind = modelroute.CustomKind

var ErrInvalidCustomConfig = errors.New("invalid user config; use the thras.config/v1 schema in ~/.config/thras/config.yaml")
var customName = modelroute.Name
var customModel = modelroute.Model

type CustomConfig modelroute.Config
type ContextLimit = modelroute.ContextLimit

func LoadCustomConfig(workspace string) (*CustomConfig, error) {
	unreadable := errors.New("could not read trusted user config ~/.config/thras/config.yaml")
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil, unreadable
	}
	if workspace == "" {
		workspace, err = os.Getwd()
		if err != nil {
			return nil, unreadable
		}
	}
	if !outsideWorkspace(filepath.Join(home, ".config", "thras"), workspace) {
		return nil, unreadable
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil || !outsideWorkspace(filepath.Join(home, ".config", "thras"), workspace) {
		return nil, unreadable
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, unreadable
	}
	defer root.Close()
	if info, err := root.Stat("."); err != nil || !trustedConfigOwner(info) {
		return nil, unreadable
	}
	for _, name := range []string{".config", "thras"} {
		info, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			return &CustomConfig{}, nil
		}
		if err != nil || !info.IsDir() || !trustedConfigOwner(info) {
			return nil, unreadable
		}
		next, err := root.OpenRoot(name)
		if err != nil {
			return nil, unreadable
		}
		defer next.Close()
		if opened, err := next.Stat("."); err != nil || !os.SameFile(info, opened) {
			return nil, unreadable
		}
		root = next
	}
	info, err := root.Lstat("config.yaml")
	if errors.Is(err, os.ErrNotExist) {
		return &CustomConfig{}, nil
	}
	if err != nil || !trustedConfigFile(info) {
		return nil, unreadable
	}
	file, err := root.OpenFile("config.yaml", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, unreadable
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !os.SameFile(info, opened) || !trustedConfigFile(opened) {
		return nil, unreadable
	}
	const maxConfigBytes = 128 << 10
	data, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil || len(data) > maxConfigBytes {
		return nil, unreadable
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var config CustomConfig
	if decoder.Decode(&config) != nil || config.Schema != "thras.config/v1" {
		return &config, ErrInvalidCustomConfig
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return &config, ErrInvalidCustomConfig
	}
	return &config, nil
}
func trustedConfigFile(info os.FileInfo) bool {
	return info.Mode().IsRegular() && trustedConfigOwner(info) && info.Sys().(*syscall.Stat_t).Nlink == 1
}
func trustedConfigOwner(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0022 == 0
}

// SelectionConfig maps trusted config and current environment credentials to a
// pure snapshot. All alias, account, origin and pinned-route rules live inward.
func (c *CustomConfig) SelectionConfig() *modelroute.Config {
	if c == nil {
		return &modelroute.Config{}
	}
	config := modelroute.Config(*c)
	config.Credentials = make(map[string]string)
	for _, account := range c.Accounts {
		if variable, ok := strings.CutPrefix(account.Credential, "env:"); ok {
			config.Credentials[variable] = os.Getenv(variable)
		}
	}
	return &config
}

// CustomRoute is the transport adapter's private credential-bearing binding.
type CustomRoute struct {
	Endpoint, Account, Model string
	baseURL, credential      string
	quotaScope               string
}

func AdaptCustomRoute(r modelroute.Route) CustomRoute {
	return CustomRoute{Endpoint: r.Endpoint, Account: r.Account, Model: r.Model, baseURL: r.BaseURL, credential: r.Credential, quotaScope: r.QuotaScope}
}
func (r CustomRoute) EndpointIdentity() string { return r.Endpoint + " " + r.baseURL }
func (r CustomRoute) Secret() string           { return r.credential }
