// Package viewer works out who is looking at the page: which audiences the viewer belongs to,
// from the groups a forward-auth proxy reports.
package viewer

import (
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/tomczykhubert/porch/internal/config"
)

// Audiences returns the audiences of the viewer of r: always config.Everyone, then the others
// sorted by name.
//
// With auth.mode none every viewer is anonymous and gets anonymous_audiences. With forward, the
// user and groups headers are believed only from a trusted proxy: a request from anywhere else,
// or without a user, is anonymous and gets only everyone, so nobody reaching the server directly
// can claim a group.
func Audiences(r *http.Request, cfg *config.Config) []string {
	a := cfg.Auth
	if a.Mode != "forward" {
		return append([]string{config.Everyone}, a.AnonymousAudiences...)
	}
	if !trusted(r.RemoteAddr, a.TrustedProxies) || strings.TrimSpace(r.Header.Get(a.Headers.User)) == "" {
		return []string{config.Everyone}
	}
	groups := splitGroups(r.Header.Get(a.Headers.Groups), a.GroupsSeparator)
	result := []string{config.Everyone}
	for _, name := range slices.Sorted(maps.Keys(cfg.Audiences)) {
		if config.Overlaps(cfg.Audiences[name].Groups, groups) {
			result = append(result, name)
		}
	}
	return result
}

// trusted reports whether the request came straight from one of the trusted proxies.
func trusted(remoteAddr string, proxies []config.CIDR) bool {
	ap, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return false
	}
	addr := ap.Addr().Unmap() // an IPv4 client on a dual-stack socket arrives as ::ffff:a.b.c.d
	return slices.ContainsFunc(proxies, func(p config.CIDR) bool { return p.Contains(addr) })
}

func splitGroups(header, separator string) []string {
	var groups []string
	for g := range strings.SplitSeq(header, separator) {
		if g = strings.TrimSpace(g); g != "" {
			groups = append(groups, g)
		}
	}
	return groups
}
