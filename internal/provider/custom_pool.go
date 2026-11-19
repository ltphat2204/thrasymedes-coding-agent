package provider

import (
	"errors"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

func (c *CustomConfig) poolRoutes(pool customRouteConfig) ([]CustomRoute, error) {
	if !pool.Authorized {
		return nil, errors.New("custom pool requires authorized: true asserting operator permission for load balancing")
	}
	if pool.Account != "" || pool.Model != "" || pool.ToolSupport != "" {
		return nil, errors.New("custom pool must use round_robin without an account or model of its own")
	}
	aliases := make(map[string]bool)
	bases := make(map[string]bool)
	refs, keys := make(map[string]bool), make(map[string]bool)
	slots := make([]CustomRoute, len(pool.RoundRobin))
	eligible := false
	for i, alias := range pool.RoundRobin {
		member, ok := c.Routes[alias]
		account := c.Accounts[member.Account]
		if strings.HasPrefix(account.Credential, "chatgpt-plan:") {
			return nil, errors.New("custom pool cannot include a ChatGPT plan registration")
		}
		if aliases[alias] {
			return nil, errors.New("custom pool contains duplicate member routes")
		}
		aliases[alias] = true
		if !ok || !customName.MatchString(alias) || member.Disabled || member.RoundRobin != nil || member.Authorized ||
			!compatibleToolDeclaration(member.ToolSupport) || !compatibleToolDeclaration(c.Providers[account.Endpoint].ToolSupport) {
			continue
		}
		route, err := c.loadAccount(member.Account)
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
		slots[i], eligible = route, true
	}
	if !eligible {
		return nil, errors.New("custom pool has no eligible routes; check enabled Chat Completions endpoints, credentials, model IDs, and tool support declarations")
	}
	// Keep the pool-specific diagnostics above for duplicates within the pool.
	for _, route := range slots {
		if route.Model != "" {
			if err := c.checkDistinctCredential(route); err != nil {
				return nil, err
			}
		}
	}
	return slots, nil
}

// An absent declaration preserves eligibility; neither it nor a positive
// declaration is evidence of working tools. Discovery never changes eligibility.
func compatibleToolDeclaration(declaration string) bool {
	return declaration == "" || declaration == "supported"
}

// NextPoolRoute advances through configured slots rather than a compacted list
// so a temporary eligibility change doesn't reorder the persistent rotation.
func (s CustomSelection) NextPoolRoute(cursor uint64) (CustomRoute, uint64) {
	count := uint64(len(s.poolSlots))
	for i := cursor % count; ; i = (i + 1) % count {
		if route := s.poolSlots[i]; route.Model != "" {
			return route, (i + 1) % count
		}
	}
}

// Host spelling and default ports don't turn the same API base into
// independent capacity. This comparison never rewrites the request destination.
func poolBaseIdentity(base string) string {
	u, _ := url.Parse(base) // Already validated by loadAccount.
	return customOriginIdentity(base) + "\x00" + u.EscapedPath()
}

func customOriginIdentity(base string) string {
	u, _ := url.Parse(base) // Already validated by customBaseURL.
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
