package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/notifications"
)

// ntfyServer serves audiencesConfig with a source for everyone and one for admins, both read from a
// fake ntfy that answers with a message naming the topic it was asked for.
func ntfyServer(t *testing.T) *httptest.Server {
	t.Helper()
	ntfy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		topic, _, _ := strings.Cut(r.URL.Path[1:], "/")
		_, _ = io.WriteString(w, `{"id":"`+topic+`","time":1000,"event":"message","topic":"`+topic+`","expires":4102444800,"tags":["tag-`+strings.TrimPrefix(topic, "topic-")+`"],"message":"message in `+strings.TrimPrefix(topic, "topic-")+`"}`+"\n")
	}))
	t.Cleanup(ntfy.Close)
	cfg := audiencesConfig + `
notifications:
  sources:
    - { name: Household, url: "` + ntfy.URL + `", topics: [topic-home] }
    - { name: Servers, url: "` + ntfy.URL + `", topics: [topic-pve], audiences: [admin] }
`
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(New(Options{
		Config: config.NewStore(mustConfig(t, cfg)), Assets: fakeBuild(), Logger: logger,
		Notifications: notifications.New(config.OS, logger),
	}))
	t.Cleanup(srv.Close)
	return srv
}

// assertNotificationsReachOnlyTheirAudience is a part of TestAdminDataNeverReachesOtherViewers.
func assertNotificationsReachOnlyTheirAudience(t *testing.T) {
	srv := ntfyServer(t)
	// The admin first: the server then holds the messages bob must not get.
	admin, user := askAs(t, srv, "/api/notifications", "alice", "admins"), askAs(t, srv, "/api/notifications", "bob", "users")
	for _, word := range []string{"message in home", "message in pve", `"source":"Household"`, `"source":"Servers"`, `"tag-home"`, `"tag-pve"`, `"key":"`, `"expires":4102444800`} {
		if !strings.Contains(admin, word) {
			t.Errorf("the admin's answer lacks %q: %s", word, admin)
		}
	}
	if !strings.Contains(user, "message in home") || strings.Contains(user, "pve") || strings.Contains(user, "Servers") {
		t.Errorf("the user's answer: %s", user)
	}
	if strings.Count(admin, `"key"`) != 2 || strings.Count(user, `"key"`) != 1 {
		t.Errorf("keys: want both messages' for the admin and one for the user:\n%s\n%s", admin, user)
	}
	if strings.Contains(admin+user, "topic-") {
		t.Errorf("an answer names a topic: %s", admin)
	}
}

func TestNotificationsAreNeverStored(t *testing.T) {
	srv := ntfyServer(t)
	req, _ := http.NewRequest("GET", srv.URL+"/api/notifications", nil)
	req.Header.Set("Remote-User", "alice")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control %q", got)
	}
}

func TestPageNeverCarriesNotifications(t *testing.T) {
	srv := ntfyServer(t)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(askAs(t, srv, "/api/notifications", "alice", "admins"), "message in pve") {
		if time.Now().After(deadline) {
			t.Fatal("the messages never came")
		}
	}
	// The server holds the messages, yet the page, which the Service Worker keeps, has none.
	page := askAs(t, srv, "/", "alice", "admins")
	if !strings.Contains(page, `<section class="card notifications" aria-labelledby="notifications-title" aria-busy="true" tabindex="-1">`) ||
		!strings.Contains(page, `<h2 class="notifications-title" id="notifications-title">Notifications</h2>`) {
		t.Error("the page lacks the empty card with its title")
	}
	if !strings.Contains(page, `<ul class="all-notifications-list"></ul>`) {
		t.Error("the page lacks the empty list")
	}
	for _, word := range []string{"message in", "topic-", "tag-", "Household", "Servers", `"key"`} {
		if strings.Contains(page, word) {
			t.Errorf("the page carries %q", word)
		}
	}
}

func TestPageHasTheCardOnlyForAViewerWithASource(t *testing.T) {
	adminOnly := audiencesConfig + "\nnotifications:\n  sources:\n    - { name: Servers, url: \"http://ntfy\", topics: [a], audiences: [admin] }\n"
	for _, tc := range []struct {
		name, cfg, groups string
		want              bool
	}{
		{"a viewer in the source's audience", adminOnly, "admins", true},
		{"a viewer outside it", adminOnly, "users", false},
		{"no sources", audiencesConfig, "admins", false},
	} {
		_, page := requestAs(t, tc.cfg, "/", map[string]string{"Remote-User": "alice", "Remote-Groups": tc.groups})
		if got := strings.Contains(page, "otifications"); got != tc.want {
			t.Errorf("%s: the page speaks of notifications: %v, want %v", tc.name, got, tc.want)
		}
	}
}
