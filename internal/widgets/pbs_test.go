package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
)

// pbsRecorded is when the recordings in testdata/pbs were made: 00:10 UTC, ten minutes after the
// daily backup to local, and 24 hours after the one whose copies the sync brought to offsite.
var pbsRecorded = time.Unix(1797120600, 0)

// pbsApp answers each path with its body, 404 to any other, and records what it was asked.
func pbsApp(t *testing.T, answers map[string]string) (*httptest.Server, func() []*http.Request) {
	t.Helper()
	var mu sync.Mutex
	var asked []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.Clone(context.Background()))
		mu.Unlock()
		body, ok := answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []*http.Request {
		mu.Lock()
		defer mu.Unlock()
		return asked
	}
}

// pbsAt is the widget for datastore at url, with the limit in hours, as of now.
func pbsAt(t *testing.T, url, datastore string, maxAgeHours int, now time.Time, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "pbs", PBS: &config.PBSWidget{
		Type: "pbs", URL: config.URL(url), Datastore: datastore, MaxAgeHours: maxAgeHours, Fields: fields}})
	if !ok {
		t.Fatal("pbs is not a known widget")
	}
	p := w.(pbs)
	p.now = func() time.Time { return now }
	return p
}

// groupsAt is an answer of groups whose newest backups were at these instants.
func groupsAt(times ...time.Time) string {
	items := make([]string, len(times))
	for i, at := range times {
		items[i] = `{"backup-type":"vm","backup-id":"` + strconv.Itoa(200+i) + `","last-backup":` + strconv.FormatInt(at.Unix(), 10) + `}`
	}
	return `{"data":[` + strings.Join(items, ",") + `]}`
}

