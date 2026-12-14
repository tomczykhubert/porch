package widgets

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	requestSecret = "s3cret-token"
	bodyMarker    = "BODY-MARKER" // every error body in these tests carries it
)

func secretHeader() http.Header {
	return http.Header{"Authorization": {"Bearer " + requestSecret}}
}

// checkErrorLeaksNothing fails when an error carries the secret, an error body or an address.
func checkErrorLeaksNothing(t *testing.T, err error) {
	t.Helper()
	for _, leak := range []string{requestSecret, bodyMarker, "http://"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error %q contains %q", err, leak)
		}
	}
}

func TestGetJSON(t *testing.T) {
	answer := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}
	// over is valid JSON one byte longer than maxAnswer; exact is valid JSON of maxAnswer bytes.
	over := `"` + strings.Repeat("a", maxAnswer-1) + `"`
	exact := `"` + strings.Repeat("a", maxAnswer-2) + `"`

	for _, tc := range []struct {
		name      string
		handler   http.HandlerFunc
		base      string // appended to the server's address
		path      string
		want      any
		wantError string
	}{
		{name: "a JSON 200 is decoded into the destination",
			handler: answer(200, `{"count":7}`), path: "/api/x", want: map[string]any{"count": 7.0}},
		{name: "the secret arrives as a header, and the path joins a base with a sub-path and a trailing slash",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/sub/api/x" || r.Header.Get("Authorization") != "Bearer "+requestSecret {
					w.WriteHeader(http.StatusTeapot)
					return
				}
				_, _ = w.Write([]byte(`{"ok":true}`))
			},
			base: "/sub/", path: "/api/x", want: map[string]any{"ok": true}},
		{name: "401 is an error naming the status, without its body",
			handler: answer(401, `{"message":"`+bodyMarker+`"}`), path: "/api/x", wantError: "GET /api/x: 401 Unauthorized"},
		{name: "403 is the same as 401",
			handler: answer(403, `{"message":"`+bodyMarker+`"}`), path: "/api/x", wantError: "GET /api/x: 403 Forbidden"},
		{name: "500 with a plain-text body: the status only",
			handler: answer(500, bodyMarker+" went wrong"), path: "/api/x", wantError: "GET /api/x: 500 Internal Server Error"},
		{name: "a reason phrase chosen by the app is not echoed",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				conn, buf, _ := w.(http.Hijacker).Hijack()
				defer conn.Close()
				_, _ = buf.WriteString("HTTP/1.1 403 " + bodyMarker + "\r\nContent-Length: 0\r\n\r\n")
				_ = buf.Flush()
			},
			path: "/api/x", wantError: "GET /api/x: 403 Forbidden"},
		{name: "an empty 401 (as Proxmox)",
			handler: answer(401, ""), path: "/api/x", wantError: "GET /api/x: 401 Unauthorized"},
		{name: "an HTML 200 (a login page) is an error",
			handler: answer(200, "<html>"+bodyMarker+"</html>"), path: "/api/x", wantError: "GET /api/x: invalid character"},
		{name: "an answer over the cap is an error, not a truncated decode",
			handler: answer(200, over), path: "/api/x", wantError: "GET /api/x: the answer is over 1 MiB"},
		{name: "an answer of exactly the cap is read",
			handler: answer(200, exact), path: "/api/x", want: exact[1 : len(exact)-1]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			t.Cleanup(srv.Close)

			var got any
			err := getJSON(context.Background(), &http.Client{}, srv.URL+tc.base, tc.path, secretHeader(), &got)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("got %v, %v; want an error with %q", got, err, tc.wantError)
				}
				checkErrorLeaksNothing(t, err)
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %.80v, %v; want %.80v", got, err, tc.want)
			}
		})
	}
}

// The client here follows redirects as Go's default does, so the helper must stop them itself.
func TestGetJSONNeverFollowsARedirect(t *testing.T) {
	var reached atomic.Bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	t.Cleanup(elsewhere.Close)
	app := httptest.NewServer(http.RedirectHandler(elsewhere.URL+"/login", http.StatusFound))
	t.Cleanup(app.Close)

	var got any
	err := getJSON(context.Background(), &http.Client{}, app.URL, "/api/x", secretHeader(), &got)
	if err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("got %v, %v; want an error naming the 302", got, err)
	}
	checkErrorLeaksNothing(t, err)
	if reached.Load() {
		t.Error("the request followed the redirect")
	}
}

func TestGetJSONStopsAtTheDeadline(t *testing.T) {
	hang := make(chan struct{})
	app := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hang }))
	t.Cleanup(func() { close(hang); app.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	var got any
	err := getJSON(ctx, &http.Client{}, app.URL, "/api/x", secretHeader(), &got)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Fatalf("err %v after %v; want the deadline within 1s", err, time.Since(start))
	}
	checkErrorLeaksNothing(t, err)
}

// Config validation keeps credentials out of a widget's address and guarantees it parses; the
// helper still drops the address from its errors. Not a guarantee for an address that does not
// parse: url.Parse's own errors can quote a fragment of it, which config makes unreachable.
func TestGetJSONErrorsNeverShowTheAddress(t *testing.T) {
	var got any
	err := getJSON(context.Background(), &http.Client{}, "http://porch:"+requestSecret+"@[::1", "/api/x", nil, &got)
	if err == nil || !strings.HasPrefix(err.Error(), "GET /api/x: ") {
		t.Fatalf("got %v, %v; want an error naming the request", got, err)
	}
	checkErrorLeaksNothing(t, err)
}

// A query from the config goes out with each value of a key in its order, encoded; the errors name
// the path without it.
func TestGetJSONQuery(t *testing.T) {
	values := []string{`b="2"`, `a=~"x|` + bodyMarker + `"`, `a="&?#"`}
	for _, tc := range []struct {
		name      string
		status    int
		wantError string
	}{
		{"the values arrive in order, as written", http.StatusOK, ""},
		{"an error names the path, not the query", http.StatusBadRequest, "GET /api/x: 400 Bad Request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked atomic.Value
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked.Store(r.URL.Query()["filter"])
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`[]`))
			}))
			t.Cleanup(srv.Close)

			var answer any
			err := getJSONQuery(context.Background(), &http.Client{}, srv.URL, "/api/x", url.Values{"filter": values}, nil, &answer)
			if got := asked.Load(); !reflect.DeepEqual(got, values) {
				t.Errorf("the app was asked for %q, want %q", got, values)
			}
			if tc.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || err.Error() != tc.wantError {
				t.Fatalf("got %v, want the error %q", err, tc.wantError)
			}
			checkErrorLeaksNothing(t, err)
		})
	}
}
