package config

import (
	"fmt"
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

// withoutUserinfo hides an address's user name and password before an error shows it. The cut ends
// at the last "@", not at the first "/": a password may hold "/", "?", "#" or "@", and a shorter
// cut would show the rest of it.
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

// A "://" after the user info, as in a password's "?next=https://", is not the end of a scheme.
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

// Secret is a reference to a secret: the value itself never appears in the config file.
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
	// Each branch is built by hand, so its key's doc is added here, as schemaFor does.
	var refs []any
	for _, f := range fieldsOf(reflect.TypeOf(Secret{})) {
		refs = append(refs, map[string]any{
			"type":                 "object",
			"properties":           map[string]any{f.name: map[string]any{"type": "string", "minLength": 1, "description": f.doc}},
			"required":             []string{f.name},
			"additionalProperties": false,
		})
	}
	return map[string]any{
		"description": "A secret, referenced and never written here: { env: NAME } or { file: PATH }.",
		"oneOf":       refs,
	}
}

// Icon is one file for both themes (Dark is "") or one per theme. The keys name Porch's theme, not
// the logo's colour (docs/configuration.md#icons).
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

// Background is what the page shows behind its content: Porch's wallpaper when the key is absent,
// the theme's colour for `plain`, or the deployer's image (docs/configuration.md#page-background).
type Background struct {
	// Plain is set by `background: plain`.
	Plain bool
	Image Icon `yaml:"image" required:"true" doc:"Image file from the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one per theme. It covers the window and is cropped to fit." example:"mountains.jpg"`
	Blur  int  `yaml:"blur" default:"0" doc:"Blur of the image, in px, 0 to 20."`
	Dim   *int `yaml:"dim" doc:"How strongly the theme's colour covers the image, in percent, 0 to 100, in both themes. Default: 60 in the light theme, 45 in the dark one." example:"70"`
}

func (b *Background) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if n.Kind == yaml.ScalarNode && n.Value == "plain" {
		b.Plain = true
		return
	}
	if n.Kind != yaml.MappingNode {
		d.errorf(n, path, "expected plain or { image: FILE }, got %s", describe(n))
		return
	}
	d.decodeStruct(reflect.ValueOf(b).Elem(), n, path)
	// The required check passes any Icon, as it is a struct; an empty file name would otherwise read
	// as no image and show Porch's wallpaper. A pair checks its own keys.
	p := join(path, "image")
	if img := d.nodes[p]; img != nil && img.Kind == yaml.ScalarNode && b.Image.Light == "" {
		d.errorf(img, p, "must not be empty")
	}
}

func (Background) jsonSchema() map[string]any {
	return map[string]any{
		"oneOf": []any{
			map[string]any{"const": "plain", "description": "The theme's colour, without an image."},
			objectSchema(reflect.TypeOf(Background{})),
		},
	}
}

// Monitor is a tile's status check.
type Monitor struct {
	// Disabled is set by `monitor: false`.
	Disabled bool
	URL      URL `yaml:"url" doc:"Address to probe instead of the tile's, such as an internal health endpoint." example:"http://immich:2283/api/server/ping"`
}

func (m *Monitor) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if enabled, ok := boolValue(n); ok {
		m.Disabled = !enabled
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

// otherAppsKey is the key of the item in a group's tiles that places the Other apps entry, and
// otherAppsDoc its description in the schema and the reference.
const (
	otherAppsKey = "other_apps"
	otherAppsDoc = "Instead of a tile's keys: the place of the Other apps entry, which shows the apps with page: false as icons with names. The item has no other key, and the file has one at most."
)

// An item with the key other_apps is the entry, whatever else it holds, so a key beside it is
// reported as out of place rather than the entry as a tile without a name. The entry written
// without its colon, or with its key misspelt, is told as such, not as a tile missing its keys.
func (t *Tile) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	_, entry := mappingEntry(n, otherAppsKey)
	switch typo := otherAppsTypo(n); {
	case n.Kind == yaml.ScalarNode && n.Value == otherAppsKey:
		d.errorf(n, path, "expected a mapping, got %q; write other_apps: {}", n.Value)
	case typo != nil:
		d.errorf(typo, path, "unknown key %q%s", typo.Value, didYouMean(typo.Value, []string{otherAppsKey}))
	case entry != nil:
		t.OtherApps = true
		d.decodeOtherApps(n, entry, path)
	default:
		d.decodeStruct(reflect.ValueOf(t).Elem(), n, path)
	}
}

// otherAppsTypo is the key of an item that holds one key, closer to other_apps than to any key of
// a tile; nil for any other item.
func otherAppsTypo(n *yaml.Node) *yaml.Node {
	if n.Kind != yaml.MappingNode || len(n.Content) != 2 || n.Content[0].Value == otherAppsKey {
		return nil
	}
	keys := append(fieldNames(fieldsOf(reflect.TypeOf(Tile{}))), otherAppsKey)
	if suggest(n.Content[0].Value, keys) != otherAppsKey {
		return nil
	}
	return n.Content[0]
}

