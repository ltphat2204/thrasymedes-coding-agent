package provider

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"
	"thrasymedes/internal/domain/modelroute"
)

const CustomKind = modelroute.CustomKind

var ErrInvalidCustomConfig = errors.New("invalid user config; use the thras.config/v1 schema in ~/.config/thras/config.yaml")
var customName = modelroute.Name
var customModel = modelroute.Model

type CustomConfig modelroute.Config
type ContextLimit = modelroute.ContextLimit

var errUntrustedConfig = errors.New("could not read trusted user config ~/.config/thras/config.yaml; check ownership, permissions and file type")

func LoadCustomConfig(workspace string) (*CustomConfig, error) {
	tree, err := readConfigTree(workspace)
	if err != nil {
		return nil, err
	}
	defer tree.close()
	config, err := decodeCustomConfig(tree.data)
	if err == nil && (*modelroute.Config)(config).DefaultCount() > 1 {
		return config, modelroute.ErrAmbiguousDefault
	}
	return config, err
}

// Decode the document without evaluating the default choice so a reviewed
// save can repair competing defaults without discarding unrelated settings.
func decodeCustomConfig(data []byte) (*CustomConfig, error) {
	if data == nil {
		return &CustomConfig{}, nil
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
	config.Credentials = map[string]string{"OPENAI_API_KEY": os.Getenv("OPENAI_API_KEY")}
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
