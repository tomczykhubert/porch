package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// seerrForbidden is Seerr's answer to a wrong or missing key, as recorded.
const seerrForbidden = `{"status":403,"error":"You do not have permission to access this endpoint"}`

// fakeSeerr answers like Seerr from the files in testdata/seerr: requests for the request count,
// issues for the issue count, and 403 to a request without the key.
func fakeSeerr(t *testing.T, requests, issues string) *httptest.Server {
	t.Helper()
	files := map[string]string{"/api/v1/request/count": requests, "/api/v1/issue/count": issues}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != testKey {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(seerrForbidden))
			return
		}
		body, err := os.ReadFile("testdata/seerr/" + files[r.URL.Path])
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func seerrAt(t *testing.T, srv *httptest.Server, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "seerr", Seerr: &config.SeerrWidget{Type: "seerr", URL: config.URL(srv.URL), Fields: fields}})
	if !ok {
		t.Fatal("seerr is not a known widget")
	}
	return w
}

func TestSeerrFetch(t *testing.T) {
	count := func(name string, value float64) Field {
		return Field{Label: "widget.seerr." + name, Value: value, Unit: Count}
	}
	// pending and issues have a threshold: the words come with them, amber or not.
	amber := func(name string, value float64) Field {
		f := count(name, value)
		f.Warn, f.WarnWords = value > 0, needsAttention
		return f
	}
	all := []string{"pending", "processing", "issues", "approved", "completed", "total"}

	for _, tc := range []struct {
		name             string
		requests, issues string
		fields           []string
		want             []Field
	}{
		{"the defaults, as recorded", "request-count.json", "issue-count.json",
			[]string{"pending", "processing", "issues"},
			[]Field{amber("pending", 0), count("processing", 6), amber("issues", 0)}},
		{"every figure, as recorded", "request-count.json", "issue-count.json", all,
			[]Field{amber("pending", 0), count("processing", 6), amber("issues", 0), count("approved", 6), count("completed", 21), count("total", 28)}},
		{"a new Seerr: every figure 0, none amber", "request-count-zero.json", "issue-count.json", all,
			[]Field{amber("pending", 0), count("processing", 0), amber("issues", 0), count("approved", 0), count("completed", 0), count("total", 0)}},
		{"pending requests and an open issue are amber", "request-count-pending.json", "issue-count-open.json",
			[]string{"pending", "completed", "issues"},
			[]Field{amber("pending", 2), count("completed", 21), amber("issues", 1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The config lets a tile show three; the widget reads however many it is given.
			srv := fakeSeerr(t, tc.requests, tc.issues)
			got, err := seerrAt(t, srv, tc.fields...).Fetch(context.Background(), &http.Client{Timeout: Timeout}, map[string]string{"api_key": testKey})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

func TestSeerrWithAWrongKeyIsAnErrorWithoutTheKey(t *testing.T) {
	srv := fakeSeerr(t, "request-count.json", "issue-count.json")
	_, err := seerrAt(t, srv, "pending", "issues").Fetch(context.Background(), &http.Client{Timeout: Timeout}, map[string]string{"api_key": "wrong-key"})
	if err == nil || !strings.Contains(err.Error(), "403 Forbidden") {
		t.Fatalf("got %v, want an error naming the 403", err)
	}
	for _, leak := range []string{"wrong-key", "permission", "http://"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error %q contains %q", err, leak)
		}
	}
}
