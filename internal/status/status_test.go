package status

import (
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// server answers every request with code and counts the requests.
func server(t *testing.T, code int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		if code == http.StatusFound {
			http.Redirect(w, r, "https://login.example.com/", code)
			return
		}
		w.WriteHeader(code)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func closedURL(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	u := "http://" + l.Addr().String()
	l.Close()
	return u
}

func TestStates(t *testing.T) {
	ok, _ := server(t, http.StatusOK)
	login, _ := server(t, http.StatusFound)
	notFound, _ := server(t, http.StatusNotFound)
	broken, _ := server(t, http.StatusBadGateway)
	gone := closedURL(t)
	urls := []string{ok.URL, login.URL, notFound.URL, broken.URL, gone}

	s := New()
	for u, st := range s.States(urls) {
		if st != Unknown {
			t.Errorf("%s: %s before any check, want unknown", u, st)
		}
	}
	s.store.Settle()
	want := map[string]State{ok.URL: Up, login.URL: Up, notFound.URL: Up, broken.URL: Down, gone: Down}
	for u, st := range s.States(urls) {
		if st != want[u] {
			t.Errorf("%s: %s, want %s", u, st, want[u])
		}
	}
}

func TestChecksAreRepeatedOnlyAfterAMinuteAndOneAtATime(t *testing.T) {
	srv, n := server(t, http.StatusOK)
	s := New()
	now := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	s.store.Now = func() time.Time { return now }

	for range 5 { // several tabs at once, before the first result
		s.States([]string{srv.URL})
	}
	s.store.Settle()
	if got := n.Load(); got != 1 {
		t.Fatalf("checked %d times, want 1", got)
	}
	now = now.Add(30 * time.Second)
	s.States([]string{srv.URL})
	s.store.Settle()
	if got := n.Load(); got != 1 {
		t.Errorf("checked again within a minute: %d", got)
	}
	now = now.Add(time.Minute)
	if st := s.States([]string{srv.URL})[srv.URL]; st != Up {
		t.Errorf("stale state not served at once: %s", st)
	}
	s.store.Settle()
	if got := n.Load(); got != 2 {
		t.Errorf("checked %d times, want 2 after a minute", got)
	}
}

func TestKeyHidesTheAddress(t *testing.T) {
	k := Key("http://immich.internal:2283/api/server/ping")
	if len(k) != 12 || k == Key("http://other.internal") || k != Key("http://immich.internal:2283/api/server/ping") {
		t.Errorf("key %q: want 12 hex characters, stable and distinct", k)
	}
}
