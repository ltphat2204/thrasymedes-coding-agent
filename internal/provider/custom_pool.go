package provider

import (
	"errors"
	"net/url"
	"strings"
)

func (c *CustomConfig) poolRoutes(pool customRouteConfig) ([]CustomRoute, error) {
	if !pool.Authorized {
		return nil, errors.New("custom pool requires authorized: true asserting operator permission for load balancing")
	}
	if pool.Account != "" || pool.Model != "" {
		return nil, errors.New("custom pool must use round_robin without an account or model of its own")
	}
	aliases := make(map[string]bool)
	bases := make(map[string]bool)
	refs, keys := make(map[string]bool), make(map[string]bool)
	var routes []CustomRoute
	for _, alias := range pool.RoundRobin {
		member, ok := c.Routes[alias]
		account := c.Accounts[member.Account]
		if strings.HasPrefix(account.Credential, "chatgpt-plan:") {
			return nil, errors.New("custom pool cannot include a ChatGPT plan registration")
		}
		if aliases[alias] {
			return nil, errors.New("custom pool contains duplicate member routes")
		}
		aliases[alias] = true
		if !ok || !customName.MatchString(alias) || member.Disabled || member.RoundRobin != nil || member.Authorized {
			continue
		}
		route, err := c.resolveAccount(member.Account)
		if err != nil {
			continue
		}
		route, err = route.withModel(member.Model)
		if err != nil {
			continue
		}
		base := poolBaseIdentity(route.baseURL)
		if bases[base] {
			return nil, errors.New("custom pool contains duplicate endpoint routes; members require distinct API bases")
		}
		if refs[account.Credential] || keys[route.credential] {
			return nil, errors.New("custom pool members must not share credentials")
		}
		bases[base], refs[account.Credential], keys[route.credential] = true, true, true
		routes = append(routes, route)
	}
	if len(routes) == 0 {
		return nil, errors.New("custom pool has no eligible routes; check enabled Chat Completions endpoints, credentials, and model IDs")
	}
	return routes, nil
}

// Default ports don't turn the same API base into independent capacity.
func poolBaseIdentity(base string) string {
	u, _ := url.Parse(base) // Already validated by resolveAccount.
	if (u.Scheme == "https" && u.Port() == "443") || (u.Scheme == "http" && u.Port() == "80") {
		u.Host = strings.TrimSuffix(u.Host, ":"+u.Port())
	}
	return u.String()
}
