package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	app, proxy, login *httptest.Server
	seen              chan http.Header
}

func newFixture(t *testing.T, st State) *fixture {
	t.Helper()
	f := &fixture{seen: make(chan http.Header, 10)}
	f.app = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.seen <- r.Header.Clone()
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, "app "+r.URL.Path)
	}))
	up, _ := url.Parse(f.app.URL)
	// The servers' addresses are needed before they exist: start them unstarted.
	f.login = httptest.NewUnstartedServer(nil)
	f.proxy = httptest.NewUnstartedServer(nil)
	loginURL, _ := url.Parse("http://" + f.login.Listener.Addr().String())
	s := New(Options{
		Upstream: up, LoginURL: loginURL, ProxyHosts: []string{f.proxy.Listener.Addr().String()},
		UserHeader: "Remote-User", GroupsHeader: "Remote-Groups", Separator: ",",
		Users: []User{{Name: "alice", Groups: []string{"admins", "ops"}}, {Name: "guest"}},
		State: st,
	})
	f.login.Config.Handler = s.Login()
	f.login.Start()
	f.proxy.Config.Handler = s.Proxy()
	f.proxy.Start()
	t.Cleanup(func() { f.proxy.Close(); f.login.Close(); f.app.Close() })
	return f
}

var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func do(t *testing.T, req *http.Request) (*http.Response, string) {
	t.Helper()
	res, err := noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func get(t *testing.T, u string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", u, nil)
	return do(t, req)
}

func control(t *testing.T, f *fixture, body string) {
	t.Helper()
	req, _ := http.NewRequest("POST", f.login.URL+"/_control/state", strings.NewReader(body))
	if res, b := do(t, req); res.StatusCode != http.StatusOK {
		t.Fatalf("control %s: %d %s", body, res.StatusCode, b)
	}
}

func TestLoggedInForwardsWithIdentityHeaders(t *testing.T) {
	f := newFixture(t, State{LoggedIn: true, User: "alice", Groups: []string{"admins", "ops"}, Denial: "redirect"})
	req, _ := http.NewRequest("GET", f.proxy.URL+"/page", nil)
	req.Header.Set("Remote-User", "intruder")
	req.Header.Set("Remote-Groups", "admins,root")
	res, body := do(t, req)
	if res.StatusCode != 200 || body != "app /page" {
		t.Fatalf("got %d %q", res.StatusCode, body)
	}
	h := <-f.seen
	if got := h.Values("Remote-User"); !reflect.DeepEqual(got, []string{"alice"}) {
		t.Errorf("Remote-User %v: the client's value must be replaced", got)
	}
	if got := h.Values("Remote-Groups"); !reflect.DeepEqual(got, []string{"admins,ops"}) {
		t.Errorf("Remote-Groups %v", got)
	}
}

func TestLoggedOutRedirectsToLoginOnAnotherOrigin(t *testing.T) {
	f := newFixture(t, State{Denial: "redirect"})
	res, _ := get(t, f.proxy.URL+"/assets/main.js?v=1")
	if res.StatusCode != http.StatusFound {
		t.Fatalf("status %d", res.StatusCode)
	}
	loc, _ := url.Parse(res.Header.Get("Location"))
	if loc.Host != strings.TrimPrefix(f.login.URL, "http://") || loc.Path != "/login" {
		t.Errorf("Location %s: want the login server", loc)
	}
	if rd := loc.Query().Get("rd"); rd != f.proxy.URL+"/assets/main.js?v=1" {
		t.Errorf("rd %q", rd)
	}
	select {
	case <-f.seen:
		t.Error("a refused request reached the app")
	default:
	}
}

func TestLoggedOut401(t *testing.T) {
	f := newFixture(t, State{Denial: "401"})
	if res, _ := get(t, f.proxy.URL+"/"); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status %d", res.StatusCode)
	}
}

