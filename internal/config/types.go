package config

import (
	"net/netip"
	"net/url"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"
)

// URL is an absolute http(s) address.
type URL string

func (u *URL) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if n.Kind != yaml.ScalarNode {
		d.errorf(n, path, "expected an address, got %s", describe(n))
		return
	}
	s := strings.TrimSpace(n.Value)
	if !strings.Contains(s, "://") {
		d.errorf(n, path, "%q is not a URL (add https://)", withoutUserinfo(s))
		return
	}
	p, err := url.Parse(s)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
		d.errorf(n, path, "%q is not an http(s) URL", withoutUserinfo(s))
		return
	}
	*u = URL(s)
}

// withoutUserinfo hides an address's user name and password before it is shown in an error, which
// is printed and logged: everything between the scheme (or the start) and the last "@" becomes
// "***". The cut ends at the last "@" rather than at the first "/", because a password may hold
// "/", "?", "#" or "@", and a shorter cut would show the rest of it.
func withoutUserinfo(s string) string {
	at := strings.LastIndex(s, "@")
	if at < 0 {
		return s
	}
	start := 0
	if i := strings.Index(s, "://"); i >= 0 && i < at && isScheme(s[:i]) {
		start = i + len("://")
	}
	return s[:start] + "***" + s[at:]
}

// isScheme reports whether s is a URL scheme (letters, digits, "+", "-" and ".", starting with a
// letter). A "://" after the user info, as in a password's "?next=https://", is not the end of one.
func isScheme(s string) bool {
	for i, r := range s {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !letter && (i == 0 || !(r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.')) {
			return false
		}
	}
	return s != ""
}

func (URL) jsonSchema() map[string]any {
	return map[string]any{"type": "string", "pattern": "^https?://[^/]+", "format": "uri"}
}

// CIDR is an address range; a single address means just that address.
type CIDR struct{ netip.Prefix }

func (c *CIDR) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if n.Kind != yaml.ScalarNode {
		d.errorf(n, path, "expected an address or CIDR, got %s", describe(n))
		return
	}
	if p, err := netip.ParsePrefix(n.Value); err == nil {
		c.Prefix = p.Masked()
		return
	}
	if a, err := netip.ParseAddr(n.Value); err == nil {
		c.Prefix = netip.PrefixFrom(a, a.BitLen())
		return
	}
	d.errorf(n, path, "%q is not an IP address or CIDR (e.g. 172.18.0.0/16)", n.Value)
}

func (CIDR) jsonSchema() map[string]any {
	return map[string]any{"type": "string", "description": "An IP address or CIDR, e.g. 172.18.0.0/16."}
}

// Secret is a reference to a secret value: an environment variable or a file. The value itself
// never appears in the config file.
type Secret struct {
	Env  string `yaml:"env" doc:"Name of the environment variable holding the secret."`
	File string `yaml:"file" doc:"Path of the file holding the secret (e.g. a Docker secret)."`
}

func (s *Secret) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if n.Kind != yaml.MappingNode {
		d.errorf(n, path, "a secret must be { env: NAME } or { file: PATH }, not a value")
		return
	}
	d.decodeStruct(reflect.ValueOf(s).Elem(), n, path)
	if (s.Env == "") == (s.File == "") {
		d.errorf(n, path, "a secret needs exactly one of env or file")
	}
}

func (Secret) jsonSchema() map[string]any {
	ref := func(key, doc string) map[string]any {
		return map[string]any{
			"type":                 "object",
			"properties":           map[string]any{key: map[string]any{"type": "string", "minLength": 1, "description": doc}},
			"required":             []string{key},
			"additionalProperties": false,
		}
	}
	return map[string]any{
		"description": "A secret, referenced and never written here: { env: NAME } or { file: PATH }.",
		"oneOf": []any{
			ref("env", "Name of the environment variable holding the secret."),
			ref("file", "Path of the file holding the secret (e.g. a Docker secret)."),
		},
	}
}

// Icon is an icon file from the icons directory: a plain name for one file in both themes, or
// { light: FILE, dark: FILE } for one per theme. The keys name Porch's theme, not the logo's
// colour. Dark is "" when one file serves both themes; a pair needs both keys (docs/design.md §4.5a).
type Icon struct {
	Light string `yaml:"light" required:"true" doc:"File shown in Porch's light theme." example:"github-black.svg"`
	Dark  string `yaml:"dark" required:"true" doc:"File shown in Porch's dark theme." example:"github-white.svg"`
}