func TestPBSFetch(t *testing.T) {
	recording := func(name string) string { return readFile(t, "testdata/pbs/"+name) }
	overdue := func(n float64) Field {
		return Field{Label: "widget.pbs.overdue", Value: n, Unit: Count, Warn: n > 0, WarnWords: needsAttention}
	}
	lastBackup := func(at int64, warn bool) Field {
		return Field{Label: "widget.pbs.last_backup", At: time.Unix(at, 0), Unit: Age, Warn: warn, WarnWords: needsAttention}
	}
	usage := func(percent float64) Field {
		return Field{Label: "widget.pbs.usage", Value: percent, Unit: Percent, Bar: true, Warn: percent >= 90, WarnWords: needsAttention}
	}
	failed := func(n float64) Field {
		return Field{Label: "widget.pbs.failed", Value: n, Unit: Count, Warn: n > 0, WarnWords: needsAttention}
	}
	defaults := []string{"overdue", "last_backup", "failed"}
	atTheLimit := pbsRecorded.Add(-26 * time.Hour)
	for _, tc := range []struct {
		name        string
		datastore   string
		maxAgeHours int
		now         time.Time
		groups      string
		usage       string
		tasks       string
		fields      []string
		want        []Field
	}{
		{"local, as recorded: backed up minutes ago, and a running verify is no failure", "local", 26, pbsRecorded,
			recording("groups-local.json"), "", recording("tasks-24h.json"), defaults,
			[]Field{overdue(0), lastBackup(1797120085, false), failed(0)}},
		{"offsite, as recorded: the synced copies are 24 h old, within 26 h", "offsite", 26, pbsRecorded,
			recording("groups-offsite.json"), "", recording("tasks-24h.json"), defaults,
			[]Field{overdue(0), lastBackup(1797033692, false), failed(0)}},
		{"offsite two hours later, with no new sync: every machine overdue", "offsite", 26, pbsRecorded.Add(2 * time.Hour),
			recording("groups-offsite.json"), "", recording("tasks-24h.json"), defaults,
			[]Field{overdue(7), lastBackup(1797033692, true), failed(0)}},
		{"offsite with a limit of 24 h: every machine overdue", "offsite", 24, pbsRecorded,
			recording("groups-offsite.json"), "", "", []string{"overdue", "last_backup"},
			[]Field{overdue(7), lastBackup(1797033692, true)}},
		{"one machine three days behind", "local", 26, pbsRecorded,
			recording("groups-local-overdue.json"), "", "", []string{"overdue", "last_backup"},
			[]Field{overdue(1), lastBackup(1797120074, false)}},
		{"a backup exactly at the limit is not overdue yet", "local", 26, pbsRecorded,
			groupsAt(atTheLimit), "", "", []string{"overdue", "last_backup"},
			[]Field{overdue(0), lastBackup(atTheLimit.Unix(), false)}},
		{"a second past the limit is", "local", 26, pbsRecorded.Add(time.Second),
			groupsAt(atTheLimit), "", "", []string{"overdue", "last_backup"},
			[]Field{overdue(1), lastBackup(atTheLimit.Unix(), true)}},
		{"a group without a finished backup (time 0) is overdue", "local", 26, pbsRecorded,
			groupsAt(pbsRecorded, time.Unix(0, 0)), "", "", []string{"overdue", "last_backup"},
			[]Field{overdue(1), lastBackup(pbsRecorded.Unix(), false)}},
		{"usage of local, as recorded", "local", 26, pbsRecorded,
			"", recording("datastore-usage.json"), "", []string{"usage"},
			[]Field{usage(134114836480.0 / 322122547200 * 100)}},
		{"usage at 92%: amber", "local", 26, pbsRecorded,
			"", `{"data":[{"store":"local","backend-type":"filesystem","used":92,"total":100}]}`, "", []string{"usage"},
			[]Field{usage(92)}},
		{"the failures of 30 days: readers and warnings are no failures, four are", "local", 26, pbsRecorded,
			"", "", recording("tasks-errors-30d.json"), []string{"failed"},
			[]Field{failed(4)}},
		{"a failure PBS could not read the end of (unknown) counts", "local", 26, pbsRecorded,
			"", "", `{"data":[{"worker_type":"backup","status":"unknown"},{"worker_type":"backup"}]}`, []string{"failed"},
			[]Field{failed(1)}},
		{"exactly as many unsuccessful tasks as the widget reads: a complete answer", "local", 26, pbsRecorded,
			"", "", `{"data":[` + strings.TrimSuffix(strings.Repeat(`{"worker_type":"backup","status":"x"},`, pbsTasksLimit), ",") + `]}`,
			[]string{"failed"}, []Field{failed(pbsTasksLimit)}},
		{"every figure, in another order", "local", 26, pbsRecorded,
			recording("groups-local.json"), recording("datastore-usage.json"), recording("tasks-errors-30d.json"),
			[]string{"failed", "usage", "last_backup"},
			[]Field{failed(4), usage(134114836480.0 / 322122547200 * 100), lastBackup(1797120085, false)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := pbsApp(t, map[string]string{
				pbsGroupsPath(tc.datastore): tc.groups,
				pbsUsagePath:                tc.usage,
				pbsTasksPath:                tc.tasks,
			})
			got, err := pbsAt(t, srv.URL, tc.datastore, tc.maxAgeHours, tc.now, tc.fields...).Fetch(context.Background(), testClient(), nil)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

// Every way an answer can fail fails the widget, with an error that says why and never holds the
// token, an answer's body or the address.
func TestPBSFetchErrors(t *testing.T) {
	recording := func(name string) string { return readFile(t, "testdata/pbs/"+name) }
	moreThanTheLimit := `{"data":[` + strings.Repeat(`{"worker_type":"reader","status":"`+bodyMarker+`"},`, pbsTasksLimit) +
		`{"worker_type":"reader","status":"x"}],"total":502}`
	for _, tc := range []struct {
		name      string
		datastore string
		status    int
		answer    string
		fields    []string
		wantError string
	}{
		{"a wrong token: PBS answers in plain text", "local", 401, "authentication failed " + bodyMarker, []string{"overdue"},
			"pbs: GET /api2/json/admin/datastore/local/groups: 401 Unauthorized"},
		{"a redirect, as to a login page", "local", 302, "", []string{"overdue"},
			"pbs: GET /api2/json/admin/datastore/local/groups: 302 Found"},
		{"no groups in the root namespace", "local", 200, `{"data":[]}`, []string{"overdue"},
			`pbs: GET /api2/json/admin/datastore/local/groups: datastore "local" has no backups in its root namespace (backups in other namespaces are not counted)`},
		{"only groups without a finished backup", "local", 200, groupsAt(time.Unix(0, 0)), []string{"last_backup"},
			`pbs: GET /api2/json/admin/datastore/local/groups: datastore "local" has no backups in its root namespace`},
		{"a group without last-backup", "local", 200, `{"data":[{"backup-id":"` + bodyMarker + `"}]}`, []string{"overdue"},
			"pbs: GET /api2/json/admin/datastore/local/groups: a group lacks its last-backup"},
		{"groups without data", "local", 200, `{"errors":"` + bodyMarker + `"}`, []string{"overdue"},
			"pbs: GET /api2/json/admin/datastore/local/groups: the answer has no data"},
		{"usage on S3, whose figures describe the local cache", "offsite", 200, recording("datastore-usage.json"), []string{"usage"},
			`pbs: GET /api2/json/status/datastore-usage: usage is not available on datastore "offsite": it is not on a filesystem`},
		{"usage of a store PBS does not list", "other", 200, recording("datastore-usage.json"), []string{"usage"},
			`pbs: GET /api2/json/status/datastore-usage: datastore "other" is not listed: there is no such datastore, or the token may not audit it`},
		{"usage of a removable store not mounted", "local", 200, `{"data":[{"store":"local","backend-type":"filesystem","mount-status":"notmounted"}]}`, []string{"usage"},
			`pbs: GET /api2/json/status/datastore-usage: datastore "local" has no usage figures: it is not mounted`},
		{"usage of a store PBS could not open: its error is not repeated", "local", 200,
			`{"data":[{"store":"local","backend-type":"filesystem","mount-status":"nonremovable","error":"` + bodyMarker + `"}]}`, []string{"usage"},
			`pbs: GET /api2/json/status/datastore-usage: datastore "local" has no usage figures: PBS could not open it (its page in PBS says why)`},
		{"usage of a store the token may see but not audit", "local", 200, `{"data":[{"store":"local","backend-type":"filesystem","mount-status":"nonremovable"}]}`, []string{"usage"},
			`pbs: GET /api2/json/status/datastore-usage: datastore "local" has no usage figures: the token may not audit it (it needs the Audit role on /)`},
		{"usage with used but no total", "local", 200, `{"data":[{"store":"local","backend-type":"filesystem","used":1}]}`, []string{"usage"},
			`pbs: GET /api2/json/status/datastore-usage: datastore "local" has no usage figures`},
		{"usage of a store whose size is 0", "local", 200, `{"data":[{"store":"local","backend-type":"filesystem","used":0,"total":0}]}`, []string{"usage"},
			`pbs: GET /api2/json/status/datastore-usage: datastore "local" reports a size of 0`},
		{"usage before PBS 4.1.6, which does not name the backend", "local", 200, `{"data":[{"store":"local","used":1,"total":2}]}`, []string{"usage"},
			`pbs: GET /api2/json/status/datastore-usage: datastore "local" has no backend type: usage needs PBS 4.1.6 or later`},
		{"more unsuccessful tasks than the widget reads, which may leave failures out", "local", 200, moreThanTheLimit, []string{"failed"},
			"pbs: GET /api2/json/nodes/localhost/tasks: more than 500 unsuccessful tasks in 24 hours, too many to count"},
		{"a task without its type", "local", 200, `{"data":[{"status":"` + bodyMarker + `"}]}`, []string{"failed"},
			"pbs: GET /api2/json/nodes/localhost/tasks: a task lacks its type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status == http.StatusFound {
					w.Header().Set("Location", "/login")
				}
				w.WriteHeader(tc.status) // as PBS's 401: plain text, with no Content-Type
				_, _ = w.Write([]byte(tc.answer))
			}))
			t.Cleanup(srv.Close)
			secrets := map[string]string{"token_id": "porch@pbs!dash", "token_secret": requestSecret}
			got, err := pbsAt(t, srv.URL, tc.datastore, 26, pbsRecorded, tc.fields...).Fetch(context.Background(), testClient(), secrets)
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantError) {
				t.Fatalf("got %+v, %v; want an error starting %q", got, err, tc.wantError)
			}
			checkErrorLeaksNothing(t, err)
			if strings.Contains(err.Error(), secrets["token_id"]) {
				t.Errorf("error %q holds the token ID", err)
			}
		})
	}
}

