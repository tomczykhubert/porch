package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The default port is written in the Dockerfile and in every example that talks to the container.
// None of them is started in CI, so a mismatch would pass every other check.
func TestShippedFilesUseTheDefaultPort(t *testing.T) {
	port := strings.TrimPrefix(defaultListen, ":")
	cases := []struct {
		file    string
		pattern string
	}{
		{"Dockerfile", `(?m)^EXPOSE (\d+)$`},
		{"examples/quickstart/compose.yaml", `(?m)^\s+- "\d+:(\d+)"$`},
		{"examples/proxies/caddy-none/Caddyfile", `reverse_proxy porch:(\d+)`},
		{"examples/proxies/caddy-authentik/Caddyfile", `reverse_proxy porch:(\d+)`},
		{"examples/proxies/caddy-oauth2-proxy/Caddyfile", `reverse_proxy porch:(\d+)`},
		{"examples/proxies/traefik-authelia/compose.yaml", `services\.porch\.loadbalancer\.server\.port: "(\d+)"`},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			text, err := os.ReadFile(filepath.Join("..", "..", c.file))
			if err != nil {
				t.Fatal(err)
			}
			m := regexp.MustCompile(c.pattern).FindSubmatch(text)
			if m == nil {
				t.Fatalf("%s: no match for %s", c.file, c.pattern)
			}
			if string(m[1]) != port {
				t.Errorf("%s names port %s, the server listens on %s", c.file, m[1], port)
			}
		})
	}
}
