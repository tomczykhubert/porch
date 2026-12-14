// Command authproxy is a development and test stand-in for a forward-auth proxy (Caddy with
// authentik, Authelia, oauth2-proxy…) in front of Porch. It is not part of the product.
//
// Every request to -listen waits -delay (the cost of a real auth check), then:
//   - logged in: is forwarded to -upstream with the user and groups headers set (and any
//     client-sent copies of them removed);
//   - logged out: gets a 302 to the login page on another origin (-login-listen), or a 401.
//
// The login server shows a page to log in as one of -users, /logout ends the session, and
// /_control/ lets tests read and change the state and read the request log:
//
//	GET  /_control/state             current state
//	POST /_control/state             partial update, e.g. {"logged_in": false, "denial": "401"}
//	GET  /_control/requests          {"total": n, "requests": [...], "logins": [rd, ...]}
//	POST /_control/requests/reset    clear the log
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func main() {
	opts, addrs, err := parseFlags()
	if err != nil {
		fail("%v", err)
	}
	s := New(opts)
	errc := make(chan error, 2)
	go func() { errc <- serve(addrs.proxy, s.Proxy()) }()
	go func() { errc <- serve(addrs.login, s.Login()) }()
	// Warn, so the addresses show even with -quiet.
	opts.Logger.Warn("forward-auth stand-in", "app", "http://"+publicHost(addrs.proxy),
		"login", "http://"+publicHost(addrs.login), "upstream", opts.Upstream.String(), "delay_ms", opts.State.DelayMS)
	fail("%v", <-errc)
}

type addresses struct{ proxy, login string }

func parseFlags() (Options, addresses, error) {
	var a addresses
	flag.StringVar(&a.proxy, "listen", "127.0.0.1:8000", "address of the proxy (the app's public address)")
	flag.StringVar(&a.login, "login-listen", "127.0.0.1:8001", "address of the login server (another origin)")
	upstream := flag.String("upstream", "http://127.0.0.1:7672", "the app")
	userHeader := flag.String("user-header", "Remote-User", "header carrying the user name")
	groupsHeader := flag.String("groups-header", "Remote-Groups", "header carrying the groups")
	separator := flag.String("separator", ",", "separator between groups")
	users := flag.String("users", "alice=admins,bob=users", "users offered at login: name=group|group,...")
	delay := flag.Duration("delay", 200*time.Millisecond, "wait before answering each request")
	loggedOut := flag.Bool("logged-out", false, "start logged out (default: logged in as the first user)")
	denial := flag.String("denial", "redirect", "how to refuse while logged out: redirect or 401")
	quiet := flag.Bool("quiet", false, "do not log every request")
	flag.Parse()

	up, err := url.Parse(*upstream)
	if err != nil {
		return Options{}, a, fmt.Errorf("upstream: %w", err)
	}
	list, err := parseUsers(*users)
	if err != nil {
		return Options{}, a, fmt.Errorf("users: %w", err)
	}
	state := State{
		LoggedIn: !*loggedOut,
		User:     list[0].Name,
		Groups:   list[0].Groups,
		Denial:   *denial,
		DelayMS:  int(delay.Milliseconds()),
	}
	if err := checkState(state); err != nil {
		return Options{}, a, err
	}
	level := slog.LevelInfo
	if *quiet {
		level = slog.LevelWarn
	}
	return Options{
		Upstream:     up,
		LoginURL:     &url.URL{Scheme: "http", Host: publicHost(a.login)},
		ProxyHosts:   browserHosts(a.proxy),
		UserHeader:   *userHeader,
		GroupsHeader: *groupsHeader,
		Separator:    *separator,
		Users:        list,
		State:        state,
		Logger:       slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})),
	}, a, nil
}

func serve(addr string, h http.Handler) error {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}

// publicHost turns a listen address into one a browser can open (":8001" -> "localhost:8001").
func publicHost(listen string) string {
	if strings.HasPrefix(listen, ":") || strings.HasPrefix(listen, "0.0.0.0:") || strings.HasPrefix(listen, "127.0.0.1:") {
		return "localhost" + listen[strings.LastIndex(listen, ":"):]
	}
	return listen
}

// browserHosts lists the hosts a browser may use for a listen address: on loopback or every
// interface both localhost and 127.0.0.1 (make dev prints the first; the tests open the second).
func browserHosts(listen string) []string {
	public := publicHost(listen)
	if public == listen {
		return []string{listen}
	}
	return []string{public, "127.0.0.1" + listen[strings.LastIndex(listen, ":"):]}
}

// parseUsers reads "alice=admins|ops,bob=users,guest=".
func parseUsers(s string) ([]User, error) {
	var users []User
	for _, part := range strings.Split(s, ",") {
		name, groups, _ := strings.Cut(strings.TrimSpace(part), "=")
		if name == "" {
			return nil, fmt.Errorf("empty user name in %q", s)
		}
		u := User{Name: name}
		if groups != "" {
			u.Groups = strings.Split(groups, "|")
		}
		users = append(users, u)
	}
	return users, nil
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "authproxy: "+format+"\n", args...)
	os.Exit(1)
}
