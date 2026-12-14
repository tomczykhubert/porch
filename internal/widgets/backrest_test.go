package widgets

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
)

// backrestRequest is what the fake Backrest was asked.
type backrestRequest struct {
	method, path, body string
	header             http.Header
}

// fakeBackrest answers every request with status and body, and records what it was asked.
func fakeBackrest(t *testing.T, status int, body string) (*httptest.Server, func() []backrestRequest) {
	t.Helper()
	var mu sync.Mutex
	var asked []backrestRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent, _ := io.ReadAll(r.Body)
		mu.Lock()
		asked = append(asked, backrestRequest{r.Method, r.URL.Path, string(sent), r.Header.Clone()})
		mu.Unlock()
		w.WriteHeader(status) // as Backrest's 401: plain text
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []backrestRequest {
		mu.Lock()
		defer mu.Unlock()
		return asked
	}
}

func backrestAt(t *testing.T, url string, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "backrest", Backrest: &config.BackrestWidget{
		Type: "backrest", URL: config.URL(url), Fields: fields}})
	if !ok {
		t.Fatal("backrest is not a known widget")
	}
	return w
}

// backrestRun is one of a plan's recent backups: when it began, and how it ended.
type backrestRun struct {
	at     time.Time
	status string
}

// backrestDay is a plan's summary as Backrest 1.14 and later write it, with today marked overdue
// or not, and its recent backups in the order given.
func backrestDay(overdue bool, runs ...backrestRun) string {
	today := `{"timestampMs":"1797116400000"}`
	if overdue {
		today = `{"timestampMs":"1797116400000","overdue":true}`
	}
	return `{"id":"p",` + backrestRecent(runs) + `"historyLast30days":[{"timestampMs":"1797030000000"},` + today + `]}`
}

// backrestRecent is the recent backups of a summary, as Backrest writes them: parallel lists.
func backrestRecent(runs []backrestRun) string {
	if len(runs) == 0 {
		return ""
	}
	var times, statuses []string
	for _, r := range runs {
		times = append(times, `"`+strconv.FormatInt(r.at.UnixMilli(), 10)+`"`)
		statuses = append(statuses, `"`+r.status+`"`)
	}
	return `"recentBackups":{"timestampMs":[` + strings.Join(times, ",") + `],"status":[` + strings.Join(statuses, ",") + `]},`
}

// backrestPlans is an answer with these plan summaries and no repository summaries.
func backrestPlans(summaries ...string) string {
	return `{"planSummaries":[` + strings.Join(summaries, ",") + `]}`
}