func (d *decoder) decodeOtherApps(item, entry *yaml.Node, path string) {
	d.checkDuplicateKeys(item, path)
	for i := 0; i+1 < len(item.Content); i += 2 {
		if key := item.Content[i]; key.Value != otherAppsKey {
			d.errorf(key, path, "unknown key %q: the other_apps item has no other key; a tile is an item of its own", key.Value)
		}
	}
	p := join(path, otherAppsKey)
	d.nodes[p] = entry
	switch {
	case entry.Kind == yaml.MappingNode && len(entry.Content) > 0:
		d.errorf(entry.Content[0], p, "unknown key %q: other_apps takes no keys", entry.Content[0].Value)
	case entry.Kind != yaml.MappingNode:
		d.errorf(entry, p, "expected {}, got %s", describe(entry))
	}
}

// mappingEntry is the key and the value of key in a mapping node; nil when n is no mapping or
// lacks the key.
func mappingEntry(n *yaml.Node, key string) (k, v *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i], resolveAlias(n.Content[i+1])
		}
	}
	return nil, nil
}

// An item of a group's links with the key other_apps is the entry in the wrong list.
func (l *Link) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if key, _ := mappingEntry(n, otherAppsKey); key != nil {
		d.errorf(key, path, "the other_apps item belongs in the group's tiles, not in its links")
		return
	}
	d.decodeStruct(reflect.ValueOf(l).Elem(), n, path)
}

func (Tile) jsonSchema() map[string]any {
	// The entry's branch is built by hand, so its doc is added here, as schemaFor does.
	entry := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"description":          otherAppsDoc,
	}
	return map[string]any{
		"oneOf": []any{
			objectSchema(reflect.TypeOf(Tile{})),
			map[string]any{
				"type":                 "object",
				"properties":           map[string]any{otherAppsKey: entry},
				"required":             []string{otherAppsKey},
				"additionalProperties": false,
			},
		},
	}
}

// AudienceList is who an item is for. An entry is a name, or names a viewer must all be in; a
// viewer passes when they match one entry.
type AudienceList [][]string

// A wrong entry or name is reported and left empty in its place, so the checks that follow still
// point at the right item.
func (a *AudienceList) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if n.Kind != yaml.SequenceNode {
		d.errorf(n, path, "expected a list, got %s", describe(n))
		return
	}
	*a = make(AudienceList, len(n.Content))
	for i, item := range n.Content {
		item, p := resolveAlias(item), fmt.Sprintf("%s[%d]", path, i)
		d.nodes[p] = item
		switch item.Kind {
		case yaml.ScalarNode:
			(*a)[i] = []string{d.audienceName(item, p)}
		case yaml.SequenceNode:
			(*a)[i] = d.audienceEntry(item, p)
		default:
			d.errorf(item, p, "expected an audience's name or a list of names, got %s", describe(item))
		}
	}
}

// `everyone` among the names is an error, not ignored: every viewer is in it, so it reads as if it
// widened the entry while it does nothing.
func (d *decoder) audienceEntry(n *yaml.Node, path string) []string {
	if len(n.Content) == 0 {
		d.errorf(n, path, "lists no audience; write a name, or the names a viewer must all be in")
		return nil
	}
	entry := make([]string, len(n.Content))
	for j, item := range n.Content {
		item, p := resolveAlias(item), fmt.Sprintf("%s[%d]", path, j)
		d.nodes[p] = item
		if item.Kind != yaml.ScalarNode {
			d.errorf(item, p, "expected an audience's name, got %s", describe(item))
			continue
		}
		entry[j] = d.audienceName(item, p)
		if entry[j] == Everyone && len(n.Content) > 1 {
			d.errorf(item, p, "%q changes nothing among names a viewer must all be in; leave it out", Everyone)
		}
	}
	return entry
}

// Whether the audience exists is checked by validate, which knows them all.
func (d *decoder) audienceName(n *yaml.Node, path string) string {
	if isNull(n) || n.Value == "" {
		d.errorf(n, path, "expected an audience's name, got %s", describe(n))
		return ""
	}
	return n.Value
}

func (AudienceList) jsonSchema() map[string]any {
	names := map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1}
	return map[string]any{
		"type":  "array",
		"items": map[string]any{"oneOf": []any{map[string]any{"type": "string"}, names}},
	}
}

// WidgetFields is a widget's choice of figures, in the order its tile shows them. A widget type's
// menu and defaults are the enum and default tags of its fields key.
type WidgetFields []string

// maxWidgetFields is how many figures fit a tile (docs/development/decisions/ui.md, "Figures never
// overlap").
const maxWidgetFields = 3

