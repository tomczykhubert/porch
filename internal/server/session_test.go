package server

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/api"
)

// sessionAs asks /api/session as the given proxy user ("" sends no user header).
func sessionAs(t *testing.T, cfgSrc, user string) (*http.Response, api.Session) {
	t.Helper()
	srv := newTestServer(t, mustConfig(t, cfgSrc))
	req, _ := http.NewRequest("GET", srv.URL+"/api/session", nil)
	if user != "" {
		req.Header.Set("Remote-User", user)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var s api.Session
	if res.StatusCode == http.StatusOK {
		if err := json.NewDecoder(res.Body).Decode(&s); err != nil {
			t.Fatalf("body: %v", err)
		}
	}
	return res, s
}

func TestSessionAnswersAnOpaqueUser(t *testing.T) {
	resA, alice := sessionAs(t, audiencesConfig, "alice")
	_, bob := sessionAs(t, audiencesConfig, "bob")
	if resA.StatusCode != http.StatusOK || resA.Header.Get("Content-Type") != "application/json" ||
		resA.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("got %d %v", resA.StatusCode, resA.Header)
	}
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(alice.User) || alice.User == bob.User {
		t.Errorf("ids %q and %q: want 16 hex characters, different per user", alice.User, bob.User)
	}
	if strings.Contains(alice.User, "alice") {
		t.Errorf("id %q reveals the user name", alice.User)
	}
}

func TestSessionWithoutAuthIsAlwaysTheSame(t *testing.T) {
	_, first := sessionAs(t, "version: 1\n", "alice")
	_, second := sessionAs(t, "version: 1\n", "bob")
	if first.User == "" || first.User != second.User {
		t.Errorf("ids %q and %q: without auth every viewer is the same anonymous one", first.User, second.User)
	}
}

func TestSessionBehindProxy(t *testing.T) {
	if res, _ := sessionAs(t, audiencesConfig, ""); res.StatusCode != http.StatusForbidden {
		t.Errorf("without the proxy's user header: %d, want 403", res.StatusCode)
	}
}

func TestPageCarriesTheSessionUser(t *testing.T) {
	_, page := requestAs(t, audiencesConfig, "/", map[string]string{"Remote-User": "alice", "Remote-Groups": "admins"})
	_, session := sessionAs(t, audiencesConfig, "alice")
	if got := bootData(t, page).User; got == "" || got != session.User {
		t.Errorf("page user %q, session user %q: the page must compare like with like", got, session.User)
	}
}
