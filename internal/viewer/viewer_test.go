package viewer

import (
	"errors"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

const forwardConfig = `version: 1
auth:
  mode: forward
  preset: authentik
  trusted_proxies: [172.18.0.0/16, "::1"]
audiences:
  media:
    groups: [media, admins]
  admin:
    groups: [admins]
`

const noAuthConfig = `version: 1
auth:
  anonymous_audiences: [kiosk]
audiences:
  kiosk:
    groups: [x]
`

func mustConfig(t *testing.T, src string) *config.Config {
	t.Helper()
	c, err := config.Parse("test.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAudiences(t *testing.T) {
	fwd, none := mustConfig(t, forwardConfig), mustConfig(t, noAuthConfig)
	cases := []struct {
		name    string
		cfg     *config.Config
		remote  string
		headers map[string]string
		want    []string
		wantErr error
	}{
		{"no auth: anonymous, with the granted audiences", none, "10.0.0.1:5000",
			map[string]string{"X-authentik-username": "alice"}, []string{"everyone", "kiosk"}, nil},
		{"trusted proxy: audiences from the groups, sorted", fwd, "172.18.0.5:5000",
			map[string]string{"X-authentik-username": "alice", "X-authentik-groups": "admins|family"}, []string{"everyone", "admin", "media"}, nil},
		{"groups trimmed, empty ones dropped", fwd, "172.18.0.5:5000",
			map[string]string{"X-authentik-username": " bob ", "X-authentik-groups": " media || "}, []string{"everyone", "media"}, nil},
		{"user without groups", fwd, "172.18.0.5:5000",
			map[string]string{"X-authentik-username": "carol"}, []string{"everyone"}, nil},
		{"forged headers from an untrusted address: refused", fwd, "10.0.0.9:5000",
			map[string]string{"X-authentik-username": "mallory", "X-authentik-groups": "admins"}, nil, ErrUntrustedSource},
		{"trusted proxy without a user: refused", fwd, "172.18.0.5:5000",
			map[string]string{"X-authentik-groups": "admins"}, nil, ErrNoUser},
		{"IPv6 proxy", fwd, "[::1]:5000",
			map[string]string{"X-authentik-username": "alice", "X-authentik-groups": "admins"}, []string{"everyone", "admin", "media"}, nil},
		{"IPv4-mapped IPv6 address of a trusted proxy", fwd, "[::ffff:172.18.0.5]:5000",
			map[string]string{"X-authentik-username": "alice", "X-authentik-groups": "media"}, []string{"everyone", "media"}, nil},
		{"unparsable remote address: untrusted", fwd, "garbage",
			map[string]string{"X-authentik-username": "alice", "X-authentik-groups": "admins"}, nil, ErrUntrustedSource},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.remote
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			got, err := Audiences(r, tc.cfg)
			if !reflect.DeepEqual(got, tc.want) || !errors.Is(err, tc.wantErr) {
				t.Errorf("got %v, %v; want %v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

func TestUser(t *testing.T) {
	fwd, none := mustConfig(t, forwardConfig), mustConfig(t, noAuthConfig)
	for _, tc := range []struct {
		name string
		cfg  *config.Config
		user string
		want string
	}{
		{"forward: the proxy's user, trimmed", fwd, " alice ", "alice"},
		{"no auth: anonymous, whatever the headers say", none, "alice", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.Header.Set("X-authentik-username", tc.user)
			if got := User(r, tc.cfg); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