func (ic *Icon) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	switch n.Kind {
	case yaml.ScalarNode:
		ic.Light = n.Value
	case yaml.MappingNode:
		d.decodeStruct(reflect.ValueOf(ic).Elem(), n, path)
	default:
		d.errorf(n, path, "expected a file name or { light: FILE, dark: FILE }, got %s", describe(n))
	}
}

func (Icon) jsonSchema() map[string]any {
	file := func() map[string]any { return map[string]any{"type": "string", "pattern": iconFile.String()} }
	// The pair's branch is built by hand, so its keys' docs and examples are added here, as
	// schemaFor does.
	pair := map[string]any{}
	for _, f := range fieldsOf(reflect.TypeOf(Icon{})) {
		p := file()
		p["description"] = f.doc
		p["examples"] = []any{exampleValue(f)}
		pair[f.name] = p
	}
	return map[string]any{
		"oneOf": []any{
			file(),
			map[string]any{
				"type":                 "object",
				"properties":           pair,
				"required":             []string{"light", "dark"},
				"additionalProperties": false,
			},
		},
	}
}

// Monitor is a tile's status check.
type Monitor struct {
	// Disabled is set by `monitor: false`.
	Disabled bool
	// URL to probe instead of the tile's address.
	URL URL `yaml:"url" doc:"Address to probe instead of the tile's, such as an internal health endpoint." example:"http://immich:2283/api/server/ping"`
}

func (m *Monitor) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!bool" {
		m.Disabled = n.Value == "false"
		return
	}
	if n.Kind != yaml.MappingNode {
		d.errorf(n, path, "expected false or { url: ... }, got %s", describe(n))
		return
	}
	d.decodeStruct(reflect.ValueOf(m).Elem(), n, path)
}

func (Monitor) jsonSchema() map[string]any {
	// The branch is built by hand, so the url key's example is added here, as schemaFor does.
	url := URL("").jsonSchema()
	url["examples"] = []any{exampleValue(fieldsOf(reflect.TypeOf(Monitor{}))[0])}
	return map[string]any{
		"oneOf": []any{
			map[string]any{"type": "boolean", "description": "false turns the status check off; true keeps the default."},
			map[string]any{
				"type":                 "object",
				"properties":           map[string]any{"url": url},
				"additionalProperties": false,
			},
		},
	}
}

// Widget is a tile's widget: its type, and the type's own keys decoded into that type's struct
// (exactly one is set).
type Widget struct {
	Type    string
	Immich  *ImmichWidget
	Proxmox *ProxmoxWidget
	AdGuard *AdGuardWidget
}

func (w *Widget) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if n.Kind != yaml.MappingNode {
		d.errorf(n, path, "expected a mapping with a type, got %s", describe(n))
		return
	}
	t := widgetTypeNode(n)
	if t == nil {
		d.errorf(n, path, "missing required key %q", "type")
		return
	}
	if t.Kind != yaml.ScalarNode || t.Value == "" {
		d.errorf(t, join(path, "type"), "expected the widget's name, got %s", describe(t))
		return
	}
	w.Type = t.Value
	switch w.Type {
	case "immich":
		w.Immich = &ImmichWidget{}
		d.decode(reflect.ValueOf(w.Immich).Elem(), n, path)
	case "proxmox":
		w.Proxmox = &ProxmoxWidget{}
		d.decode(reflect.ValueOf(w.Proxmox).Elem(), n, path)
	case "adguard":
		w.AdGuard = &AdGuardWidget{}
		d.decode(reflect.ValueOf(w.AdGuard).Elem(), n, path)
	default:
		d.errorf(t, join(path, "type"), "unknown widget type %q%s; one of: %s",
			w.Type, didYouMean(w.Type, WidgetTypes), strings.Join(WidgetTypes, ", "))
	}
}

// widgetTypeNode returns the value of the mapping's "type" key, or nil.
func widgetTypeNode(n *yaml.Node) *yaml.Node {
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == "type" {
			return resolveAlias(n.Content[i+1])
		}
	}
	return nil
}

func (Widget) jsonSchema() map[string]any {
	branches := make([]any, len(widgetConfigs))
	for i, w := range widgetConfigs {
		branches[i] = schemaFor(reflect.TypeOf(w.config)) // told apart by the enum of its type key
	}
	return map[string]any{"oneOf": branches}
}
