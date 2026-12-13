package config

import (
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The proxy examples (examples/proxies/<proxy>-<identity provider>/) are copied by readers who
// then trust a proxy with the right to say who a viewer is. These tests keep each one from
// becoming a way to get that wrong: a trusted subnet, a published port, a header the proxy does
// not copy. They read the compose files and the proxy's own file as text or small structs, so
// they need no Docker.

// composeFile is the part of a Compose file these tests read.
type composeFile struct {
	Services map[string]composeService `yaml:"services"`
	Networks map[string]struct {
		IPAM struct {
			Config []struct {
				Subnet string `yaml:"subnet"`
			} `yaml:"config"`
		} `yaml:"ipam"`
	} `yaml:"networks"`
}

type composeService struct {
	Image    string          `yaml:"image"`
	Ports    []any           `yaml:"ports"`
	Networks serviceNetworks `yaml:"networks"`
}

type serviceNetwork struct {
	IPv4Address string `yaml:"ipv4_address"`
}

// serviceNetworks is a service's networks by name. Compose allows a list of names (no settings)
// or a map from name to settings; both are read into the map.
type serviceNetworks map[string]serviceNetwork

func (n *serviceNetworks) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.SequenceNode {
		var names []string
		if err := node.Decode(&names); err != nil {
			return err
		}
		*n = serviceNetworks{}
		for _, name := range names {
			(*n)[name] = serviceNetwork{}
		}
		return nil
	}
	type plain map[string]serviceNetwork // without the method, so decoding does not recurse
	var m plain
	if err := node.Decode(&m); err != nil {
		return err
	}
	*n = serviceNetworks(m)
	return nil
}

// proxyExample is one folder of examples/proxies.
type proxyExample struct {
	name    string // the folder's name, e.g. caddy-authentik
	dir     string
	proxy   string // the proxy's service name in compose.yaml: the folder name up to the first "-"
	compose composeFile
	config  *Config
}

func loadProxyExamples(t *testing.T) []proxyExample {
	t.Helper()
	dirs, err := filepath.Glob("../../examples/proxies/*")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no proxy examples in examples/proxies: %v", err)
	}
	var examples []proxyExample
	for _, dir := range dirs {
		name := filepath.Base(dir)
		proxy, _, _ := strings.Cut(name, "-")
		var compose composeFile
		if err := yaml.Unmarshal(readFile(t, filepath.Join(dir, "compose.yaml")), &compose); err != nil {
			t.Fatalf("%s/compose.yaml: %v", name, err)
		}
		cfg, err := Load(filepath.Join(dir, "config", "porch.yaml"))
		if err != nil {
			t.Fatalf("%v", err)
		}
		examples = append(examples, proxyExample{name, dir, proxy, compose, cfg})
	}
	return examples
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestProxyExamplesTrustOnlyTheProxy(t *testing.T) {
	for _, ex := range loadProxyExamples(t) {
		t.Run(ex.name, func(t *testing.T) {
			if ex.config.Auth.Mode != "forward" {
				t.Skip("no proxy headers are read in this mode")
			}
			trusted := ex.config.Auth.TrustedProxies
			if len(trusted) != 1 || trusted[0].Bits() != trusted[0].Addr().BitLen() {
				t.Fatalf("trusted_proxies must be the one address of the proxy, got %v", trusted)
			}
			address := trusted[0].Addr()

			proxy := ex.compose.Services[ex.proxy]
			network := ""
			for name, n := range proxy.Networks {
				if n.IPv4Address == address.String() {
					network = name
				}
			}
			if network == "" {
				t.Fatalf("service %q has no network with ipv4_address %s, the trusted address", ex.proxy, address)
			}
			if !ex.networkHasSubnetWith(network, address) {
				t.Errorf("network %q has no subnet that contains %s", network, address)
			}
			ex.checkOnlyProxyAndPorchShare(t, network)
		})
	}
}

func (ex proxyExample) networkHasSubnetWith(network string, address netip.Addr) bool {
	for _, c := range ex.compose.Networks[network].IPAM.Config {
		if subnet, err := netip.ParsePrefix(c.Subnet); err == nil && subnet.Contains(address) {
			return true
		}
	}
	return false
}

// checkOnlyProxyAndPorchShare fails if a service besides the proxy and Porch is on the network:
// it could then reach Porch from its own address, but never from the proxy's.
func (ex proxyExample) checkOnlyProxyAndPorchShare(t *testing.T, network string) {
	t.Helper()
	if _, ok := ex.compose.Services["porch"].Networks[network]; !ok {
		t.Errorf("service porch is not on network %q", network)
	}
	for name, service := range ex.compose.Services {
		if _, on := service.Networks[network]; on && name != "porch" && name != ex.proxy {
			t.Errorf("service %q is on network %q, which only %q and porch may share", name, network, ex.proxy)
		}
	}
}

