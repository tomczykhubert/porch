package main

import (
	"net"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The default port is written in the Dockerfile and in every example that talks to the container.
// Nothing in CI reads EXPOSE or starts the proxy examples, and image.yml runs only when the image
// or the quick start changes, so a mismatch would pass every other check.
func TestShippedFilesUseTheDefaultPort(t *testing.T) {
	_, port, err := net.SplitHostPort(defaultListen)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"Dockerfile":                                     `(?m)^EXPOSE (\d+)$`,
		"examples/quickstart/compose.yaml":               `(?m)^\s+- "\d+:(\d+)"$`,
		"examples/proxies/traefik-authelia/compose.yaml": `(?m)^\s*-?\s*"?traefik\.http\.services\.porch\.loadbalancer\.server\.port"?\s*[:=]\s*"?(\d+)"?\s*$`,
	}
	caddyfiles, err := filepath.Glob(filepath.Join("..", "..", "examples", "proxies", "*", "Caddyfile"))
	if err != nil || len(caddyfiles) == 0 {
		t.Fatalf("no Caddyfile under examples/proxies: %v", err)
	}
	for _, f := range caddyfiles {
		rel, _ := filepath.Rel(filepath.Join("..", ".."), f)
		cases[rel] = `(?m)^\s*reverse_proxy\s+porch:(\d+)`
	}
	for file, pattern := range cases {
		t.Run(file, func(t *testing.T) {
			text, err := os.ReadFile(filepath.Join("..", "..", file))
			if err != nil {
				t.Fatal(err)
			}
			matches := regexp.MustCompile(pattern).FindAllSubmatch(text, -1)
			if len(matches) == 0 {
				t.Fatalf("%s: no line matches %s", file, pattern)
			}
			for _, m := range matches {
				if string(m[1]) != port {
					t.Errorf("%s names port %s, the server listens on %s", file, m[1], port)
				}
			}
		})
	}
}
