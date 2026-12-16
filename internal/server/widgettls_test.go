package server

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
			askWidgets(t, srv)
			w.store.Settle()
			answer := askWidgets(t, srv)
			switch {
			case tc.state == "" && (len(answer) != 0 || strings.Contains(askAs(t, srv, "/", "alice", "admins"), "data-widget-key")):
				t.Error("want the tile shown as a plain tile")
			case tc.state != "" && onlyWidget(t, answer).State != tc.state:
				t.Errorf("%+v, want the widget %s", answer, tc.state)
			}
			if tc.logged != "" && strings.Count(logs.String(), tc.logged) != 1 {
				t.Errorf("want %q logged once:\n%s", tc.logged, logs.String())
			}
		})
	}
}

// A certificate like Proxmox Backup Server's own (self-signed, not a CA, naming the host but not
// the address clients use) works as the widget's ca when the url uses a name it holds; by an
// address it does not name, or without ca, the app is refused. httptest's own certificate is a CA,
// so it does not show this.
func TestWidgetTrustsASelfSignedLeafAsItsCA(t *testing.T) {
	cert, certPEM := selfSignedLeaf(t, "localhost")
	var hits atomic.Int32
	app := httptest.NewUnstartedServer(immichHandler(&hits, false))
	app.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	app.StartTLS()
	t.Cleanup(app.Close)
	port := app.Listener.Addr().(*net.TCPAddr).Port
	files := map[string][]byte{"/run/proxy.pem": certPEM}
	const trusted = "\n              ca: { file: /run/proxy.pem }"
	env := map[string]string{"IMMICH_KEY": immichKey}

	for _, tc := range []struct {
		name, host, options, state, logged string
	}{
		{"by a name it holds: the figures", "localhost", trusted, "ok", ""},
		{"by an address it does not name: refused", "127.0.0.1", trusted, "unavailable", "x509"},
		{"not given as ca: refused", "localhost", "", "unavailable", "x509"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			url := fmt.Sprintf("https://%s:%d", tc.host, port)
			srv, w := widgetServer(t, tlsConfig(url, tc.options), env, files, &logs)
			askWidgets(t, srv)
			w.store.Settle()
			if got := onlyWidget(t, askWidgets(t, srv)); got.State != tc.state {
				t.Errorf("%+v, want the widget %s", got, tc.state)
			}
			if tc.logged != "" && !strings.Contains(logs.String(), tc.logged) {
				t.Errorf("want %q logged:\n%s", tc.logged, logs.String())
			}
		})
	}
}

// selfSignedLeaf makes a certificate for host that signs itself and may sign nothing else, as
// PBS's /etc/proxmox-backup/proxy.pem, and returns it with its PEM.
func selfSignedLeaf(t *testing.T, host string) (tls.Certificate, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{Organization: []string{"Proxmox Backup Server"}, CommonName: host},
		DNSNames:              []string{host},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestWidgetKeyDependsOnTLSOptions(t *testing.T) {
	tile := func(skip bool, ca *config.Secret) config.Tile {
		return config.Tile{Name: "Photos", Widget: &config.Widget{Type: "immich", Immich: &config.ImmichWidget{
			Type: "immich", URL: "https://immich", APIKey: config.Secret{Env: "K"}, SkipTLSVerify: skip, CA: ca}}}
	}
	plain, skip, ca := widgetKey(noPersons, "H", "M", tile(false, nil)), widgetKey(noPersons, "H", "M", tile(true, nil)), widgetKey(noPersons, "H", "M", tile(false, &config.Secret{File: "/ca.pem"}))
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
	askWidgets(t, srv)
	w.store.Settle()
	if leaked.Load() {
		t.Error("the API key reached the host the redirect pointed to")
	}
}
