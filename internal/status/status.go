// Package status checks whether the apps behind the tiles answer, for the tile status labels. A check is
// made only when someone looks at the page: a known state is returned at once, and a stale or
// missing one is refreshed by one background request per address.
package status

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/tomczykhubert/porch/internal/live"
)

const (
	ttl     = time.Minute     // a result older than this is checked again
	timeout = 5 * time.Second // a check that takes longer counts as down
)

// State of an address: "up", "down", or "unknown" before its first check.
type State string

const (
	Up      State = "up"
	Down    State = "down"
	Unknown State = "unknown"
)

// Service checks addresses and keeps their latest state. Use New.
type Service struct {
	client *http.Client
	store  *live.Store[State]
}

// New returns a service. Checks do not follow redirects: forward auth answers an app it protects
// with a redirect to the login page, and that still means the app is reachable.
func New() *Service {
	return &Service{
		client: &http.Client{
			Timeout:       timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		// A check never fails (an address that does not answer is down), so there is no retry wait.
		store: live.New[State](ttl, 0),
	}
}

// States returns the latest state of each address, and starts a background check for each one
// that is missing or older than a minute (one at a time per address).
func (s *Service) States(urls []string) map[string]State {
	out := make(map[string]State, len(urls))
	for _, u := range urls {
		e := s.store.Get(u, func(ctx context.Context) (State, error) { return s.check(ctx, u), nil })
		out[u] = Unknown
		if e.Has {
			out[u] = e.Value
		}
	}
	return out
}

func (s *Service) check(ctx context.Context, url string) State {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Down
	}
	res, err := s.client.Do(req)
	if err != nil {
		return Down
	}
	res.Body.Close()
	if res.StatusCode < 500 {
		return Up
	}
	return Down
}

// Key names an address in pages and responses without revealing it (a monitor URL may be an
// internal host the viewer should not learn).
func Key(url string) string {
	sum := sha256.Sum256([]byte(url))
	return hex.EncodeToString(sum[:6])
}