// One failed request of several fails the whole widget, and when more fail, the error is always
// the same one: the groups', then the usage's, then the tasks'.
func TestPBSFailsWhenOneOfItsRequestsFails(t *testing.T) {
	groups := groupsAt(pbsRecorded)
	usage := `{"data":[{"store":"local","backend-type":"filesystem","used":1,"total":2}]}`
	for _, tc := range []struct {
		name      string
		refuse    []string // paths answered with 401
		wantError string
	}{
		{"the tasks refused, the groups answered", []string{pbsTasksPath}, "pbs: GET /api2/json/nodes/localhost/tasks: 401 Unauthorized"},
		{"the usage and the tasks refused", []string{pbsUsagePath, pbsTasksPath}, "pbs: GET /api2/json/status/datastore-usage: 401 Unauthorized"},
		{"all refused", []string{pbsGroupsPath("local"), pbsUsagePath, pbsTasksPath}, "pbs: GET /api2/json/admin/datastore/local/groups: 401 Unauthorized"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if slices.Contains(tc.refuse, r.URL.Path) {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				_, _ = w.Write([]byte(map[string]string{pbsGroupsPath("local"): groups, pbsUsagePath: usage, pbsTasksPath: `{"data":[]}`}[r.URL.Path]))
			}))
			t.Cleanup(srv.Close)
			for range 5 { // the requests finish in any order; the error must not depend on it
				got, err := pbsAt(t, srv.URL, "local", 26, pbsRecorded, "overdue", "usage", "failed").Fetch(context.Background(), testClient(), nil)
				if err == nil || err.Error() != tc.wantError {
					t.Fatalf("got %+v, %v; want the error %q", got, err, tc.wantError)
				}
			}
		})
	}
}