func TestRefusedPathsAreDeniedEvenLoggedIn(t *testing.T) {
	// Like a proxy rule that asks more of some paths (two factors for /api/, a WAF rule).
	f := newFixture(t, State{LoggedIn: true, User: "alice", Denial: "401", RefusedPaths: []string{"/api/session"}})
	if res, _ := get(t, f.proxy.URL+"/api/session"); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("refused path: status %d, want 401", res.StatusCode)
	}
	if res, body := get(t, f.proxy.URL+"/"); res.StatusCode != http.StatusOK || body != "app /" {
		t.Errorf("other path: %d %q, want the app", res.StatusCode, body)
	}
}

func TestDelay(t *testing.T) {
	f := newFixture(t, State{LoggedIn: true, User: "alice", Denial: "redirect", DelayMS: 150})
	start := time.Now()
	get(t, f.proxy.URL+"/")
	if d := time.Since(start); d < 150*time.Millisecond {
		t.Errorf("answered after %v, want at least 150ms", d)
	}
}

func TestLoginLogoutAndControl(t *testing.T) {
	f := newFixture(t, State{Denial: "redirect"})

	// The login page offers the users.
	_, page := get(t, f.login.URL+"/login?rd="+url.QueryEscape(f.proxy.URL+"/"))
	if !strings.Contains(page, "alice (admins, ops)") || !strings.Contains(page, "guest") {
		t.Errorf("login page:\n%s", page)
	}
	// Logging in as the second user returns to rd.
	form := url.Values{"user": {"1"}, "rd": {f.proxy.URL + "/"}}
	req, _ := http.NewRequest("POST", f.login.URL+"/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, _ := do(t, req)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != f.proxy.URL+"/" {
		t.Fatalf("login: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if res, _ := get(t, f.proxy.URL+"/"); res.StatusCode != 200 {
		t.Fatalf("after login: %d", res.StatusCode)
	}
	if h := <-f.seen; h.Get("Remote-User") != "guest" || h.Get("Remote-Groups") != "" {
		t.Errorf("headers after login: %v", h)
	}

	// The control API switches the user and the denial.
	control(t, f, `{"user": "alice", "groups": ["admins"]}`)
	get(t, f.proxy.URL+"/")
	if h := <-f.seen; h.Get("Remote-User") != "alice" || h.Get("Remote-Groups") != "admins" {
		t.Errorf("headers after control: %v", h)
	}
	control(t, f, `{"logged_in": false, "denial": "401"}`)
	if res, _ := get(t, f.proxy.URL+"/"); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("after control logout: %d", res.StatusCode)
	}

	// Logout.
	control(t, f, `{"logged_in": true, "denial": "redirect"}`)
	get(t, f.login.URL+"/logout")
	if res, _ := get(t, f.proxy.URL+"/"); res.StatusCode != http.StatusFound {
		t.Errorf("after /logout: %d", res.StatusCode)
	}

	// Invalid updates are refused and change nothing.
	req, _ = http.NewRequest("POST", f.login.URL+"/_control/state", strings.NewReader(`{"denial": "maybe"}`))
	if res, _ := do(t, req); res.StatusCode != http.StatusBadRequest {
		t.Errorf("invalid denial accepted: %d", res.StatusCode)
	}
	_, b := get(t, f.login.URL+"/_control/state")
	var st State
	_ = json.Unmarshal([]byte(b), &st)
	if st.Denial != "redirect" || st.LoggedIn {
		t.Errorf("state after invalid update: %+v", st)
	}
}

