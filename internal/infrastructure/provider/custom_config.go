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
	"syscall"

	"go.yaml.in/yaml/v3"

	"thrasymedes/internal/domain/textsafe"
)

const CustomKind = "openai-chat-completions"

var ErrInvalidCustomConfig = errors.New("invalid user config; use the thras.config/v1 schema in ~/.config/thras/config.yaml")

var (
	customName     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	customModel    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/-]{0,255}$`)
	credentialName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

type customEndpointConfig struct {
	Kind        string `yaml:"kind"`
	BaseURL     string `yaml:"base_url"`
	ToolSupport string `yaml:"tool_support"`
	Disabled    bool   `yaml:"disabled"`
}

type customAccountConfig struct {
	Endpoint   string `yaml:"endpoint"`
	Credential string `yaml:"credential"`
	QuotaScope string `yaml:"quota_scope"`
	Disabled   bool   `yaml:"disabled"`
}

type customRouteConfig struct {
	Account     string   `yaml:"account"`
	Model       string   `yaml:"model"`
	ToolSupport string   `yaml:"tool_support"`
	RoundRobin  []string `yaml:"round_robin"`
	Authorized  bool     `yaml:"authorized"` // Operator authorization for every pool member.
	Disabled    bool     `yaml:"disabled"`
}

// CustomConfig contains only the user configuration fields relevant to custom
// routes. A workspace cannot opt in to sending user credentials to an origin.
type CustomConfig struct {
	Schema string `yaml:"schema"`
	Model  struct {
		DefaultRoute string `yaml:"default_route"`
	} `yaml:"model"`
	Providers     map[string]customEndpointConfig `yaml:"providers"`
	Accounts      map[string]customAccountConfig  `yaml:"accounts"`
	Routes        map[string]customRouteConfig    `yaml:"routes"`
	ContextLimits []ContextLimit                  `yaml:"context_limits"`
}

type ContextLimit struct {
	Provider      string `yaml:"provider"`
	Endpoint      string `yaml:"endpoint"`
	Account       string `yaml:"account"`
	Model         string `yaml:"model"`
	ContextWindow int    `yaml:"context_window"`
	OutputLimit   int    `yaml:"output_limit"`
	SoftPercent   int    `yaml:"soft_percent"`
}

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

type CustomRoute struct {
	Endpoint, Account, Model string
	baseURL, credential      string
	quotaScope               string
}

// EndpointIdentity includes the API prefix as well as the origin, so changing
// a configured name's destination cannot retarget a saved route.
func (r CustomRoute) EndpointIdentity() string { return r.Endpoint + " " + r.baseURL }
func (r CustomRoute) Secret() string           { return r.credential }

func (c *CustomConfig) resolveAccount(name string) (CustomRoute, error) {
	route, err := c.loadAccount(name)
	if err != nil {
		return CustomRoute{}, err
	}
	return route, c.checkDistinctCredential(route)
}

func (c *CustomConfig) checkDistinctCredential(route CustomRoute) error {
	origin := customOriginIdentity(route.baseURL)
	ref := c.Accounts[route.Account].Credential
	for name, other := range c.Accounts {
		endpoint := c.Providers[other.Endpoint]
		if name == route.Account || other.Disabled || endpoint.Disabled || endpoint.Kind != CustomKind {
			continue
		}
		base, err := customBaseURL(endpoint.BaseURL)
		if err != nil || customOriginIdentity(base) == origin {
			continue
		}
		variable, ok := strings.CutPrefix(other.Credential, "env:")
		if ok && credentialName.MatchString(variable) && (other.Credential == ref || os.Getenv(variable) == route.credential) {
			return errors.New("custom accounts on distinct endpoint origins must not share credentials")
		}
	}
	return nil
}

func (c *CustomConfig) loadAccount(name string) (CustomRoute, error) {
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
	scope := "custom-origin-account\x00" + customOriginIdentity(baseURL) + "\x00" + name
	if account.QuotaScope != "" {
		if !customName.MatchString(account.QuotaScope) || textsafe.ContainsSecret(account.QuotaScope, key) {
			return CustomRoute{}, errors.New("invalid custom quota_scope; use a non-secret scope name")
		}
		scope = "custom-explicit\x00" + account.QuotaScope
	}
	return CustomRoute{Endpoint: account.Endpoint, Account: name, baseURL: baseURL, credential: key, quotaScope: scope}, nil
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

// CustomSelection contains one explicitly selected route.
type CustomSelection struct {
	Route     CustomRoute
	PlanModel string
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
		return CustomSelection{}, true, errors.New("round_robin routes are no longer supported; select a direct provider or endpoint and model instead")
	}
	account := c.Accounts[r.Account]
	if strings.HasPrefix(account.Credential, "chatgpt-plan:") {
		endpoint := c.Providers[account.Endpoint]
		if !customName.MatchString(r.Account) || account.Disabled || !customName.MatchString(account.Endpoint) || endpoint.Disabled ||
			account.Credential != "chatgpt-plan:active" || endpoint.Kind != "openai-responses" || endpoint.BaseURL != ChatGPTEndpoint || !customModel.MatchString(r.Model) {
			return CustomSelection{}, true, errors.New("named ChatGPT route requires the active plan, fixed OpenAI Responses endpoint, and a valid model ID")
		}
		return CustomSelection{PlanModel: r.Model}, true, nil
	}
	route, err := c.resolveAccount(r.Account)
	if err != nil {
		return CustomSelection{}, true, err
	}
	route, err = route.withModel(r.Model)
	return CustomSelection{Route: route}, true, err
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

func (c *CustomConfig) ResolveEndpointRoute(endpoint, model string) (CustomRoute, error) {
	route, err := c.catalogRoute(endpoint)
	if err != nil {
		return CustomRoute{}, err
	}
	return route.withModel(model)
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