func TestProxyExamplesDoNotPublishPorch(t *testing.T) {
	for _, ex := range loadProxyExamples(t) {
		t.Run(ex.name, func(t *testing.T) {
			porch, ok := ex.compose.Services["porch"]
			if !ok {
				t.Fatal("compose.yaml has no service named porch")
			}
			if len(porch.Ports) > 0 {
				t.Errorf("porch publishes %v: it must be reached only through the proxy", porch.Ports)
			}
		})
	}
}

var (
	caddyCopyHeaders = regexp.MustCompile(`(?m)^\s*copy_headers\s+([^#\n]+)`)
	traefikResponse  = regexp.MustCompile(`(?i)forwardauth\.authResponseHeaders["']?\s*[:=]\s*([^"'\s]+)`) // a label as a map entry or as key=value
)

func TestProxyExamplesCopyTheHeadersPorchReads(t *testing.T) {
	for _, ex := range loadProxyExamples(t) {
		t.Run(ex.name, func(t *testing.T) {
			if ex.config.Auth.Mode != "forward" {
				t.Skip("no proxy headers are read in this mode")
			}
			copied := ex.copiedHeaders(t)
			// A proxy removes a client's own copy of a header only if it copies that header, so
			// the groups header matters as much as the user one.
			for _, want := range []string{ex.config.Auth.Headers.User, ex.config.Auth.Headers.Groups} {
				if !copied[strings.ToLower(want)] {
					t.Errorf("the proxy does not copy %q to Porch; it copies %v", want, copied)
				}
			}
		})
	}
}

// copiedHeaders is the lower-cased names of the headers the example's proxy passes to Porch.
func (ex proxyExample) copiedHeaders(t *testing.T) map[string]bool {
	t.Helper()
	var pattern *regexp.Regexp
	var file string
	var separator string
	switch ex.proxy {
	case "caddy":
		pattern, file, separator = caddyCopyHeaders, "Caddyfile", " "
	case "traefik":
		pattern, file, separator = traefikResponse, "compose.yaml", ","
	default:
		t.Fatalf("%s: unknown proxy %q: teach copiedHeaders where it lists the copied headers", ex.name, ex.proxy)
	}
	copied := map[string]bool{}
	for _, m := range pattern.FindAllSubmatch(readFile(t, filepath.Join(ex.dir, file)), -1) {
		for _, name := range strings.Split(strings.TrimSpace(string(m[1])), separator) {
			copied[strings.ToLower(strings.TrimSpace(name))] = true
		}
	}
	return copied
}

func TestProxyExamplesUseTheQuickStartImage(t *testing.T) {
	var quickstart composeFile
	if err := yaml.Unmarshal(readFile(t, "../../examples/quickstart/compose.yaml"), &quickstart); err != nil {
		t.Fatal(err)
	}
	want := quickstart.Services["porch"].Image
	if want == "" {
		t.Fatal("the quick start has no porch image")
	}
	for _, ex := range loadProxyExamples(t) {
		if got := ex.compose.Services["porch"].Image; got != want {
			t.Errorf("%s: porch image is %q, the quick start's is %q", ex.name, got, want)
		}
	}
}

// The page shows excerpts of the example files, not whole files; each block must be a piece of
// one, so that a reader who copies it gets what CI checks.
func TestReverseProxyPageQuotesTheExampleFiles(t *testing.T) {
	var files []string
	err := filepath.WalkDir("../../examples/proxies", func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, normaliseLineEndings(string(readFile(t, path))))
		}
		return err
	})
	if err != nil || len(files) == 0 {
		t.Fatalf("no example files: %v", err)
	}
	all := strings.Join(files, "\n")

	blocks := fencedBlocksWithInfo(string(readFile(t, "../../docs/reverse-proxy.md")))
	quoted := 0
	for _, b := range blocks {
		if b.info == "sh" || b.info == "text" {
			continue // commands to run and a diagram, not files
		}
		quoted++
		if !strings.Contains(all, b.text) {
			t.Errorf("docs/reverse-proxy.md has a %q block that is in no file of examples/proxies:\n%s", b.info, b.text)
		}
	}
	if quoted == 0 {
		t.Error("docs/reverse-proxy.md quotes no example file")
	}
}
