package server

import (
	"bytes"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// tlsConfig is widgetConfig with TLS options added to the widget.
func tlsConfig(url, options string) string {
	return strings.Replace(widgetConfig(url, false), "api_key: { env: IMMICH_KEY }", "api_key: { env: IMMICH_KEY }"+options, 1)
}

func TestWidgetTLS(t *testing.T) {
	var hits atomic.Int32
	app := httptest.NewTLSServer(immichHandler(&hits, false)) // a certificate no one trusts
	t.Cleanup(app.Close)
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: app.Certificate().Raw})
	files := map[string][]byte{"/run/ca.pem": caPEM, "/run/key.pem": []byte("not a certificate")}
	env := map[string]string{"IMMICH_KEY": immichKey}

	for _, tc := range []struct {
		name, options string
		state         string // "" when the widget is left out
		logged        string
	}{
		{"no option: the self-signed app is refused", "", "unavailable", "x509"},
		{"its CA trusted: the figures", "\n              ca: { file: /run/ca.pem }", "ok", ""},
		{"verification off: the figures, and a warning", "\n              skip_tls_verify: true", "ok", "TLS verification is off"},
		{"a CA file that is not one: left out", "\n              ca: { file: /run/key.pem }", "", "widget left out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			srv, w := widgetServer(t, tlsConfig(app.URL, tc.options), env, files, &logs)
			askAs(t, srv, "/", "alice", "admins")
			w.store.Settle()
			page := askAs(t, srv, "/", "alice", "admins")
			switch {
			case tc.state == "" && strings.Contains(page, "data-widget-key"):
				t.Error("want the tile shown as a plain tile")
			case tc.state != "" && !strings.Contains(page, `data-widget-state="`+tc.state+`"`):
				t.Errorf("want the widget %s", tc.state)
			}
			if tc.logged != "" && strings.Count(logs.String(), tc.logged) != 1 {
				t.Errorf("want %q logged once:\n%s", tc.logged, logs.String())
			}
		})
	}
}

func TestWidgetKeyDependsOnTLSOptions(t *testing.T) {
	tile := func(skip bool, ca *config.Secret) config.Tile {
		return config.Tile{Name: "Photos", Widget: &config.Widget{Type: "immich", Immich: &config.ImmichWidget{
			Type: "immich", URL: "https://immich", APIKey: config.Secret{Env: "K"}, SkipTLSVerify: skip, CA: ca}}}
	}
	plain, skip, ca := widgetKey("H", "M", tile(false, nil)), widgetKey("H", "M", tile(true, nil)), widgetKey("H", "M", tile(false, &config.Secret{File: "/ca.pem"}))
	if plain == skip || plain == ca || skip == ca {
		t.Errorf("keys %q %q %q: want a different key per TLS option", plain, skip, ca)
	}
}

func TestWidgetWithTLSOptionsNeverFollowsARedirect(t *testing.T) {
	var leaked atomic.Bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "" {
			leaked.Store(true)
		}
	}))
	t.Cleanup(elsewhere.Close)
	app := httptest.NewTLSServer(http.RedirectHandler(elsewhere.URL+"/login", http.StatusFound))
	t.Cleanup(app.Close)

	srv, w := widgetServer(t, tlsConfig(app.URL, "\n              skip_tls_verify: true"), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	askAs(t, srv, "/", "alice", "admins")
	w.store.Settle()
	if leaked.Load() {
		t.Error("the API key reached the host the redirect pointed to")
	}
}