// An empty list is an error: leaving the key out gives the defaults. Whether each name is on the
// menu is checked by its enum tag.
func (f *WidgetFields) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	before := len(d.errs)
	d.decodeList(reflect.ValueOf(f).Elem(), n, path)
	if len(d.errs) > before {
		return
	}
	if len(*f) == 0 {
		d.errorf(n, path, "lists no field; leave the key out for the defaults")
		return
	}
	listed := map[string]bool{}
	for i, name := range *f {
		item, p := resolveAlias(n.Content[i]), fmt.Sprintf("%s[%d]", path, i)
		switch {
		case name == "": // an empty value, as `~` or ""
			d.errorf(item, p, "expected a field's name, got %s", describe(item))
		case listed[name]:
			d.errorf(item, p, "%q is listed twice", name)
		case i == maxWidgetFields:
			d.errorf(item, p, "at most %d fields fit a tile", maxWidgetFields)
		}
		listed[name] = true
	}
}

func (WidgetFields) jsonSchema() map[string]any {
	return map[string]any{
		"type":        "array",
		"items":       map[string]any{"type": "string"},
		"minItems":    1,
		"maxItems":    maxWidgetFields,
		"uniqueItems": true,
	}
}

// Widget is a tile's widget: its type, and that type's keys in its own struct. Exactly one is set.
type Widget struct {
	Type          string
	Immich        *ImmichWidget
	Proxmox       *ProxmoxWidget
	AdGuard       *AdGuardWidget
	Alertmanager  *AlertmanagerWidget
	PBS           *PBSWidget
	Backrest      *BackrestWidget
	Jellyfin      *JellyfinWidget
	Seerr         *SeerrWidget
	Sonarr        *SonarrWidget
	Radarr        *RadarrWidget
	Bazarr        *BazarrWidget
	Paperless     *PaperlessWidget
	Cleanuparr    *CleanuparrWidget
	QBittorrent   *QBittorrentWidget
	Aurral        *AurralWidget
	SparkyFitness *SparkyFitnessWidget
	Sure          *SureWidget
}

func (w *Widget) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if n.Kind != yaml.MappingNode {
		d.errorf(n, path, "expected a mapping with a type, got %s", describe(n))
		return
	}
	_, t := mappingEntry(n, "type")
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
	// Each case decodes into the type's pointer, which decode creates with the defaults applied.
	case "immich":
		d.decode(reflect.ValueOf(&w.Immich).Elem(), n, path)
	case "proxmox":
		d.decode(reflect.ValueOf(&w.Proxmox).Elem(), n, path)
	case "adguard":
		d.decode(reflect.ValueOf(&w.AdGuard).Elem(), n, path)
	case "alertmanager":
		d.decode(reflect.ValueOf(&w.Alertmanager).Elem(), n, path)
	case "pbs":
		d.decode(reflect.ValueOf(&w.PBS).Elem(), n, path)
	case "backrest":
		d.decode(reflect.ValueOf(&w.Backrest).Elem(), n, path)
	case "jellyfin":
		d.decode(reflect.ValueOf(&w.Jellyfin).Elem(), n, path)
	case "seerr":
		d.decode(reflect.ValueOf(&w.Seerr).Elem(), n, path)
	case "sonarr":
		d.decode(reflect.ValueOf(&w.Sonarr).Elem(), n, path)
	case "radarr":
		d.decode(reflect.ValueOf(&w.Radarr).Elem(), n, path)
	case "bazarr":
		d.decode(reflect.ValueOf(&w.Bazarr).Elem(), n, path)
	case "paperless":
		d.decode(reflect.ValueOf(&w.Paperless).Elem(), n, path)
	case "cleanuparr":
		d.decode(reflect.ValueOf(&w.Cleanuparr).Elem(), n, path)
	case "qbittorrent":
		d.decode(reflect.ValueOf(&w.QBittorrent).Elem(), n, path)
	case "aurral":
		d.decode(reflect.ValueOf(&w.Aurral).Elem(), n, path)
	case "sparkyfitness":
		d.decode(reflect.ValueOf(&w.SparkyFitness).Elem(), n, path)
	case "sure":
		d.decode(reflect.ValueOf(&w.Sure).Elem(), n, path)
	default:
		d.errorf(t, join(path, "type"), "unknown widget type %q%s; one of: %s",
			w.Type, didYouMean(w.Type, WidgetTypes), strings.Join(WidgetTypes, ", "))
	}
}

func (Widget) jsonSchema() map[string]any {
	branches := make([]any, len(widgetConfigs))
	for i, w := range widgetConfigs {
		branches[i] = schemaFor(reflect.TypeOf(w.config)) // told apart by the enum of its type key
	}
	return map[string]any{"oneOf": branches}
}