func TestRequestLog(t *testing.T) {
	f := newFixture(t, State{LoggedIn: true, User: "alice", Denial: "redirect"})
	// What asked for it: the browser says so in Sec-Fetch-Dest ("image" for an <img>).
	req, _ := http.NewRequest("GET", f.proxy.URL+"/", nil)
	req.Header.Set("Sec-Fetch-Dest", "image")
	do(t, req)
	get(t, f.proxy.URL+"/missing")
	control(t, f, `{"logged_in": false}`)
	get(t, f.proxy.URL+"/sw.js")

	_, b := get(t, f.login.URL+"/_control/requests")
	var log struct {
		Total    int       `json:"total"`
		Requests []Request `json:"requests"`
	}
	if err := json.Unmarshal([]byte(b), &log); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range log.Requests {
		got = append(got, r.Method+" "+r.Path+" "+http.StatusText(r.Status))
	}
	want := []string{"GET / OK", "GET /missing Not Found", "GET /sw.js Found"}
	if log.Total != 3 || !reflect.DeepEqual(got, want) {
		t.Errorf("log: total %d %v", log.Total, got)
	}
	if log.Requests[0].Dest != "image" || log.Requests[1].Dest != "" {
		t.Errorf("dest: %q and %q, want \"image\" and none", log.Requests[0].Dest, log.Requests[1].Dest)
	}

	req, _ = http.NewRequest("POST", f.login.URL+"/_control/requests/reset", nil)
	do(t, req)
	_, b = get(t, f.login.URL+"/_control/requests")
	if !strings.Contains(b, `"total": 0`) {
		t.Errorf("after reset: %s", b)
	}
}

// The log also lists where each visit to the login page was sent from (its rd), so a test can
// tell that a request never followed the proxy's redirect, whatever the browser reports.
func TestRequestLogListsLoginVisits(t *testing.T) {
	f := newFixture(t, State{Denial: "redirect"})
	get(t, f.proxy.URL+"/api/widgets") // refused with a redirect, which this client does not follow
	from := f.proxy.URL + "/"
	get(t, f.login.URL+"/login?rd="+url.QueryEscape(from))

	_, b := get(t, f.login.URL+"/_control/requests")
	var log struct {
		Logins []string `json:"logins"`
	}
	if err := json.Unmarshal([]byte(b), &log); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(log.Logins, []string{from}) {
		t.Errorf("logins %v, want [%s]", log.Logins, from)
	}

	req, _ := http.NewRequest("POST", f.login.URL+"/_control/requests/reset", nil)
	do(t, req)
	_, b = get(t, f.login.URL+"/_control/requests")
	if !strings.Contains(b, `"logins": null`) {
		t.Errorf("after reset: %s", b)
	}
}

func TestParseUsers(t *testing.T) {
	got, err := parseUsers("alice=admins|ops, bob=users,guest=")
	want := []User{{"alice", []string{"admins", "ops"}}, {"bob", []string{"users"}}, {"guest", nil}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v", got, err)
	}
	if _, err := parseUsers("=x"); err == nil {
		t.Error("empty name accepted")
	}
}

// Regression test for #189: the login returned to any http(s) host, an open redirect.
func TestLoginReturnsOnlyToTheProxy(t *testing.T) {
	proxy := []string{"localhost:8000", "127.0.0.1:8000"}
	for in, want := range map[string]string{
		"http://localhost:8000/x?y=1": "http://localhost:8000/x?y=1",
		"http://127.0.0.1:8000/":      "http://127.0.0.1:8000/",
		"http://127.0.0.1:8000":       "http://127.0.0.1:8000/",
		"http://evil.example/x":       "/login",
		"http://localhost:8001/":      "/login",
		"http://localhost:8000@evil/": "/login",
		"//evil.example/":             "/login",
		"/x":                          "/login",
		"javascript:alert(1)":         "/login",
		"":                            "/login",
	} {
		if got := safeReturn(in, proxy); got != want {
			t.Errorf("safeReturn(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBrowserHosts(t *testing.T) {
	for listen, want := range map[string][]string{
		"127.0.0.1:8000": {"localhost:8000", "127.0.0.1:8000"},
		":8000":          {"localhost:8000", "127.0.0.1:8000"},
		"0.0.0.0:8000":   {"localhost:8000", "127.0.0.1:8000"},
		"porch.lan:8000": {"porch.lan:8000"},
	} {
		if got := browserHosts(listen); !reflect.DeepEqual(got, want) {
			t.Errorf("browserHosts(%q) = %v, want %v", listen, got, want)
		}
	}
}
