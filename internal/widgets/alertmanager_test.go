package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// Grafana's answers to a request it refuses, as recorded: without a token (with basic auth too,
// which Grafana behind SSO does not take), and with a wrong token.
const (
	grafanaUnauthorized = `{"extra":null,"message":"Unauthorized","messageId":"auth.unauthorized","statusCode":401,"traceID":""}`
	grafanaInvalidKey   = `{"extra":null,"message":"Invalid API key","messageId":"api-key.invalid","statusCode":401,"traceID":""}`
)

// alertmanagerRequest is what the fake app was asked.
type alertmanagerRequest struct {
	path   string
	query  map[string][]string
	header http.Header
}

// fakeAlertmanager answers every request with status and body, and records what it was asked.
func fakeAlertmanager(t *testing.T, status int, body string) (*httptest.Server, func() []alertmanagerRequest) {
	t.Helper()
	var mu sync.Mutex
	var asked []alertmanagerRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, alertmanagerRequest{r.URL.Path, r.URL.Query(), r.Header.Clone()})
		mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []alertmanagerRequest {
		mu.Lock()
		defer mu.Unlock()
		return asked
	}
}

// onlyRequest returns the one request the fake app was asked, and fails the test if there were more
// or none.
func onlyRequest(t *testing.T, asked []alertmanagerRequest) alertmanagerRequest {
	t.Helper()
	if len(asked) != 1 {
		t.Fatalf("the app was asked %d times, want once: %+v", len(asked), asked)
	}
	return asked[0]
}

func alertmanagerAt(t *testing.T, url string, filter []string, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "alertmanager", Alertmanager: &config.AlertmanagerWidget{
		Type: "alertmanager", URL: config.URL(url), Filter: filter, Fields: fields}})
	if !ok {
		t.Fatal("alertmanager is not a known widget")
	}
	return w
}

