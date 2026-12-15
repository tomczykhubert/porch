package viewer

import (
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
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

// usersConfig has audiences of users beside one of groups.
const usersConfig = `version: 1
auth:
  mode: forward
  preset: authentik
  trusted_proxies: [172.18.0.0/16]
audiences:
  admin:
    groups: [admins]
  alice:
    users: [alice]
  parents:
    users: [alice, bob]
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
	fwd, none, users := mustConfig(t, forwardConfig), mustConfig(t, noAuthConfig), mustConfig(t, usersConfig)
	comma := mustConfig(t, strings.Replace(forwardConfig, "preset: authentik", "preset: authelia", 1))
	cases := []struct {
		name    string
		cfg     *config.Config
		remote  string
		headers map[string][]string // a header with several values is sent as several lines
		want    []string
		wantErr error
	}{
		{"no auth: anonymous, with the granted audiences", none, "10.0.0.1:5000",
			map[string][]string{"X-authentik-username": {"alice"}}, []string{"everyone", "kiosk"}, nil},
		{"trusted proxy: audiences from the groups, sorted", fwd, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"alice"}, "X-authentik-groups": {"admins|family"}}, []string{"everyone", "admin", "media"}, nil},
		{"groups trimmed, empty ones dropped", fwd, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {" bob "}, "X-authentik-groups": {" media || "}}, []string{"everyone", "media"}, nil},
		{"audiences of users from the user name, beside those of groups, sorted", users, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"alice"}, "X-authentik-groups": {"admins"}}, []string{"everyone", "admin", "alice", "parents"}, nil},
		{"a user name matches with its case: Alice is not alice", users, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"Alice"}}, []string{"everyone"}, nil},
		{"a user name matches without the spaces around the header's value", users, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {" alice "}}, []string{"everyone", "alice", "parents"}, nil},
		{"a user name matches without the tabs around the header's value", users, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"\talice\t"}}, []string{"everyone", "alice", "parents"}, nil},
		{"a user name keeps any other space around it: alice and a no-break space is not alice", users, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"alice\u00a0"}}, []string{"everyone"}, nil},
		{"a user name keeps an ideographic space before it", users, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"\u3000alice"}}, []string{"everyone"}, nil},
		{"a group keeps any space other than a space or tab: admins and a no-break space is not admins", fwd, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"alice"}, "X-authentik-groups": {"admins\u00a0| media\t"}}, []string{"everyone", "media"}, nil},
		{"a user name is matched whole, not as a part", users, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"alice2"}}, []string{"everyone"}, nil},
		{"a group named like a user does not make the viewer that user", users, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"carol"}, "X-authentik-groups": {"alice|bob"}}, []string{"everyone"}, nil},
		{"a forged user of an audience of users from an untrusted address: refused", users, "10.0.0.9:5000",
			map[string][]string{"X-authentik-username": {"alice"}}, nil, ErrUntrustedSource},
		{"two user lines, one of them a user of an audience: refused", users, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"bob", "alice"}}, nil, ErrSeveralUsers},
		{"one group per line, as Traefik passes repeated lines on", fwd, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"alice"}, "X-authentik-groups": {"family", "admins"}}, []string{"everyone", "admin", "media"}, nil},
		{"several lines, each holding several groups", fwd, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"alice"}, "X-authentik-groups": {"family|users", "kids|media"}}, []string{"everyone", "media"}, nil},
		{"comma separator: one group per line", comma, "172.18.0.5:5000",
			map[string][]string{"Remote-User": {"alice"}, "Remote-Groups": {"family", "admins"}}, []string{"everyone", "admin", "media"}, nil},
		{"comma separator: several lines, each holding several groups", comma, "172.18.0.5:5000",
			map[string][]string{"Remote-User": {"alice"}, "Remote-Groups": {"family, users", "kids,media"}}, []string{"everyone", "media"}, nil},
		{"empty and blank groups lines dropped", fwd, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"alice"}, "X-authentik-groups": {" ", "", " media | "}}, []string{"everyone", "media"}, nil},
		{"user without groups", fwd, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"carol"}}, []string{"everyone"}, nil},
		{"forged headers from an untrusted address: refused", fwd, "10.0.0.9:5000",
			map[string][]string{"X-authentik-username": {"mallory"}, "X-authentik-groups": {"admins"}}, nil, ErrUntrustedSource},
		{"trusted proxy without a user: refused", fwd, "172.18.0.5:5000",
			map[string][]string{"X-authentik-groups": {"admins"}}, nil, ErrNoUser},
		{"two user lines: refused, not one of them picked", fwd, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"alice", "mallory"}, "X-authentik-groups": {"admins"}}, nil, ErrSeveralUsers},
		{"a second, empty user line: refused", fwd, "172.18.0.5:5000",
			map[string][]string{"X-authentik-username": {"alice", ""}}, nil, ErrSeveralUsers},
		{"IPv6 proxy", fwd, "[::1]:5000",
			map[string][]string{"X-authentik-username": {"alice"}, "X-authentik-groups": {"admins"}}, []string{"everyone", "admin", "media"}, nil},
		{"IPv4-mapped IPv6 address of a trusted proxy", fwd, "[::ffff:172.18.0.5]:5000",
			map[string][]string{"X-authentik-username": {"alice"}, "X-authentik-groups": {"media"}}, []string{"everyone", "media"}, nil},
		{"unparsable remote address: untrusted", fwd, "garbage",
			map[string][]string{"X-authentik-username": {"alice"}, "X-authentik-groups": {"admins"}}, nil, ErrUntrustedSource},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.remote
			for k, values := range tc.headers {
				for _, v := range values {
					r.Header.Add(k, v)
				}
			}
			got, err := Audiences(r, tc.cfg)
			if !reflect.DeepEqual(got, tc.want) || !errors.Is(err, tc.wantErr) {
				t.Errorf("got %v, %v; want %v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

// An audience of users is one more name among a viewer's audiences, so an entry of several names
// can ask for one person in a group: [[alice, admin]] is alice, and only while she is an admin (#202).
func TestAudienceOfUsersInAnEntryOfSeveralNames(t *testing.T) {
	cfg := mustConfig(t, usersConfig)
	entry := config.AudienceList{{"alice", "admin"}}
	for _, tc := range []struct {
		user, groups string
		want         bool
	}{
		{"alice", "admins", true},
		{"alice", "family", false},
		{"bob", "admins", false},
	} {
		t.Run(tc.user+" in "+tc.groups, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = "172.18.0.5:5000"
			r.Header.Set("X-authentik-username", tc.user)
			r.Header.Set("X-authentik-groups", tc.groups)
			audiences, err := Audiences(r, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if got := entry.Admits(audiences); got != tc.want {
				t.Errorf("%v admitted: %v, want %v", audiences, got, tc.want)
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
		{"forward: the proxy's user, trimmed", fwd, " alice\t", "alice"},
		{"forward: a space other than a space or tab stays, so the session is another user's", fwd, "alice\u00a0", "alice\u00a0"},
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
