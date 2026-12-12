package viewer

import (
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
	}{
		{"no auth: anonymous, with the granted audiences", none, "10.0.0.1:5000",
			map[string]string{"X-authentik-username": "alice"}, []string{"everyone", "kiosk"}},
		{"trusted proxy: audiences from the groups, sorted", fwd, "172.18.0.5:5000",
			map[string]string{"X-authentik-username": "alice", "X-authentik-groups": "admins|family"}, []string{"everyone", "admin", "media"}},
		{"groups trimmed, empty ones dropped", fwd, "172.18.0.5:5000",
			map[string]string{"X-authentik-username": " bob ", "X-authentik-groups": " media || "}, []string{"everyone", "media"}},
		{"user without groups", fwd, "172.18.0.5:5000",
			map[string]string{"X-authentik-username": "carol"}, []string{"everyone"}},
		{"forged headers from an untrusted address are ignored", fwd, "10.0.0.9:5000",
			map[string]string{"X-authentik-username": "mallory", "X-authentik-groups": "admins"}, []string{"everyone"}},
		{"trusted proxy without a user: anonymous", fwd, "172.18.0.5:5000",
			map[string]string{"X-authentik-groups": "admins"}, []string{"everyone"}},
		{"IPv6 proxy", fwd, "[::1]:5000",
			map[string]string{"X-authentik-username": "alice", "X-authentik-groups": "admins"}, []string{"everyone", "admin", "media"}},
		{"IPv4-mapped IPv6 address of a trusted proxy", fwd, "[::ffff:172.18.0.5]:5000",
			map[string]string{"X-authentik-username": "alice", "X-authentik-groups": "media"}, []string{"everyone", "media"}},
		{"unparsable remote address: untrusted", fwd, "garbage",
			map[string]string{"X-authentik-username": "alice", "X-authentik-groups": "admins"}, []string{"everyone"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.remote
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			if got := Audiences(r, tc.cfg); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
