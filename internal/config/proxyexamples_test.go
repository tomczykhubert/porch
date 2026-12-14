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
	Networks map[string]composeNetwork `yaml:"networks"`
}

type composeNetwork struct {
	EnableIPv6 *bool `yaml:"enable_ipv6"` // nil when the file does not say
	IPAM       struct {
		Config []struct {
			Subnet string `yaml:"subnet"`
		} `yaml:"config"`
	} `yaml:"ipam"`
}

type composeService struct {
	Image    string          `yaml:"image"`
	Command  []string        `yaml:"command"`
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
			ex.checkOnlyProxyAndPorchShare(t, network)
			ex.checkEveryAddressIsFixed(t, network)
			if ipv6 := ex.compose.Networks[network].EnableIPv6; ipv6 == nil || *ipv6 {
				t.Errorf("network %q must set enable_ipv6: false: over IPv6 the proxy would arrive from another address", network)
			}
		})
	}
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

// checkEveryAddressIsFixed fails unless every service on the network has its own fixed address in
// the network's subnet. Docker gives a service without one a free address, which can be the
// proxy's if that service starts first: the proxy then cannot start, and the trusted address
// belongs to another container.
func (ex proxyExample) checkEveryAddressIsFixed(t *testing.T, network string) {
	t.Helper()
	owners := map[netip.Addr]string{} // address -> service
	for name, service := range ex.compose.Services {
		settings, on := service.Networks[network]
		if !on {
			continue
		}
		address, err := netip.ParseAddr(settings.IPv4Address)
		if err != nil {
			t.Errorf("service %q has no fixed ipv4_address on network %q", name, network)
			continue
		}
		if !ex.networkHasSubnetWith(network, address) {
			t.Errorf("network %q has no subnet that contains %s, the address of %q", network, address, name)
		}
		if other, taken := owners[address]; taken {
			t.Errorf("services %q and %q both have the address %s on network %q", other, name, address, network)
		}
		owners[address] = name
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

// oauth2-proxy believes X-Forwarded-* from the addresses in --trusted-proxy-ip. In an example it
// must name the proxy's own address on the network the two share, so that nothing else, whatever
// it can reach, is believed.
func TestOAuth2ProxyExamplesTrustOnlyTheProxy(t *testing.T) {
	const flag = "--trusted-proxy-ip="
	for _, ex := range loadProxyExamples(t) {
		oauth2, ok := ex.compose.Services["oauth2-proxy"]
		if !ok {
			continue
		}
		t.Run(ex.name, func(t *testing.T) {
			trusted := ""
			for _, arg := range oauth2.Command {
				if value, found := strings.CutPrefix(arg, flag); found {
					trusted = value
				}
			}
			address, err := netip.ParseAddr(trusted)
			if err != nil {
				t.Fatalf("oauth2-proxy has no %s<address of the proxy>: %v", flag, err)
			}
			for network := range oauth2.Networks {
				proxy, shared := ex.compose.Services[ex.proxy].Networks[network]
				if shared && proxy.IPv4Address == address.String() && ex.networkHasSubnetWith(network, address) {
					return
				}
			}
			t.Errorf("%s names %s, which is not the address of %q on a network it shares with oauth2-proxy, inside that network's subnet", flag, address, ex.proxy)
		})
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

// The copy lists, matched only at the start of a line so that a comment naming them never counts.
var (
	caddyCopyHeaders = regexp.MustCompile(`(?m)^\s*copy_headers\s+([^#\n]+)`)
	// A label as a map entry (`key: value`) or as a list item (`- key=value`), quoted or not.
	traefikResponse = regexp.MustCompile(`(?mi)^\s*(?:-\s*)?["']?traefik\.http\.middlewares\.[^.\s]+\.forwardauth\.authResponseHeaders["']?\s*[:=]\s*["']?([^"'\s#]+)`)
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
	return headersCopiedIn(string(readFile(t, filepath.Join(ex.dir, file))), pattern, separator)
}

// headersCopiedIn is the lower-cased header names on the copy lists that pattern finds in text.
func headersCopiedIn(text string, pattern *regexp.Regexp, separator string) map[string]bool {
	copied := map[string]bool{}
	for _, m := range pattern.FindAllStringSubmatch(text, -1) {
		for _, name := range strings.Split(strings.TrimSpace(m[1]), separator) {
			if name = strings.TrimSpace(name); name != "" {
				copied[strings.ToLower(name)] = true
			}
		}
	}
	return copied
}

func TestProxyCopyListsCountOnlyConfigLines(t *testing.T) {
	cases := []struct {
		name, text string
		pattern    *regexp.Regexp
		separator  string
		want       []string
	}{
		{"Caddy directive", "\tforward_auth a:1 {\n\t\tcopy_headers A-User A-Groups\n\t}\n", caddyCopyHeaders, " ", []string{"a-user", "a-groups"}},
		{"Caddy comment", "\t# copy_headers A-User A-Groups\n", caddyCopyHeaders, " ", nil},
		{"Traefik label as a map entry", "    labels:\n      traefik.http.middlewares.x.forwardauth.authResponseHeaders: A-User,A-Groups\n", traefikResponse, ",", []string{"a-user", "a-groups"}},
		{"Traefik label as a quoted list item", "    labels:\n      - \"traefik.http.middlewares.x.forwardauth.authResponseHeaders=A-User,A-Groups\"\n", traefikResponse, ",", []string{"a-user", "a-groups"}},
		{"Traefik comment", "      # traefik.http.middlewares.x.forwardauth.authResponseHeaders: A-User,A-Groups\n", traefikResponse, ",", nil},
		{"Traefik key named inside another line", "      note: forwardauth.authResponseHeaders=A-User,A-Groups\n", traefikResponse, ",", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := headersCopiedIn(c.text, c.pattern, c.separator)
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for _, name := range c.want {
				if !got[name] {
					t.Errorf("got %v, want %v", got, c.want)
				}
			}
		})
	}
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

// The page shows excerpts of the example files, not whole files; each block must be whole lines of
// one file of the example its section is about, so that a reader who copies it gets what CI checks.
func TestReverseProxyPageQuotesTheExampleFiles(t *testing.T) {
	page := normaliseLineEndings(string(readFile(t, "../../docs/reverse-proxy.md")))
	folders := exampleFoldersBySection(page)
	quoted := 0
	for _, section := range strings.Split(page, "\n## ")[1:] {
		heading, _, _ := strings.Cut(section, "\n")
		for _, b := range fencedBlocksWithInfo(section) {
			if b.info == "sh" || b.info == "text" {
				continue // commands to run and a diagram, not files
			}
			quoted++
			folder, ok := folders[headingAnchor(heading)]
			if !ok {
				t.Errorf("section %q quotes a %q block but is about no example folder:\n%s", heading, b.info, b.text)
				continue
			}
			if !folderHasLines(t, filepath.Join("../../examples/proxies", folder), b.text) {
				t.Errorf("section %q has a %q block that is not whole lines of one file in examples/proxies/%s:\n%s", heading, b.info, folder, b.text)
			}
		}
	}
	if quoted == 0 {
		t.Error("docs/reverse-proxy.md quotes no example file")
	}
}

// exampleRow is a row of the page's table of examples, which links each folder to its section:
// | [`caddy-authentik`](#caddy-and-authentik) | ...
var exampleRow = regexp.MustCompile("(?m)^\\| \\[`([a-z0-9-]+)`\\]\\(#([a-z0-9-]+)\\)")

// exampleFoldersBySection maps a section's anchor to the example folder it is about.
func exampleFoldersBySection(page string) map[string]string {
	folders := map[string]string{}
	for _, m := range exampleRow.FindAllStringSubmatch(page, -1) {
		folders[m[2]] = m[1]
	}
	return folders
}

// headingAnchor is the anchor GitHub gives a heading: lower case, spaces as "-", other
// punctuation dropped.
func headingAnchor(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(heading)) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || ('a' <= r && r <= 'z') || ('0' <= r && r <= '9'):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// folderHasLines reports whether text, which ends with a newline, is a run of whole lines of one
// file in dir or below it.
func folderHasLines(t *testing.T, dir, text string) bool {
	t.Helper()
	found := false
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			file := "\n" + normaliseLineEndings(string(readFile(t, path)))
			found = found || strings.Contains(file, "\n"+text)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// The validators in the Makefile's check-proxy-configs come from the images the examples run;
// a tag changed in one place only would check another version than readers start.
func TestMakefileValidatorsUseTheExamplesImages(t *testing.T) {
	makefile := string(readFile(t, "../../Makefile"))
	for _, variable := range []string{"CADDY_IMAGE", "AUTHELIA_IMAGE"} {
		m := regexp.MustCompile(`(?m)^` + variable + `\s*:=\s*(\S+)`).FindStringSubmatch(makefile)
		if m == nil {
			t.Errorf("the Makefile sets no %s", variable)
			continue
		}
		image := m[1]
		name, _, _ := strings.Cut(image, ":")
		used := false
		for _, ex := range loadProxyExamples(t) {
			for service, s := range ex.compose.Services {
				if got, _, _ := strings.Cut(s.Image, ":"); got != name {
					continue
				}
				used = true
				if s.Image != image {
					t.Errorf("%s: service %q runs %s, the Makefile's %s is %s", ex.name, service, s.Image, variable, image)
				}
			}
		}
		if !used {
			t.Errorf("no proxy example runs %s, the Makefile's %s", image, variable)
		}
	}
}
