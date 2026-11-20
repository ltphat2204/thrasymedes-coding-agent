package provider

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// customOriginIdentity normalizes only equivalent host/port spellings; it does
// not change the request destination.
func customOriginIdentity(base string) string {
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
