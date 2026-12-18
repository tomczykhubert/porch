// Package viewer works out who is looking at the page: which audiences the viewer belongs to,
// from the user and the groups a forward-auth proxy reports.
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

// In forward mode only the proxy may talk to Porch, for one logged-in user; anything else means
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
// without a user or with more than one, is an error (ErrUntrustedSource, ErrNoUser,
// ErrSeveralUsers), never an anonymous viewer.
func Audiences(r *http.Request, cfg *config.Config) ([]string, error) {
	a := cfg.Auth
	if a.Mode != "forward" {
		return append([]string{config.Everyone}, a.AnonymousAudiences...), nil
	}
	if !trusted(r.RemoteAddr, a.TrustedProxies) {
		return nil, ErrUntrustedSource
	}
	// A header may arrive as several lines (RFC 9110 §5.3). Two users cannot both be the viewer,
	// and picking one would trust whichever line came first.
	if len(r.Header.Values(a.Headers.User)) > 1 {
		return nil, ErrSeveralUsers
	}
	user := config.TrimHeaderSpace(r.Header.Get(a.Headers.User))
	if user == "" {
		return nil, ErrNoUser
	}
	// Groups may come one per line (some proxies pass repeated lines on), several per line, or both.
	lines := r.Header.Values(a.Headers.Groups)
	groups := splitGroups(strings.Join(lines, a.GroupsSeparator), a.GroupsSeparator)
	result := []string{config.Everyone}
	for _, name := range slices.Sorted(maps.Keys(cfg.Audiences)) {
		// A user name matches as written, case included, like a group: an identity provider may
		// hold "Alice" and "alice" as two accounts (docs/development/decisions/auth-and-audiences.md).
		aud := cfg.Audiences[name]
		if config.Overlaps(aud.Groups, groups) || slices.Contains(aud.Users, user) {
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
	return config.TrimHeaderSpace(r.Header.Get(cfg.Auth.Headers.User))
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
		if g = config.TrimHeaderSpace(g); g != "" {
			groups = append(groups, g)
		}
	}
	return groups
}
