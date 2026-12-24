package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
)

// published says where an app publishes its OpenAPI spec.
type published struct {
	repo, file string // on GitHub, read at the tag of the latest release
	address    string // elsewhere: always the spec of the latest release
}

// specs has every widget type whose app publishes a spec.
var specs = map[string]published{
	"adguard":      {repo: "AdguardTeam/AdGuardHome", file: "openapi/openapi.yaml"},
	"alertmanager": {repo: "prometheus/alertmanager", file: "api/v2/openapi.yaml"},
	"immich":       {repo: "immich-app/immich", file: "open-api/immich-openapi-specs.json"},
	"jellyfin":     {address: "https://api.jellyfin.org/openapi/jellyfin-openapi-stable.json"},
	"radarr":       {repo: "Radarr/Radarr", file: "src/Radarr.Api.V3/openapi.json"},
	"seerr":        {repo: "seerr-team/seerr", file: "seerr-api.yml"},
	"sonarr":       {repo: "Sonarr/Sonarr", file: "src/Sonarr.Api.V3/openapi.json"},
	"sure":         {repo: "we-promise/sure", file: "docs/api/openapi.yaml"},
}

// noSpec has the other types: their apps publish no OpenAPI file, though some serve one while they
// run (Bazarr, Paperless-ngx, SparkyFitness).
var noSpec = []string{"aurral", "backrest", "bazarr", "cleanuparr", "paperless", "pbs", "proxmox", "qbittorrent", "sparkyfitness"}

// TestPublishedAPIs is `make check-apis`: it asks the apps' sites, so it runs only on request.
func TestPublishedAPIs(t *testing.T) {
	if os.Getenv("PORCH_CHECK_APIS") == "" {
		t.Skip("asks the apps' sites: run make check-apis")
	}
	reads := exampleReads(t)
	for widget, app := range specs {
		t.Run(widget, func(t *testing.T) {
			t.Parallel()
			version, spec, err := app.latest(http.DefaultTransport)
			if err != nil {
				t.Fatalf("not checked, the spec could not be read: %v", err)
			}
			changes := spec.changes(reads[widget])
			for _, change := range changes {
				t.Errorf("the API changed in %s %s: %s", widget, version, change)
			}
			if len(changes) == 0 {
				t.Logf("%s %s has everything the widget reads", widget, version)
			}
		})
	}
}

// latest reads the spec of the app's latest release.
func (p published) latest(transport http.RoundTripper) (version string, spec openAPI, err error) {
	address := p.address
	if p.repo != "" {
		if version, err = latestTag(transport, p.repo); err != nil {
			return "", openAPI{}, err
		}
		address = "https://raw.githubusercontent.com/" + p.repo + "/" + url.PathEscape(version) + "/" + p.file
	}
	res, err := get(transport, address)
	if err != nil {
		return "", openAPI{}, err
	}
	if res.status != http.StatusOK {
		return "", openAPI{}, fmt.Errorf("GET %s: %d %s", address, res.status, http.StatusText(res.status))
	}
	if spec, err = parseOpenAPI(res.body); err != nil {
		return "", openAPI{}, fmt.Errorf("GET %s: %w", address, err)
	}
	if p.repo == "" {
		if stated := spec.at(spec.root, "info", "version"); stated != nil {
			version = stated.Value
		}
	}
	return version, spec, nil
}

// latestTag reads where GitHub's page of the latest release redirects: its API would answer the
// same, but limits requests by address, which a CI runner shares.
func latestTag(transport http.RoundTripper, repo string) (string, error) {
	address := "https://github.com/" + repo + "/releases/latest"
	res, err := get(transport, address)
	if err != nil {
		return "", err
	}
	to, err := url.Parse(res.location)
	if err != nil || !strings.HasSuffix(path.Dir(to.Path), "/releases/tag") {
		return "", fmt.Errorf("GET %s: %d, with no redirect to a release", address, res.status)
	}
	return path.Base(to.Path), nil
}

type response struct {
	status   int
	location string
	body     []byte
}

