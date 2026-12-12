package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthcheckURL(t *testing.T) {
	cases := map[string]string{
		":8080":          "http://127.0.0.1:8080/healthz",
		"0.0.0.0:8080":   "http://127.0.0.1:8080/healthz",
		"[::]:8080":      "http://127.0.0.1:8080/healthz",
		"127.0.0.1:9000": "http://127.0.0.1:9000/healthz",
		"[::1]:9000":     "http://[::1]:9000/healthz",
		"porch.lan:80":   "http://porch.lan:80/healthz",
	}
	for listen, want := range cases {
		got, err := healthcheckURL(listen)
		if err != nil || got != want {
			t.Errorf("healthcheckURL(%q) = %q, %v; want %q", listen, got, err, want)
		}
	}
	if _, err := healthcheckURL("8080"); err == nil {
		t.Error("healthcheckURL(\"8080\") should fail without a colon")
	}
}

func TestHealthcheck(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
		}
	}))
	defer ok.Close()
	if err := healthcheck(ok.Listener.Addr().String()); err != nil {
		t.Errorf("healthy server: %v", err)
	}

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer failing.Close()
	if err := healthcheck(failing.Listener.Addr().String()); err == nil {
		t.Error("503 should be unhealthy")
	}

	// A port nothing listens on.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	if err := healthcheck(addr); err == nil {
		t.Error("closed port should be unhealthy")
	}
}