func TestAlertmanagerFetch(t *testing.T) {
	recording := func(name string) string { return readFile(t, "testdata/alertmanager/"+name) }
	active := func(value float64) Field {
		return Field{Label: "widget.alertmanager.active", Value: value, Unit: Count, Warn: value > 0, WarnWords: needsAttention}
	}
	silenced := func(value float64) Field {
		return Field{Label: "widget.alertmanager.silenced", Value: value, Unit: Count}
	}
	inhibited := func(value float64) Field {
		return Field{Label: "widget.alertmanager.inhibited", Value: value, Unit: Count}
	}
	for _, tc := range []struct {
		name   string
		answer string
		fields []string
		want   []Field
	}{
		{"the defaults, as recorded: every alert active", recording("alerts.json"), []string{"active", "silenced"},
			[]Field{active(5), silenced(0)}},
		{"through Grafana, which drops mutedBy: the same", recording("alerts-grafana.json"), []string{"active", "silenced"},
			[]Field{active(5), silenced(0)}},
		{"the answer to a filter", recording("alerts-filtered.json"), []string{"active", "silenced", "inhibited"},
			[]Field{active(3), silenced(0), inhibited(0)}},
		{"unprocessed alerts are active, an alert both silenced and inhibited counts in both", recording("alerts-suppressed.json"),
			[]string{"active", "silenced", "inhibited"}, []Field{active(2), silenced(2), inhibited(2)}},
		{"in another order", recording("alerts-suppressed.json"), []string{"inhibited", "active"},
			[]Field{inhibited(2), active(2)}},
		{"no alerts: 0, not amber", `[]`, []string{"active", "silenced", "inhibited"},
			[]Field{active(0), silenced(0), inhibited(0)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := fakeAlertmanager(t, http.StatusOK, tc.answer)
			got, err := alertmanagerAt(t, srv.URL, nil, tc.fields...).Fetch(context.Background(), testClient(), nil)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

// Each matcher of the filter goes out as its own filter parameter, as written and in order, and
// nothing else does: every figure is counted from one answer, so the API's flags are never sent.
func TestAlertmanagerSendsTheFilterUnchanged(t *testing.T) {
	for _, tc := range []struct {
		name   string
		filter []string
		want   map[string][]string
	}{
		{"no filter: no query at all", nil, map[string][]string{}},
		{"matchers, in order", []string{`severity!="none"`, `alertname=~"Disk.*|Ssd.*"`},
			map[string][]string{"filter": {`severity!="none"`, `alertname=~"Disk.*|Ssd.*"`}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, asked := fakeAlertmanager(t, http.StatusOK, `[]`)
			secrets := map[string]string{"token": requestSecret}
			if _, err := alertmanagerAt(t, srv.URL, tc.filter, "active").Fetch(context.Background(), testClient(), secrets); err != nil {
				t.Fatal(err)
			}
			if r := onlyRequest(t, asked()); !reflect.DeepEqual(r.query, tc.want) {
				t.Errorf("asked with the query %q, want %q", r.query, tc.want)
			}
		})
	}
}

// Only the alerts are asked for, at the url's path: never /api/v2/status, which holds the whole
// configuration, receivers' webhook addresses and tokens included.
func TestAlertmanagerAsksOnlyForTheAlerts(t *testing.T) {
	for _, tc := range []struct{ name, base, want string }{
		{"Alertmanager", "", "/api/v2/alerts"},
		{"through Grafana's proxy for a data source", "/api/alertmanager/am", "/api/alertmanager/am/api/v2/alerts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, asked := fakeAlertmanager(t, http.StatusOK, `[]`)
			if _, err := alertmanagerAt(t, srv.URL+tc.base, nil, "active", "silenced", "inhibited").Fetch(context.Background(), testClient(), nil); err != nil {
				t.Fatal(err)
			}
			if r := onlyRequest(t, asked()); r.path != tc.want {
				t.Errorf("asked for %q, want %q", r.path, tc.want)
			}
		})
	}
}

// The credentials the config has go in the Authorization header, and nothing goes without them.
func TestAlertmanagerCredentials(t *testing.T) {
	for _, tc := range []struct {
		name    string
		secrets map[string]string
		want    string
	}{
		{"none", nil, ""},
		{"a Grafana token, as a bearer token", map[string]string{"token": requestSecret}, "Bearer " + requestSecret},
		{"Alertmanager's own login, as basic auth", map[string]string{"username": "porch", "password": requestSecret},
			basicAuth("porch", requestSecret).Get("Authorization")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, asked := fakeAlertmanager(t, http.StatusOK, `[]`)
			if _, err := alertmanagerAt(t, srv.URL, []string{`severity!="none"`}, "active").Fetch(context.Background(), testClient(), tc.secrets); err != nil {
				t.Fatal(err)
			}
			r := onlyRequest(t, asked())
			if got := r.header.Get("Authorization"); got != tc.want {
				t.Errorf("Authorization %q, want %q", got, tc.want)
			}
			if !reflect.DeepEqual(r.query, map[string][]string{"filter": {`severity!="none"`}}) {
				t.Errorf("the query is %q, want the filter alone", r.query)
			}
		})
	}
}

// Every way the answer can fail fails the widget, with an error that names the request and never
// the token, the answer's body or the address.
func TestAlertmanagerFetchErrors(t *testing.T) {
	marker := `"` + bodyMarker + `"`
	for _, tc := range []struct {
		name      string
		status    int
		answer    string
		secrets   map[string]string
		wantError string
	}{
		{"Grafana without a token", 401, grafanaUnauthorized, nil, "alertmanager: GET /api/v2/alerts: 401 Unauthorized"},
		{"Grafana with a wrong token", 401, grafanaInvalidKey, map[string]string{"token": requestSecret}, "alertmanager: GET /api/v2/alerts: 401 Unauthorized"},
		{"a filter Alertmanager refuses", 400, `"bad matcher format: ` + bodyMarker + `"`, nil, "alertmanager: GET /api/v2/alerts: 400 Bad Request"},
		{"an HTML 200, as a login page", 200, "<html>" + bodyMarker + "</html>", nil, "alertmanager: GET /api/v2/alerts: invalid character"},
		{"an object, not a list", 200, `{"data":[` + marker + `]}`, nil, "alertmanager: GET /api/v2/alerts: json: cannot unmarshal object"},
		{"null", 200, `null`, nil, "alertmanager: GET /api/v2/alerts: the answer is null, not a list"},
		{"an alert without its status", 200, `[{"labels":{"alertname":` + marker + `}}]`, nil, "alertmanager: GET /api/v2/alerts: an alert lacks its status"},
		{"an alert whose state is null", 200, `[{"status":{"state":null,"silencedBy":[],"inhibitedBy":[]}}]`, nil, "alertmanager: GET /api/v2/alerts: an alert lacks its status"},
		{"an alert without silencedBy", 200, `[{"status":{"state":"active","inhibitedBy":[]}}]`, nil, "alertmanager: GET /api/v2/alerts: an alert lacks its status"},
		{"an alert without inhibitedBy", 200, `[{"status":{"state":"active","silencedBy":[]}}]`, nil, "alertmanager: GET /api/v2/alerts: an alert lacks its status"},
		{"an alert in a state of another kind", 200, `[{"status":{"state":` + marker + `,"silencedBy":[],"inhibitedBy":[]}}]`, nil,
			"alertmanager: GET /api/v2/alerts: an alert's state is none of active, unprocessed, suppressed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := fakeAlertmanager(t, tc.status, tc.answer)
			got, err := alertmanagerAt(t, srv.URL, []string{`job="` + bodyMarker + `"`}, "active", "silenced").Fetch(context.Background(), testClient(), tc.secrets)
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantError) {
				t.Fatalf("got %+v, %v; want an error starting %q", got, err, tc.wantError)
			}
			checkErrorLeaksNothing(t, err)
		})
	}
}

func TestAlertmanagerPlaceholderHasTheChosenLabelsWithoutValues(t *testing.T) {
	want := []Field{{Label: "widget.alertmanager.silenced", Unit: Count}, {Label: "widget.alertmanager.active", Unit: Count}}
	if got := alertmanagerAt(t, "http://alertmanager", nil, "silenced", "active").Placeholder(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