const (
	getTimeout  = 20 * time.Second
	getAttempts = 3
	maxSpec     = 8 << 20 // 8 MiB, several times the largest
)

// get follows no redirect. It tries again, after a pause, when the site does not answer or says it
// can't now.
func get(transport http.RoundTripper, address string) (response, error) {
	client := &http.Client{Transport: transport, Timeout: getTimeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	var res response
	var err error
	for attempt := range getAttempts {
		time.Sleep(time.Duration(attempt) * 5 * time.Second)
		res, err = getOnce(client, address)
		if err == nil && res.status != http.StatusTooManyRequests && res.status < 500 {
			break
		}
	}
	return res, err
}

func getOnce(client *http.Client, address string) (response, error) {
	res, err := client.Get(address)
	if err != nil {
		return response{}, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxSpec+1))
	if err != nil {
		return response{}, fmt.Errorf("GET %s: %w", address, err)
	}
	if len(body) > maxSpec {
		return response{}, fmt.Errorf("GET %s: the answer is over %d MiB", address, maxSpec>>20)
	}
	return response{res.StatusCode, res.Header.Get("Location"), body}, nil
}

func TestEveryWidgetsAPIIsCheckedOrKnownToHaveNoSpec(t *testing.T) {
	reads := exampleReads(t)
	for _, widget := range config.WidgetTypes {
		_, checked := specs[widget]
		if checked == slices.Contains(noSpec, widget) {
			t.Errorf("%s belongs in either specs or noSpec", widget)
		}
		if checked && len(reads[widget]) == 0 {
			t.Errorf("no tile of examples/porch.yaml has figures of %s, so its API is not checked", widget)
		}
	}
}

// transportFunc answers requests in a test.
type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func answer(status int, location, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Location": {location}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestLatestReadsTheSpecAtTheLatestReleasesTag(t *testing.T) {
	version, spec, err := published{repo: "org/app", file: "api/spec.yaml"}.latest(transportFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case "https://github.com/org/app/releases/latest":
			return answer(302, "https://github.com/org/app/releases/tag/v1.2", ""), nil
		case "https://raw.githubusercontent.com/org/app/v1.2/api/spec.yaml":
			return answer(200, "", "paths: {/a: {}}"), nil
		}
		return answer(404, "", ""), nil
	}))
	if err != nil || version != "v1.2" || spec.pathItem("/a") == nil {
		t.Errorf("version %q, error %v", version, err)
	}
}

func TestGetTriesAgainOnlyWhenTheSiteCannotAnswer(t *testing.T) {
	for _, tc := range []struct {
		name     string
		first    func() (*http.Response, error) // the first answer; the next is 200
		requests int
		status   int
	}{
		{"no answer", func() (*http.Response, error) { return nil, errors.New("connection refused") }, 2, 200},
		{"a failing site", func() (*http.Response, error) { return answer(503, "", ""), nil }, 2, 200},
		{"too many requests", func() (*http.Response, error) { return answer(429, "", ""), nil }, 2, 200},
		{"a missing file", func() (*http.Response, error) { return answer(404, "", ""), nil }, 1, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { // the pauses take no time
				requests := 0
				res, err := get(transportFunc(func(*http.Request) (*http.Response, error) {
					requests++
					if requests == 1 {
						return tc.first()
					}
					return answer(200, "", "{}"), nil
				}), "https://example.com/spec.json")
				if err != nil || res.status != tc.status || requests != tc.requests {
					t.Errorf("status %d after %d requests (%v), want %d after %d", res.status, requests, err, tc.status, tc.requests)
				}
			})
		})
	}
}

func TestGetRefusesAnAnswerOverTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, err := get(transportFunc(func(*http.Request) (*http.Response, error) {
			return answer(200, "", strings.Repeat(" ", maxSpec+1)), nil
		}), "https://example.com/spec.json")
		if err == nil || !strings.Contains(err.Error(), "over 8 MiB") {
			t.Errorf("error %v", err)
		}
	})
}