// Each refresh asks only for the answers the shown figures read: the groups for overdue and
// last_backup, the usage of every store for usage, the failed tasks for failed.
func TestPBSAsksOnlyWhatTheChosenFiguresNeed(t *testing.T) {
	for _, tc := range []struct {
		fields []string
		want   []string
	}{
		{[]string{"overdue", "last_backup"}, []string{pbsGroupsPath("local")}},
		{[]string{"usage"}, []string{pbsUsagePath}},
		{[]string{"failed"}, []string{pbsTasksPath}},
		{[]string{"overdue", "last_backup", "failed"}, []string{pbsGroupsPath("local"), pbsTasksPath}},
		{[]string{"last_backup", "usage", "failed"}, []string{pbsGroupsPath("local"), pbsTasksPath, pbsUsagePath}},
	} {
		t.Run(strings.Join(tc.fields, ","), func(t *testing.T) {
			srv, asked := pbsApp(t, map[string]string{
				pbsGroupsPath("local"): groupsAt(pbsRecorded),
				pbsUsagePath:           `{"data":[{"store":"local","backend-type":"filesystem","used":1,"total":2}]}`,
				pbsTasksPath:           `{"data":[]}`,
			})
			if _, err := pbsAt(t, srv.URL, "local", 26, pbsRecorded, tc.fields...).Fetch(context.Background(), testClient(), nil); err != nil {
				t.Fatal(err)
			}
			var paths []string
			for _, r := range asked() {
				paths = append(paths, r.URL.Path)
			}
			if slices.Sort(paths); !slices.Equal(paths, tc.want) {
				t.Errorf("asked %v, want %v", paths, tc.want)
			}
		})
	}
}

