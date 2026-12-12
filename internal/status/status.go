// Package status checks whether the apps behind the tiles answer, for the tile status labels. A check is
// made only when someone looks at the page: a known state is returned at once, and a stale or
// missing one is refreshed by one background request per address.
package status

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"sync"
	"time"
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

type result struct {
	state State
	at    time.Time
}

// Service checks addresses and keeps their latest state. Use New.
type Service struct {
	client *http.Client
	now    func() time.Time
	bg     sync.WaitGroup // background checks, waited for by tests

	mu       sync.Mutex
	results  map[string]result
	checking map[string]bool
}

// New returns a service. Checks do not follow redirects: forward auth answers an app it protects
// with a redirect to the login page, and that still means the app is reachable.
func New() *Service {
	return &Service{
		client: &http.Client{
			Timeout:       timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		now:      time.Now,
		results:  map[string]result{},
		checking: map[string]bool{},
	}
}

// States returns the latest state of each address, and starts a background check for each one
// that is missing or older than a minute (one at a time per address).
func (s *Service) States(urls []string) map[string]State {
	out := make(map[string]State, len(urls))
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range urls {
		r, ok := s.results[u]
		out[u] = Unknown
		if ok {
			out[u] = r.state
		}
		if (!ok || s.now().Sub(r.at) >= ttl) && !s.checking[u] {
			s.checking[u] = true
			s.bg.Go(func() { s.check(u) })
		}
	}
	return out
}

func (s *Service) check(url string) {
	state := Down
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil); err == nil {
		if res, err := s.client.Do(req); err == nil {
			res.Body.Close()
			if res.StatusCode < 500 {
				state = Up
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.results[url] = result{state: state, at: s.now()}
	s.checking[url] = false
}

// Key names an address in pages and responses without revealing it (a monitor URL may be an
// internal host the viewer should not learn).
func Key(url string) string {
	sum := sha256.Sum256([]byte(url))
	return hex.EncodeToString(sum[:6])
}
