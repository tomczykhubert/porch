// Package viewer works out who is looking at the page: which audiences the viewer belongs to,
// from the groups a forward-auth proxy reports.
package viewer

import (
	"errors"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/tomczykhubert/porch/internal/config"
)

// In forward mode only the proxy may talk to Porch, for a logged-in user; anything else means
// Porch is reachable around the proxy or the proxy is misconfigured.
var (
	ErrUntrustedSource = errors.New("the request did not come from a trusted proxy")
	ErrNoUser          = errors.New("the proxy sent no user")
	ErrSeveralUsers    = errors.New("the proxy sent more than one user header line")
)

// Audiences returns the audiences of the viewer of r: always config.Everyone, then the others
// sorted by name.
//
// With auth.mode none every viewer is anonymous and gets anonymous_audiences. With forward, the
// user and groups headers are believed only from a trusted proxy; a request from anywhere else,
// or without a user, is an error (ErrUntrustedSource, ErrNoUser), never an anonymous viewer.
func Audiences(r *http.Request, cfg *config.Config) ([]string, error) {
	a := cfg.Auth
	if a.Mode != "forward" {
		return append([]string{config.Everyone}, a.AnonymousAudiences...), nil
	}
	if !trusted(r.RemoteAddr, a.TrustedProxies) {
		return nil, ErrUntrustedSource
	}
	if strings.TrimSpace(r.Header.Get(a.Headers.User)) == "" {
		return nil, ErrNoUser
	}
	groups := splitGroups(r.Header.Get(a.Headers.Groups), a.GroupsSeparator)
	result := []string{config.Everyone}
	for _, name := range slices.Sorted(maps.Keys(cfg.Audiences)) {
		if config.Overlaps(cfg.Audiences[name].Groups, groups) {
			result = append(result, name)
		}
	}
	return result, nil
}

// User returns the name of the viewer, as the proxy reports it: "" with auth.mode none, where
// every viewer is the same anonymous one. Call it only for a request Audiences accepted.
func User(r *http.Request, cfg *config.Config) string {
	if cfg.Auth.Mode != "forward" {
		return ""
	}
	return strings.TrimSpace(r.Header.Get(cfg.Auth.Headers.User))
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
