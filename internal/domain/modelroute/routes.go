// Package modelroute owns pure selection rules for trusted custom routes.
// Config/credential loading and model construction belong to adapters.
package modelroute

import (
	"errors"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"thrasymedes/internal/domain/textsafe"
)

const CustomKind = "openai-chat-completions"
const ChatGPTEndpoint = "https://api.openai.com/v1"

var (
	Name           = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	Model          = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/-]{0,255}$`)
	DirectModel    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,199}$`)
	credentialName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// ErrCredentialUnavailable distinguishes an otherwise selected route with an
// unavailable local credential from an invalid explicit route selection.
var ErrCredentialUnavailable = errors.New("custom credential is missing or invalid; set the account's configured environment variable")

type Endpoint struct {
	Kind        string `yaml:"kind"`
	BaseURL     string `yaml:"base_url"`
	ToolSupport string `yaml:"tool_support"`
	Disabled    bool   `yaml:"disabled"`
}
type Account struct {
	Endpoint   string `yaml:"endpoint"`
	Credential string `yaml:"credential"`
	QuotaScope string `yaml:"quota_scope"`
	Disabled   bool   `yaml:"disabled"`
}
type Alias struct {
	Account     string   `yaml:"account"`
	Model       string   `yaml:"model"`
	ToolSupport string   `yaml:"tool_support"`
	RoundRobin  []string `yaml:"round_robin"`
	Authorized  bool     `yaml:"authorized"`
	Disabled    bool     `yaml:"disabled"`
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

// APIDefault is the non-secret binding for the built-in Responses route.
const APIEndpoint = "https://api.openai.com/v1"
const APIAccount = "env:OPENAI_API_KEY"

type APIDefault struct {
	Endpoint string `yaml:"endpoint"`
	Account  string `yaml:"account"`
	Model    string `yaml:"model"`
}

func (r APIDefault) Valid() bool {
	return r.Endpoint == APIEndpoint && r.Account == APIAccount && DirectModel.MatchString(r.Model)
}

// CustomDefault binds a trusted account, canonical endpoint identity and model.
// It does not provision an account or authorize an endpoint.
type CustomDefault struct {
	Endpoint string `yaml:"endpoint"`
	Account  string `yaml:"account"`
	Model    string `yaml:"model"`
}

type Config struct {
	Schema string `yaml:"schema"`
	Model  struct {
		DefaultRoute   string          `yaml:"default_route"`
		OpenAIDefault  *APIDefault     `yaml:"openai_default"`
		ChatGPTDefault *ChatGPTDefault `yaml:"chatgpt_default"`
		CustomDefault  *CustomDefault  `yaml:"custom_default"`
	} `yaml:"model"`
	Providers     map[string]Endpoint `yaml:"providers"`
	Accounts      map[string]Account  `yaml:"accounts"`
	Routes        map[string]Alias    `yaml:"routes"`
	ContextLimits []ContextLimit      `yaml:"context_limits"`
	// Credentials is an ephemeral snapshot supplied by the credential adapter.
	Credentials map[string]string `yaml:"-" json:"-"`
}
type Route struct {
	Endpoint, Account, Model string
	BaseURL                  string
	Credential               string `json:"-" yaml:"-"`
	QuotaScope               string
}

func (r Route) EndpointIdentity() string { return r.Endpoint + " " + r.BaseURL }

type Selection struct {
	Route       Route
	PlanModel   string
	PlanAccount string
	APIModel    string
}

var ErrAmbiguousDefault = errors.New("user configuration has competing model defaults; configure only one")

func (c *Config) DefaultCount() int {
	count := 0
	for _, set := range []bool{c.Model.DefaultRoute != "", c.Model.OpenAIDefault != nil, c.Model.ChatGPTDefault != nil, c.Model.CustomDefault != nil} {
		if set {
			count++
		}
	}
	return count
}

// ResolveRoute returns found even for invalid configured selections: there is
// no fallback to an unrelated provider after the developer selected a route.
func (c *Config) ResolveRoute(alias string, explicit bool) (Selection, bool, error) {
	if !explicit {
		if c.DefaultCount() > 1 {
			return Selection{}, true, ErrAmbiguousDefault
		}
		if plan := c.Model.ChatGPTDefault; plan != nil {
			if !plan.Valid() {
				return Selection{}, true, errors.New("configured ChatGPT default is invalid")
			}
			return Selection{PlanModel: plan.Model, PlanAccount: plan.Account}, true, nil
		}
		if api := c.Model.OpenAIDefault; api != nil {
			if !api.Valid() {
				return Selection{}, true, errors.New("configured OpenAI default is invalid")
			}
			return Selection{APIModel: api.Model}, true, nil
		}
		if custom := c.Model.CustomDefault; custom != nil {
			route, err := c.ResolvePinnedRoute(custom.Account, custom.Endpoint, custom.Model)
			return Selection{Route: route}, true, err
		}
		alias = c.Model.DefaultRoute
		if alias == "" {
			return Selection{}, false, nil
		}
	}
	r, ok := c.Routes[alias]
	if !ok {
		if !explicit {
			return Selection{}, true, errors.New("configured default model route does not exist")
		}
		return Selection{}, false, nil
	}
	if !Name.MatchString(alias) || r.Disabled {
		return Selection{}, true, errors.New("configured model route is invalid or disabled")
	}
	if r.RoundRobin != nil || r.Authorized {
		return Selection{}, true, errors.New("round_robin routes are no longer supported; select a direct provider or endpoint and model instead")
	}
	account := c.Accounts[r.Account]
	if strings.HasPrefix(account.Credential, "chatgpt-plan:") {
		endpoint := c.Providers[account.Endpoint]
		if !Name.MatchString(r.Account) || account.Disabled || !Name.MatchString(account.Endpoint) || endpoint.Disabled || account.Credential != "chatgpt-plan:active" || endpoint.Kind != "openai-responses" || endpoint.BaseURL != ChatGPTEndpoint || !Model.MatchString(r.Model) {
			return Selection{}, true, errors.New("named ChatGPT route requires the active plan, fixed OpenAI Responses endpoint, and a valid model ID")
		}
		return Selection{PlanModel: r.Model}, true, nil
	}
	route, err := c.resolveAccount(r.Account)
	if err != nil {
		return Selection{}, true, err
	}
	route, err = route.WithModel(r.Model)
	return Selection{Route: route}, true, err
}

func (c *Config) ResolvePinnedRoute(account, endpoint, model string) (Route, error) {
	unavailable := errors.New("pinned custom route is unavailable; restore its original account, endpoint and credential configuration")
	route, err := c.resolveAccount(account)
	if err != nil || route.EndpointIdentity() != endpoint {
		return Route{}, unavailable
	}
	route, err = route.WithModel(model)
	if err != nil {
		return Route{}, unavailable
	}
	return route, nil
}
func (c *Config) ResolveEndpointRoute(endpoint, model string) (Route, error) {
	route, err := c.CatalogRoute(endpoint)
	if err != nil {
		return Route{}, err
	}
	return route.WithModel(model)
}
func (c *Config) CatalogRoute(endpoint string) (Route, error) {
	account, err := c.endpointAccount(endpoint)
	if err != nil {
		return Route{}, err
	}
	return c.resolveAccount(account)
}

func (c *Config) endpointAccount(endpoint string) (string, error) {
	var account string
	for name, entry := range c.Accounts {
		if entry.Endpoint != endpoint || entry.Disabled {
			continue
		}
		if account != "" {
			return "", errors.New("custom endpoint model catalog is ambiguous; configure one enabled account for the endpoint")
		}
		account = name
	}
	if account == "" {
		return "", errors.New("no enabled custom account configured for this endpoint")
	}
	return account, nil
}
func (r Route) WithModel(model string) (Route, error) {
	if !Model.MatchString(model) || textsafe.ContainsSecret(model, r.Credential) {
		return Route{}, errors.New("custom route requires a valid model ID in user configuration")
	}
	r.Model = model
	return r, nil
}
func (c *Config) resolveAccount(name string) (Route, error) {
	route, err := c.loadAccount(name)
	if err != nil {
		return Route{}, err
	}
	origin := OriginIdentity(route.BaseURL)
	ref := c.Accounts[route.Account].Credential
	for otherName, other := range c.Accounts {
		endpoint := c.Providers[other.Endpoint]
		if otherName == route.Account || other.Disabled || endpoint.Disabled || endpoint.Kind != CustomKind {
			continue
		}
		base, err := BaseURL(endpoint.BaseURL)
		if err != nil || OriginIdentity(base) == origin {
			continue
		}
		variable, ok := strings.CutPrefix(other.Credential, "env:")
		if ok && credentialName.MatchString(variable) && (other.Credential == ref || c.Credentials[variable] == route.Credential) {
			return Route{}, errors.New("custom accounts on distinct endpoint origins must not share credentials")
		}
	}
	return route, nil
}
func (c *Config) loadAccount(name string) (Route, error) {
	account, ok := c.Accounts[name]
	if !ok || !Name.MatchString(name) || account.Disabled || !Name.MatchString(account.Endpoint) {
		return Route{}, errors.New("custom account is missing, invalid, or disabled")
	}
	endpoint, ok := c.Providers[account.Endpoint]
	if !ok || endpoint.Disabled || endpoint.Kind != CustomKind {
		return Route{}, errors.New("custom account requires an enabled openai-chat-completions endpoint")
	}
	base, err := BaseURL(endpoint.BaseURL)
	if err != nil {
		return Route{}, err
	}
	variable, ok := strings.CutPrefix(account.Credential, "env:")
	if !ok || !credentialName.MatchString(variable) || variable == "OPENAI_API_KEY" {
		return Route{}, errors.New("custom account requires its own env: credential reference")
	}
	key := c.Credentials[variable]
	if key == "" || len(key) > 4096 || strings.IndexFunc(key, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return Route{}, ErrCredentialUnavailable
	}
	if textsafe.ContainsSecret(name, key) || textsafe.ContainsSecret(account.Endpoint, key) || textsafe.ContainsSecret(base, key) {
		return Route{}, errors.New("custom route must not contain credential material")
	}
	scope := "custom-origin-account\x00" + OriginIdentity(base) + "\x00" + name
	if account.QuotaScope != "" {
		if !Name.MatchString(account.QuotaScope) || textsafe.ContainsSecret(account.QuotaScope, key) {
			return Route{}, errors.New("invalid custom quota_scope; use a non-secret scope name")
		}
		scope = "custom-explicit\x00" + account.QuotaScope
	}
	return Route{Endpoint: account.Endpoint, Account: name, BaseURL: base, Credential: key, QuotaScope: scope}, nil
}
func BaseURL(raw string) (string, error) {
	invalid := errors.New("custom endpoint requires a trusted HTTPS or numeric loopback HTTP API base without user info, query, or fragment")
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || strings.ContainsAny(raw, "#%\\") || strings.IndexFunc(raw, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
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

// OriginIdentity normalizes equivalent host/port spellings without retargeting.
func OriginIdentity(base string) string {
	u, _ := url.Parse(base)
	host := strings.TrimSuffix(u.Hostname(), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		host = ip.Unmap().String()
	}
	port := u.Port()
	if n, err := strconv.ParseUint(port, 10, 16); err == nil {
		port = strconv.FormatUint(n, 10)
	}
	if (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		port = ""
	}
	return strings.Join([]string{u.Scheme, host, port}, "\x00")
}
