package provider

import (
	"bytes"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"thrasymedes/internal/textsafe"
)

const CustomKind = "openai-chat-completions"

var (
	customName     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	customModel    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/-]{0,255}$`)
	credentialName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

type customEndpointConfig struct {
	Kind     string `yaml:"kind"`
	BaseURL  string `yaml:"base_url"`
	Disabled bool   `yaml:"disabled"`
}

type customAccountConfig struct {
	Endpoint   string `yaml:"endpoint"`
	Credential string `yaml:"credential"`
	Disabled   bool   `yaml:"disabled"`
}

type customRouteConfig struct {
	Account    string   `yaml:"account"`
	Model      string   `yaml:"model"`
	RoundRobin []string `yaml:"round_robin"`
	Authorized bool     `yaml:"authorized"` // Operator authorization for every pool member.
	Disabled   bool     `yaml:"disabled"`
}

// CustomConfig contains only the user configuration fields relevant to custom
// routes. A workspace cannot opt in to sending user credentials to an origin.
type CustomConfig struct {
	Schema string `yaml:"schema"`
	Model  struct {
		DefaultRoute string `yaml:"default_route"`
	} `yaml:"model"`
	Providers map[string]customEndpointConfig `yaml:"providers"`
	Accounts  map[string]customAccountConfig  `yaml:"accounts"`
	Routes    map[string]customRouteConfig    `yaml:"routes"`
}

func LoadCustomConfig() (*CustomConfig, error) {
	unreadable := errors.New("could not read trusted user config ~/.config/thras/config.yaml")
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil, unreadable
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return nil, unreadable
	}
	filename := filepath.Join(home, ".config", "thras", "config.yaml")
	resolved, err := filepath.EvalSymlinks(filename)
	if errors.Is(err, os.ErrNotExist) {
		return &CustomConfig{}, nil
	}
	if err != nil || resolved != filename {
		return nil, unreadable
	}
	info, err := os.Lstat(filename)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
		return nil, unreadable
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, unreadable
	}
	defer file.Close()
	const maxConfigBytes = 128 << 10
	data, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil || len(data) > maxConfigBytes {
		return nil, unreadable
	}
	invalid := errors.New("invalid user config; use the thras.config/v1 schema in ~/.config/thras/config.yaml")
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var config CustomConfig
	if decoder.Decode(&config) != nil || config.Schema != "thras.config/v1" {
		return nil, invalid
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, invalid
	}
	return &config, nil
}

type CustomRoute struct {
	Endpoint, Account, Model string
	baseURL, credential      string
}

// EndpointIdentity includes the API prefix as well as the origin, so changing
// a configured name's destination cannot retarget a saved route.
func (r CustomRoute) EndpointIdentity() string { return r.Endpoint + " " + r.baseURL }
func (r CustomRoute) Secret() string           { return r.credential }

func (c *CustomConfig) resolveAccount(name string) (CustomRoute, error) {
	account, ok := c.Accounts[name]
	if !ok || !customName.MatchString(name) || account.Disabled || !customName.MatchString(account.Endpoint) {
		return CustomRoute{}, errors.New("custom account is missing, invalid, or disabled")
	}
	endpoint, ok := c.Providers[account.Endpoint]
	if !ok || endpoint.Disabled || endpoint.Kind != CustomKind {
		return CustomRoute{}, errors.New("custom account requires an enabled openai-chat-completions endpoint")
	}
	baseURL, err := customBaseURL(endpoint.BaseURL)
	if err != nil {
		return CustomRoute{}, err
	}
	variable, ok := strings.CutPrefix(account.Credential, "env:")
	if !ok || !credentialName.MatchString(variable) || variable == "OPENAI_API_KEY" {
		return CustomRoute{}, errors.New("custom account requires its own env: credential reference")
	}
	key := os.Getenv(variable)
	if key == "" || len(key) > 4096 || strings.IndexFunc(key, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return CustomRoute{}, errors.New("custom credential is missing or invalid; set the account's configured environment variable")
	}
	if textsafe.ContainsSecret(name, key) || textsafe.ContainsSecret(account.Endpoint, key) || textsafe.ContainsSecret(baseURL, key) {
		return CustomRoute{}, errors.New("custom route must not contain credential material")
	}
	return CustomRoute{Endpoint: account.Endpoint, Account: name, baseURL: baseURL, credential: key}, nil
}

func customBaseURL(raw string) (string, error) {
	invalid := errors.New("custom endpoint requires a trusted HTTPS or numeric loopback HTTP API base without user info, query, or fragment")
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery ||
		strings.ContainsAny(raw, "#%\\") || strings.IndexFunc(raw, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return "", invalid
	}
	u.Host = strings.ToLower(u.Host)
	ip, _ := netip.ParseAddr(u.Hostname())
	if u.Scheme != "https" && (u.Scheme != "http" || !ip.IsLoopback()) {
		return "", invalid
	}
	prefix := strings.TrimRight(u.Path, "/")
	if prefix != "" && prefix != path.Clean(prefix) {
		return "", invalid
	}
	u.Path = prefix
	return u.String(), nil
}

// CustomSelection contains either one direct route or the eligible, ordered
// routes of a pool. Resolving configuration does not allocate an assignment.
type CustomSelection struct {
	PoolAlias string
	Routes    []CustomRoute
}

// ResolveRoute returns found even on an invalid configured selection, so an
// explicit route never falls through to an unrelated provider.
func (c *CustomConfig) ResolveRoute(alias string, explicit bool) (selection CustomSelection, found bool, err error) {
	if !explicit {
		alias = c.Model.DefaultRoute
		if alias == "" {
			return CustomSelection{}, false, nil
		}
	}
	r, ok := c.Routes[alias]
	if !ok {
		if !explicit {
			return CustomSelection{}, true, errors.New("configured default model route does not exist")
		}
		return CustomSelection{}, false, nil
	}
	if !customName.MatchString(alias) || r.Disabled {
		return CustomSelection{}, true, errors.New("configured model route is invalid or disabled")
	}
	if r.RoundRobin != nil || r.Authorized {
		routes, err := c.poolRoutes(r)
		return CustomSelection{PoolAlias: alias, Routes: routes}, true, err
	}
	route, err := c.resolveAccount(r.Account)
	if err != nil {
		return CustomSelection{}, true, err
	}
	route, err = route.withModel(r.Model)
	return CustomSelection{Routes: []CustomRoute{route}}, true, err
}

// ResolvePinnedRoute uses the original account and trusted destination, not
// the mutable route aliases. Reloading the account allows credential renewal.
func (c *CustomConfig) ResolvePinnedRoute(account, endpoint, model string) (CustomRoute, error) {
	unavailable := errors.New("pinned custom route is unavailable; restore its original account, endpoint and credential configuration")
	route, err := c.resolveAccount(account)
	if err != nil || route.EndpointIdentity() != endpoint {
		return CustomRoute{}, unavailable
	}
	route, err = route.withModel(model)
	if err != nil {
		return CustomRoute{}, unavailable
	}
	return route, nil
}

func (r CustomRoute) withModel(model string) (CustomRoute, error) {
	if !customModel.MatchString(model) || textsafe.ContainsSecret(model, r.credential) {
		return CustomRoute{}, errors.New("custom route requires a valid model ID in user configuration")
	}
	r.Model = model
	return r, nil
}

func (c *CustomConfig) catalogRoute(endpoint string) (CustomRoute, error) {
	var account string
	for name, entry := range c.Accounts {
		if entry.Endpoint != endpoint || entry.Disabled {
			continue
		}
		if account != "" {
			return CustomRoute{}, errors.New("custom endpoint model catalog is ambiguous; configure one enabled account for the endpoint")
		}
		account = name
	}
	if account == "" {
		return CustomRoute{}, errors.New("no enabled custom account configured for this endpoint")
	}
	return c.resolveAccount(account)
}
