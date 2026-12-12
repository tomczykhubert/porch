package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

// User is a fake account the login page offers.
type User struct {
	Name   string   `json:"user"`
	Groups []string `json:"groups"`
}

// State is what the stand-in does with the next request. It is global, like one browser's
// session at a real identity provider; tests switch it through the control API.
type State struct {
	LoggedIn bool     `json:"logged_in"`
	User     string   `json:"user"`
	Groups   []string `json:"groups"`
	// Denial is how requests are refused while logged out: "redirect" (302 to the login, what
	// forward auth does for a browser) or "401".
	Denial  string `json:"denial"`
	DelayMS int    `json:"delay_ms"`
}

// Request is one proxied or refused request, for the log.
type Request struct {
	Time   time.Time `json:"time"`
	Method string    `json:"method"`
	Path   string    `json:"path"`
	Status int       `json:"status"`
}

// Options configures the stand-in.
type Options struct {
	Upstream     *url.URL
	LoginURL     *url.URL // public base URL of the login server, e.g. http://localhost:8001
	UserHeader   string
	GroupsHeader string
	Separator    string
	Users        []User
	State        State
	Logger       *slog.Logger
}

// Server holds the shared state of the proxy and the login server.
type Server struct {
	opts  Options
	proxy *httputil.ReverseProxy

	mu    sync.Mutex
	state State
	log   []Request
	total int
}

const maxLog = 500

// New returns a stand-in for a forward-auth proxy in front of opts.Upstream.
func New(opts Options) *Server {
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	s := &Server{opts: opts, state: opts.State}
	s.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(opts.Upstream)
			pr.SetXForwarded()
		},
	}
	return s
}

func (s *Server) snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.state
	st.Groups = append([]string(nil), st.Groups...)
	return st
}

func (s *Server) record(r *http.Request, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total++
	s.log = append(s.log, Request{Time: time.Now(), Method: r.Method, Path: r.URL.RequestURI(), Status: status})
	if len(s.log) > maxLog {
		s.log = s.log[len(s.log)-maxLog:]
	}
}

// statusRecorder captures the upstream's status for the log.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Proxy is the handler in front of the app: it waits, then refuses or forwards with the user's
// headers, as a forward-auth proxy does.
func (s *Server) Proxy() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st := s.snapshot()
		if st.DelayMS > 0 {
			select {
			case <-time.After(time.Duration(st.DelayMS) * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		// Never trust what the client sends in the identity headers.
		r.Header.Del(s.opts.UserHeader)
		r.Header.Del(s.opts.GroupsHeader)

		if !st.LoggedIn {
			status := http.StatusFound
			if st.Denial == "401" {
				status = http.StatusUnauthorized
				http.Error(w, "unauthorized", status)
			} else {
				original := "http://" + r.Host + r.URL.RequestURI()
				login := s.opts.LoginURL.JoinPath("login")
				login.RawQuery = url.Values{"rd": {original}}.Encode()
				http.Redirect(w, r, login.String(), status)
			}
			s.record(r, status)
			s.opts.Logger.Info("refused", "method", r.Method, "path", r.URL.RequestURI(), "status", status)
			return
		}

		r.Header.Set(s.opts.UserHeader, st.User)
		r.Header.Set(s.opts.GroupsHeader, strings.Join(st.Groups, s.opts.Separator))
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		s.proxy.ServeHTTP(rec, r)
		s.record(r, rec.status)
		s.opts.Logger.Info("proxied", "method", r.Method, "path", r.URL.RequestURI(), "status", rec.status, "user", st.User)
	})
}

var loginPage = template.Must(template.New("login").Parse(`<!doctype html>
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

// Login is the identity provider's side: the login page, logout, and the control API.
func (s *Server) Login() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = loginPage.Execute(w, map[string]any{"Users": s.opts.Users, "RD": r.URL.Query().Get("rd")})
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		var i int
		if _, err := fmt.Sscan(r.FormValue("user"), &i); err != nil || i < 0 || i >= len(s.opts.Users) {
			http.Error(w, "unknown user", http.StatusBadRequest)
			return
		}
		u := s.opts.Users[i]
		s.mu.Lock()
		s.state.LoggedIn, s.state.User, s.state.Groups = true, u.Name, u.Groups
		s.mu.Unlock()
		s.opts.Logger.Info("logged in", "user", u.Name, "groups", u.Groups)
		http.Redirect(w, r, safeReturn(r.FormValue("rd")), http.StatusSeeOther)
	})
	mux.HandleFunc("GET /logout", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.state.LoggedIn = false
		s.mu.Unlock()
		s.opts.Logger.Info("logged out")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><title>Logged out</title><h1>Logged out</h1><p><a href="/login">Log in</a></p>`)
	})
	mux.HandleFunc("GET /_control/state", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, s.snapshot())
	})
	mux.HandleFunc("POST /_control/state", func(w http.ResponseWriter, r *http.Request) {
		// A partial update: only the fields present in the body change.
		s.mu.Lock()
		next := s.state
		err := json.NewDecoder(r.Body).Decode(&next)
		if err == nil && next.Denial != "redirect" && next.Denial != "401" {
			err = fmt.Errorf("denial must be \"redirect\" or \"401\", not %q", next.Denial)
		}
		if err == nil && next.DelayMS < 0 {
			err = fmt.Errorf("delay_ms must not be negative")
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
	})
	mux.HandleFunc("GET /_control/requests", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		writeJSON(w, map[string]any{"total": s.total, "requests": s.log})
	})
	mux.HandleFunc("POST /_control/requests/reset", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		s.total, s.log = 0, nil
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

// safeReturn allows only absolute http(s) URLs as the post-login destination.
func safeReturn(rd string) string {
	u, err := url.Parse(rd)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "/login"
	}
	return u.String()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
