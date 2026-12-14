package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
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
	// RefusedPaths are refused even while logged in, like a proxy rule that asks more of some
	// paths than of the page (two factors for /api/, a WAF rule).
	RefusedPaths []string `json:"refused_paths"`
}

// Request is one proxied or refused request, for the log.
type Request struct {
	Time   time.Time `json:"time"`
	Method string    `json:"method"`
	Path   string    `json:"path"`
	Status int       `json:"status"`
	// Dest is what asked for it, as the browser's Sec-Fetch-Dest says: "image" for an <img>,
	// "empty" for a fetch() such as the Service Worker's, "" when not sent.
	Dest string `json:"dest"`
}

// Options configures the stand-in.
type Options struct {
	Upstream     *url.URL
	LoginURL     *url.URL // public base URL of the login server, e.g. http://localhost:8001
	ProxyHosts   []string // hosts a browser uses to reach the proxy; the login returns only there
	UserHeader   string
	GroupsHeader string
	Separator    string
	Users        []User
	State        State
	Logger       *slog.Logger
}

// Server holds the state shared by the proxy (this file) and the login server (login.go).
type Server struct {
	opts  Options
	proxy *httputil.ReverseProxy

	mu     sync.Mutex
	state  State
	log    []Request
	total  int
	logins []string // the rd of each visit to the login page: where the browser was sent from
}

const maxLog = 500

// New returns a stand-in for a forward-auth proxy in front of opts.Upstream.
func New(opts Options) *Server {
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Server{
		opts:  opts,
		state: opts.State,
		proxy: &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(opts.Upstream)
			pr.SetXForwarded()
		}},
	}
}

// Proxy is the handler in front of the app: it waits, then refuses the request or forwards it
// with the user's headers, as a forward-auth proxy does.
func (s *Server) Proxy() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st := s.snapshot()
		if !sleep(r, time.Duration(st.DelayMS)*time.Millisecond) {
			return // the client went away
		}
		// Never trust what the client sends in the identity headers.
		r.Header.Del(s.opts.UserHeader)
		r.Header.Del(s.opts.GroupsHeader)
		if !st.LoggedIn || slices.Contains(st.RefusedPaths, r.URL.Path) {
			s.deny(w, r, st.Denial)
			return
		}
		s.forward(w, r, st)
	})
}

// deny answers like forward auth without a session: a redirect to the login on its own origin,
// carrying the original URL, or a 401.
func (s *Server) deny(w http.ResponseWriter, r *http.Request, denial string) {
	var status int
	if denial == "401" {
		status = http.StatusUnauthorized
		http.Error(w, "unauthorized", status)
	} else {
		status = http.StatusFound
		login := s.opts.LoginURL.JoinPath("login")
		login.RawQuery = url.Values{"rd": {"http://" + r.Host + r.URL.RequestURI()}}.Encode()
		http.Redirect(w, r, login.String(), status)
	}
	s.record(r, status)
	s.opts.Logger.Info("refused", "method", r.Method, "path", r.URL.RequestURI(), "status", status)
}

func (s *Server) forward(w http.ResponseWriter, r *http.Request, st State) {
	r.Header.Set(s.opts.UserHeader, st.User)
	r.Header.Set(s.opts.GroupsHeader, strings.Join(st.Groups, s.opts.Separator))
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	s.proxy.ServeHTTP(rec, r)
	s.record(r, rec.status)
	s.opts.Logger.Info("proxied", "method", r.Method, "path", r.URL.RequestURI(), "status", rec.status, "user", st.User)
}

// sleep waits d, or less if the request is cancelled; it reports whether to carry on.
func sleep(r *http.Request, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	select {
	case <-time.After(d):
		return true
	case <-r.Context().Done():
		return false
	}
}

func (s *Server) snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.state
	st.Groups = append([]string(nil), st.Groups...)
	st.RefusedPaths = append([]string(nil), st.RefusedPaths...)
	return st
}

func (s *Server) record(r *http.Request, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total++
	s.log = append(s.log, Request{Time: time.Now(), Method: r.Method, Path: r.URL.RequestURI(), Status: status, Dest: r.Header.Get("Sec-Fetch-Dest")})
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
