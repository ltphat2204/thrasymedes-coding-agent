package modelroute

import (
	"errors"
	"sort"
	"strings"

	"thrasymedes/internal/domain/textsafe"
)

// CustomSetupChoice is local metadata, never a credential or transport.
type CustomSetupChoice struct {
	Account, CredentialRef, EndpointIdentity string
}

func (c *Config) CustomSetupEndpoints() []string {
	var endpoints []string
	for name, endpoint := range c.Providers {
		if endpoint.Kind != CustomKind || endpoint.Disabled || !Name.MatchString(name) || c.containsCredential(name) {
			continue
		}
		if _, err := BaseURL(endpoint.BaseURL); err == nil {
			endpoints = append(endpoints, name)
		}
	}
	sort.Strings(endpoints)
	return endpoints
}

func (c *Config) CustomSetupAccount(endpoint string) (CustomSetupChoice, error) {
	// A configured endpoint is not a route alias (and cannot resolve a pool).
	if _, configured := c.Providers[endpoint]; !configured || !Name.MatchString(endpoint) || c.containsCredential(endpoint) {
		return CustomSetupChoice{}, errors.New("choose a configured custom endpoint; route aliases and round_robin pools are not supported here")
	}
	account, err := c.endpointAccount(endpoint)
	if err != nil {
		return CustomSetupChoice{}, err
	}
	choice := CustomSetupChoice{}
	ref := c.Accounts[account].Credential
	variable, ok := strings.CutPrefix(ref, "env:")
	// Guidance is useful even when the named variable has no value.
	if ok && credentialName.MatchString(variable) && variable != "OPENAI_API_KEY" && !c.containsCredential(ref) {
		choice.CredentialRef = ref
	}
	route, err := c.resolveAccount(account)
	if err != nil {
		return choice, err
	}
	if c.containsCredential(route.Account, route.EndpointIdentity()) {
		return CustomSetupChoice{}, errors.New("custom route must not contain credential material")
	}
	if choice.CredentialRef == "" {
		return CustomSetupChoice{}, errors.New("custom account requires a non-secret environment credential reference")
	}
	choice.Account, choice.EndpointIdentity = route.Account, route.EndpointIdentity()
	return choice, nil
}

// CheckCustomSetup revalidates the exact reviewed route using the same rules
// as explicit endpoint selection, including its one enabled account policy.
func (c *Config) CheckCustomSetup(pin CustomDefault, credentialRef string) error {
	endpoint, _, _ := strings.Cut(pin.Endpoint, " ")
	choice, err := c.CustomSetupAccount(endpoint)
	if err != nil {
		return err
	}
	if choice.EndpointIdentity != pin.Endpoint || choice.Account != pin.Account {
		return errors.New("custom endpoint or account changed; reselect the route")
	}
	if choice.CredentialRef != credentialRef {
		return errors.New("custom credential reference changed; press Esc and reselect the route")
	}
	if !Model.MatchString(pin.Model) || c.containsCredential(pin.Model) {
		return errors.New("custom route requires a valid non-secret model ID")
	}
	return nil
}

func (c *Config) containsCredential(values ...string) bool {
	for _, key := range c.Credentials {
		for _, value := range values {
			if textsafe.ContainsSecret(value, key) {
				return true
			}
		}
	}
	return false
}