// The three requests are made at once: each answer waits until all have arrived, so a widget
// that asked one after another would time out here.
func TestPBSAsksItsAnswersAtOnce(t *testing.T) {
	answers := map[string]string{
		pbsGroupsPath("local"): groupsAt(pbsRecorded),
		pbsUsagePath:           `{"data":[{"store":"local","backend-type":"filesystem","used":1,"total":2}]}`,
		pbsTasksPath:           `{"data":[]}`,
	}
	var arrived atomic.Int32
	all := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if arrived.Add(1) == int32(len(answers)) {
			close(all)
		}
		select {
		case <-all:
			_, _ = w.Write([]byte(answers[r.URL.Path]))
		case <-time.After(2 * time.Second):
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	t.Cleanup(srv.Close)
	if _, err := pbsAt(t, srv.URL, "local", 26, pbsRecorded, "overdue", "usage", "failed").Fetch(context.Background(), testClient(), nil); err != nil {
		t.Errorf("the requests did not run at once: %v", err)
	}
}

// The token goes in PBS's own header, ID and secret joined by a colon, never in the address.
func TestPBSSendsTheTokenOnlyInItsHeader(t *testing.T) {
	srv, asked := pbsApp(t, map[string]string{pbsGroupsPath("local"): groupsAt(pbsRecorded), pbsTasksPath: `{"data":[]}`})
	secrets := map[string]string{"token_id": "porch@pbs!dash", "token_secret": requestSecret}
	if _, err := pbsAt(t, srv.URL, "local", 26, pbsRecorded, "overdue", "failed").Fetch(context.Background(), testClient(), secrets); err != nil {
		t.Fatal(err)
	}
	for _, r := range asked() {
		if got := r.Header.Get("Authorization"); got != "PBSAPIToken=porch@pbs!dash:"+requestSecret {
			t.Errorf("%s: Authorization %q", r.URL.Path, got)
		}
		if strings.Contains(r.URL.String(), requestSecret) {
			t.Errorf("the address %q holds the secret", r.URL)
		}
	}
}

// The failed tasks are asked for the 24 hours before now, only the unsuccessful ones, and up to
// a full page.
func TestPBSAsksForTheLast24HoursOfFailures(t *testing.T) {
	srv, asked := pbsApp(t, map[string]string{pbsTasksPath: `{"data":[]}`})
	if _, err := pbsAt(t, srv.URL, "local", 26, pbsRecorded, "failed").Fetch(context.Background(), testClient(), nil); err != nil {
		t.Fatal(err)
	}
	want := url.Values{"since": {strconv.FormatInt(pbsRecorded.Unix()-86400, 10)}, "errors": {"1"}, "limit": {"501"}}
	if r := asked(); len(r) != 1 || !reflect.DeepEqual(r[0].URL.Query(), want) {
		t.Errorf("asked %v, want one request with the query %v", r, want)
	}
}

func TestPBSPlaceholderHasTheChosenLabelsWithoutValues(t *testing.T) {
	want := []Field{
		{Label: "widget.pbs.usage", Unit: Percent, Bar: true},
		{Label: "widget.pbs.last_backup", Unit: Age},
	}
	if got := pbsAt(t, "http://pbs", "local", 26, pbsRecorded, "usage", "last_backup").Placeholder(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
