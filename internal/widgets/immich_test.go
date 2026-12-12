package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
)

const testKey = "test-key"

// fakeImmich answers like Immich from the recorded responses in testdata/immich; answers
// overrides the body of a path, and status the status of every answer.
func fakeImmich(t *testing.T, status int, answers map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Invalid API key"}`))
			return
		}
		body, ok := answers[r.URL.Path]
		if !ok {
			b, err := os.ReadFile("testdata/immich/" + strings.TrimPrefix(r.URL.Path, "/api/server/") + ".json")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			body = string(b)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func immichAt(t *testing.T, srv *httptest.Server) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "immich", Immich: &config.ImmichWidget{Type: "immich", URL: config.URL(srv.URL)}})
	if !ok {
		t.Fatal("immich is not a known widget")
	}
	return w
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestImmichFetch(t *testing.T) {
	recorded := []Field{
		{Label: "widget.immich.photos", Value: 3527, Unit: Count},
		{Label: "widget.immich.videos", Value: 193, Unit: Count},
		{Label: "widget.immich.disk", Value: 12.05, Unit: Percent, Bar: true, WarnWords: "widget.immich.disk_warn"},
	}
	full := append([]Field(nil), recorded...)
	full[2].Value, full[2].Warn = 96.1, true

	for _, tc := range []struct {
		name    string
		key     string
		status  int
		answers map[string]string
		want    []Field
	}{
		{name: "the recorded answers give photos, videos and the disk", key: testKey, status: 200, want: recorded},
		{name: "a disk past 90% is marked", key: testKey, status: 200,
			answers: map[string]string{"/api/server/storage": readFile(t, "testdata/immich/storage-full.json")}, want: full},
		{name: "a wrong key is an error", key: "wrong", status: 200},
		{name: "a missing permission is an error", key: testKey, status: http.StatusForbidden,
			answers: map[string]string{"/api/server/statistics": `{"message":"Missing required permission: server.statistics"}`}},
		{name: "statistics without the counts is an error, not zeros", key: testKey, status: 200,
			answers: map[string]string{"/api/server/statistics": `{}`}},
		{name: "storage answered null is an error", key: testKey, status: 200,
			answers: map[string]string{"/api/server/storage": `null`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakeImmich(t, tc.status, tc.answers)
			got, err := immichAt(t, srv).Fetch(context.Background(), &http.Client{Timeout: Timeout}, map[string]string{"api_key": tc.key})
			if tc.want == nil {
				if err == nil {
					t.Fatalf("got %+v, want an error", got)
				}
				if strings.Contains(err.Error(), tc.key) {
					t.Errorf("error %q contains the key", err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

func TestImmichGivesUpAfterTimeout(t *testing.T) {
	hang := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hang }))
	t.Cleanup(func() { close(hang); srv.Close() })

	start := time.Now()
	_, err := immichAt(t, srv).Fetch(context.Background(), &http.Client{Timeout: Timeout}, map[string]string{"api_key": testKey})
	if err == nil || time.Since(start) > Timeout+time.Second {
		t.Errorf("err %v after %v; want an error within %v", err, time.Since(start), Timeout+time.Second)
	}
}
