package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Login is the identity provider's side: the login page, logout, and the control API tests use
// to read and change the state.
func (s *Server) Login() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("GET /logout", s.logout)
	mux.HandleFunc("GET /_control/state", s.getState)
	mux.HandleFunc("POST /_control/state", s.setState)
	mux.HandleFunc("GET /_control/requests", s.getRequests)
	mux.HandleFunc("POST /_control/requests/reset", s.resetRequests)
	return mux
}

var loginTemplate = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Login</title>
<style>body{font:16px system-ui;max-width:28rem;margin:4rem auto;padding:0 1rem}button{font:inherit;padding:.5rem 1rem;margin:.25rem 0;width:100%}</style>
</head><body>
<h1>Login</h1>
<p>Forward-auth stand-in. Log in as:</p>
{{range $i, $u := .Users}}<form method="post" action="/login">
<input type="hidden" name="user" value="{{$i}}"><input type="hidden" name="rd" value="{{$.RD}}">
<button>{{$u.Name}}{{if $u.Groups}} ({{range $j, $g := $u.Groups}}{{if $j}}, {{end}}{{$g}}{{end}}){{end}}</button>
</form>{{end}}
</body></html>`))

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.logins = append(s.logins, r.URL.Query().Get("rd"))
	if len(s.logins) > maxLog {
		s.logins = s.logins[len(s.logins)-maxLog:]
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = loginTemplate.Execute(w, map[string]any{"Users": s.opts.Users, "RD": r.URL.Query().Get("rd")})
}

// login logs in as the chosen user and returns to where the proxy sent the browser from.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	i, err := strconv.Atoi(r.FormValue("user"))
	if err != nil || i < 0 || i >= len(s.opts.Users) {
		http.Error(w, "unknown user", http.StatusBadRequest)
		return
	}
	u := s.opts.Users[i]
	s.mu.Lock()
	s.state.LoggedIn, s.state.User, s.state.Groups = true, u.Name, u.Groups
	s.mu.Unlock()
	s.opts.Logger.Info("logged in", "user", u.Name, "groups", u.Groups)
	http.Redirect(w, r, safeReturn(r.FormValue("rd"), s.opts.ProxyHosts), http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	s.state.LoggedIn = false
	s.mu.Unlock()
	s.opts.Logger.Info("logged out")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, `<!doctype html><title>Logged out</title><h1>Logged out</h1><p><a href="/login">Log in</a></p>`)
}

func (s *Server) getState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.snapshot())
}

// setState applies a partial update: only the fields present in the body change.
func (s *Server) setState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	next := s.state
	err := json.NewDecoder(r.Body).Decode(&next)
	if err == nil {
		err = checkState(next)
	}
	if err == nil {
		s.state = next
	}
	s.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.opts.Logger.Info("state changed", "state", next)
	writeJSON(w, s.snapshot())
}

func checkState(st State) error {
	if st.Denial != "redirect" && st.Denial != "401" {
		return fmt.Errorf("denial must be \"redirect\" or \"401\", not %q", st.Denial)
	}
	if st.DelayMS < 0 {
		return fmt.Errorf("delay_ms must not be negative")
	}
	return nil
}

func (s *Server) getRequests(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, map[string]any{"total": s.total, "requests": s.log, "logins": s.logins})
}

func (s *Server) resetRequests(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	s.total, s.log, s.logins = 0, nil, nil
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// safeReturn is where the login sends the browser: the rd the proxy gave it, but only on one of
// the proxy's own hosts, so the login page is no open redirect. Anything else goes back to the
// login page.
func safeReturn(rd string, proxyHosts []string) string {
	u, err := url.Parse(rd)
	if err != nil || u.Scheme != "http" {
		return "/login"
	}
	for _, host := range proxyHosts {
		if u.Host == host {
			// Built from the proxy's host, so only the path and query come from rd. The "/" is
			// written out after the host, so a reader (and CodeQL) can see where rd begins.
			return "http://" + host + "/" + strings.TrimPrefix(u.RequestURI(), "/")
		}
	}
	return "/login"
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