func TestBackrestFetch(t *testing.T) {
	recording := func(name string) string { return readFile(t, "testdata/backrest/"+name) }
	overdue := func(n float64) Field {
		return Field{Label: "widget.backrest.overdue", Value: n, Unit: Count, Warn: n > 0, WarnWords: needsAttention}
	}
	lastBackup := func(at time.Time, warn bool) Field {
		return Field{Label: "widget.backrest.last_backup", At: at, Unit: Age, Warn: warn, WarnWords: needsAttention}
	}
	failing := func(n float64) Field {
		return Field{Label: "widget.backrest.failing", Value: n, Unit: Count, Warn: n > 0, WarnWords: needsAttention}
	}
	failed := func(n float64) Field { return Field{Label: "widget.backrest.failed", Value: n, Unit: Count} }
	added := func(n float64) Field { return Field{Label: "widget.backrest.added", Value: n, Unit: Bytes} }

	defaults := []string{"overdue", "last_backup", "failing"}
	t0 := time.UnixMilli(1797042600001)
	later := t0.Add(time.Hour)
	ok := backrestRun{t0, "STATUS_SUCCESS"}
	earlier := backrestRun{t0.Add(-time.Hour), "STATUS_SUCCESS"}
	for _, tc := range []struct {
		name   string
		answer string
		fields []string
		want   []Field
	}{
		{"as recorded: plan-2 has no schedule, and no plan a failure in 30 days", recording("summary-dashboard.json"), defaults,
			[]Field{overdue(0), lastBackup(t0, false), failing(0)}},
		{"as recorded, the 30 days' totals: a missing count is 0", recording("summary-dashboard.json"), []string{"failed", "added"},
			[]Field{failed(0), added(267536035 + 18730733)}},
		{"busy: plan-1's last backup failed, and Backrest marks it overdue; plan-2's backup is the newest", recording("summary-dashboard-busy.json"), defaults,
			[]Field{overdue(1), lastBackup(time.UnixMilli(1797040821480), false), failing(1)}},
		{"every figure, in another order", recording("summary-dashboard-busy.json"), []string{"added", "failing", "failed", "last_backup", "overdue"},
			[]Field{added(257598700 + 18730733), failing(1), failed(1), lastBackup(time.UnixMilli(1797040821480), false), overdue(1)}},
		{"a warning after a failure is a backup, and no failure",
			backrestPlans(backrestDay(false, backrestRun{later, "STATUS_WARNING"}, backrestRun{t0, "STATUS_ERROR"})), defaults,
			[]Field{overdue(0), lastBackup(later, false), failing(0)}},
		{"a backup running after a failure leaves the plan failing",
			backrestPlans(backrestDay(false, backrestRun{later, "STATUS_INPROGRESS"}, backrestRun{t0, "STATUS_ERROR"}, earlier)), defaults,
			[]Field{overdue(0), lastBackup(earlier.at, false), failing(1)}},
		{"a backup cancelled after a failure leaves the plan failing, by the user or by Backrest",
			backrestPlans(
				backrestDay(false, backrestRun{later, "STATUS_USER_CANCELLED"}, backrestRun{t0, "STATUS_ERROR"}, earlier),
				backrestDay(false, backrestRun{later, "STATUS_SYSTEM_CANCELLED"}, backrestRun{t0, "STATUS_ERROR"}, earlier)),
			[]string{"failing"}, []Field{failing(2)}},
		{"a success after a failure clears it",
			backrestPlans(backrestDay(false, backrestRun{later, "STATUS_SUCCESS"}, backrestRun{t0, "STATUS_ERROR"})), defaults,
			[]Field{overdue(0), lastBackup(later, false), failing(0)}},
		{"backups listed oldest first: read by when they began, so the success after the failure counts",
			backrestPlans(backrestDay(false, backrestRun{earlier.at, "STATUS_ERROR"}, ok)), defaults,
			[]Field{overdue(0), lastBackup(t0, false), failing(0)}},
		{"backups listed oldest first: a failure after the success fails the plan",
			backrestPlans(backrestDay(false, earlier, backrestRun{t0, "STATUS_ERROR"})), defaults,
			[]Field{overdue(0), lastBackup(earlier.at, false), failing(1)}},
		{"the newest backup's plan is overdue: last_backup is amber too",
			backrestPlans(backrestDay(true, backrestRun{later, "STATUS_SUCCESS"}), backrestDay(false, ok)), defaults,
			[]Field{overdue(1), lastBackup(later, true), failing(0)}},
		{"another plan is overdue: last_backup is not amber",
			backrestPlans(backrestDay(true, ok), backrestDay(false, backrestRun{later, "STATUS_SUCCESS"})), defaults,
			[]Field{overdue(1), lastBackup(later, false), failing(0)}},
		{"a plan that never ran is neither failing nor the newest backup",
			backrestPlans(backrestDay(false), backrestDay(false, ok)), defaults,
			[]Field{overdue(0), lastBackup(t0, false), failing(0)}},
		{"before Backrest 1.14, without the day history: failing, failed and added still work",
			backrestPlans(`{"backupsFailed30days":"2","bytesAddedLast30days":"1024",` + strings.TrimSuffix(backrestRecent([]backrestRun{{t0, "STATUS_ERROR"}}), ",") + `}`),
			[]string{"failing", "failed", "added"}, []Field{failing(1), failed(2), added(1024)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := fakeBackrest(t, http.StatusOK, tc.answer)
			got, err := backrestAt(t, srv.URL, tc.fields...).Fetch(context.Background(), testClient(), nil)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

// Every way an answer can fail fails the widget, with an error that says why and never holds the
// password, an answer's body or the address: a missing count of plans or of a day's mark is never
// a reassuring 0.
func TestBackrestFetchErrors(t *testing.T) {
	const where = "backrest: POST /v1.Backrest/GetSummaryDashboard: "
	t0 := time.UnixMilli(1797042600001)
	defaults := []string{"overdue", "last_backup", "failing"}
	before114 := backrestPlans(`{"id":"p",` + strings.TrimSuffix(backrestRecent([]backrestRun{{t0, "STATUS_SUCCESS"}}), ",") + `}`)
	for _, tc := range []struct {
		name      string
		status    int
		answer    string
		fields    []string
		wantError string
	}{
		{"a wrong login: Backrest answers in plain text", 401, "Unauthorized (No Authorization Header) " + bodyMarker, defaults, where + "401 Unauthorized"},
		{"an HTML 200, as a login page", 200, "<html>" + bodyMarker + "</html>", defaults, where + "invalid character"},
		{"an empty answer", 200, `{}`, defaults, where + "Backrest lists no plans"},
		{"null", 200, `null`, defaults, where + "Backrest lists no plans"},
		{"no plans", 200, `{"planSummaries":[],"repoSummaries":[{"id":"r"}]}`, defaults, where + "Backrest lists no plans"},
		{"before Backrest 1.14, with overdue", 200, before114, []string{"overdue"},
			where + "a plan has no day history: overdue and last_backup need Backrest 1.14 or later"},
		{"before Backrest 1.14, with last_backup", 200, before114, []string{"last_backup"},
			where + "a plan has no day history: overdue and last_backup need Backrest 1.14 or later"},
		{"no successful backup, with last_backup", 200, backrestPlans(backrestDay(false, backrestRun{t0, "STATUS_ERROR"}), backrestDay(false)), []string{"last_backup"},
			where + "no plan has a successful backup among its recent ones"},
		{"lists of times and statuses of different lengths", 200, backrestPlans(`{"recentBackups":{"timestampMs":["1","2"],"status":["STATUS_SUCCESS"]}}`), []string{"failing"},
			where + "a plan's recent backups have unequal lists of times and statuses"},
		{"a time that is not a whole number", 200, backrestPlans(`{"recentBackups":{"timestampMs":["` + bodyMarker + `"],"status":["STATUS_SUCCESS"]}}`), []string{"failing"},
			where + "a plan's recent backup has a time that is not a whole number"},
		{"a status of another kind", 200, backrestPlans(`{"recentBackups":{"timestampMs":["1"],"status":["` + bodyMarker + `"]}}`), []string{"failing"},
			where + "a plan's recent backup has a status that is none of Backrest's"},
		{"a count written as a bare number, not as protobuf writes it", 200, backrestPlans(`{"backupsFailed30days":1}`), []string{"failed"},
			where + "json: cannot unmarshal number"},
		{"a count that is not a whole number", 200, backrestPlans(`{"bytesAddedLast30days":"` + bodyMarker + `"}`), []string{"added"},
			where + "a plan's bytesAddedLast30days is not a whole number"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := fakeBackrest(t, tc.status, tc.answer)
			secrets := map[string]string{"username": "porch", "password": requestSecret}
			got, err := backrestAt(t, srv.URL, tc.fields...).Fetch(context.Background(), testClient(), secrets)
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantError) {
				t.Fatalf("got %+v, %v; want an error starting %q", got, err, tc.wantError)
			}
			checkErrorLeaksNothing(t, err)
		})
	}
}

// One POST with an empty JSON body, as Connect RPC takes it, gives every figure; Backrest's other
// RPCs, GetConfig above all, are never asked.
func TestBackrestAsksOnceWithPOST(t *testing.T) {
	srv, asked := fakeBackrest(t, http.StatusOK, readFile(t, "testdata/backrest/summary-dashboard.json"))
	if _, err := backrestAt(t, srv.URL, "overdue", "last_backup", "failing").Fetch(context.Background(), testClient(), nil); err != nil {
		t.Fatal(err)
	}
	r := asked()
	if len(r) != 1 {
		t.Fatalf("asked %d times, want once: %+v", len(r), r)
	}
	if r[0].method != http.MethodPost || r[0].path != "/v1.Backrest/GetSummaryDashboard" || r[0].body != "{}" ||
		r[0].header.Get("Content-Type") != "application/json" {
		t.Errorf("asked %s %s with %q as %q, want POST /v1.Backrest/GetSummaryDashboard with {} as application/json",
			r[0].method, r[0].path, r[0].body, r[0].header.Get("Content-Type"))
	}
}

// With its login on, Backrest gets a user's name and password as basic auth; with it off, no
// Authorization header at all.
func TestBackrestCredentials(t *testing.T) {
	for _, tc := range []struct {
		name    string
		secrets map[string]string
		want    string
	}{
		{"none: Backrest's login is off", nil, ""},
		{"a user's name and password, as basic auth", map[string]string{"username": "porch", "password": requestSecret},
			basicAuth("porch", requestSecret).Get("Authorization")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, asked := fakeBackrest(t, http.StatusOK, readFile(t, "testdata/backrest/summary-dashboard.json"))
			if _, err := backrestAt(t, srv.URL, "failing").Fetch(context.Background(), testClient(), tc.secrets); err != nil {
				t.Fatal(err)
			}
			for _, r := range asked() {
				if got := r.header.Get("Authorization"); got != tc.want {
					t.Errorf("Authorization %q, want %q", got, tc.want)
				}
			}
		})
	}
}

func TestBackrestPlaceholderHasTheChosenLabelsWithoutValues(t *testing.T) {
	want := []Field{
		{Label: "widget.backrest.added", Unit: Bytes},
		{Label: "widget.backrest.last_backup", Unit: Age},
		{Label: "widget.backrest.failing", Unit: Count},
	}
	if got := backrestAt(t, "http://backrest", "added", "last_backup", "failing").Placeholder(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
