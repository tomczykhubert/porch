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

// paperlessInvalidToken is Paperless-ngx's answer to a wrong token, as recorded.
const paperlessInvalidToken = `{"detail":"Invalid token."}`

// fakePaperless answers like Paperless-ngx with a file from testdata/paperless at its statistics
// path, and 401 to a request without "Token " and the key in Authorization.
func fakePaperless(t *testing.T, file string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token "+testKey {
			w.Header().Set("WWW-Authenticate", "Token")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(paperlessInvalidToken))
			return
		}
		body, err := os.ReadFile("testdata/paperless/" + file)
		if r.URL.Path != "/api/statistics/" || err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func paperlessAt(t *testing.T, srv *httptest.Server, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "paperless", Paperless: &config.PaperlessWidget{Type: "paperless", URL: config.URL(srv.URL), Fields: fields}})
	if !ok {
		t.Fatal("paperless is not a known widget")
	}
	return w
}

func TestPaperlessFetch(t *testing.T) {
	count := func(name string, value float64) Field {
		return Field{Label: "widget.paperless." + name, Value: value, Unit: Count}
	}
	// inbox has a threshold: the words come with it, amber or not.
	inbox := func(value float64) Field {
		f := count("inbox", value)
		f.Warn, f.WarnWords = value > 0, needsAttention
		return f
	}
	all := []string{"documents", "inbox", "characters", "tags", "correspondents", "document_types", "storage_paths"}

	for _, tc := range []struct {
		name   string
		file   string
		fields []string
		want   []Field
	}{
		{"the defaults, as recorded", "statistics.json", []string{"documents", "correspondents", "tags"},
			[]Field{count("documents", 100), count("correspondents", 34), count("tags", 20)}},
		{"every figure, as recorded", "statistics.json", all,
			[]Field{count("documents", 100), inbox(0), count("characters", 295280), count("tags", 20), count("correspondents", 34), count("document_types", 14), count("storage_paths", 0)}},
		{"a new Paperless with an inbox tag: every figure 0 but its one tag, none amber", "statistics-empty.json", all,
			[]Field{count("documents", 0), inbox(0), count("characters", 0), count("tags", 1), count("correspondents", 0), count("document_types", 0), count("storage_paths", 0)}},
		{"a new Paperless without an inbox tag: the defaults work", "statistics-no-inbox-tag.json", []string{"documents", "correspondents", "tags"},
			[]Field{count("documents", 0), count("correspondents", 0), count("tags", 0)}},
		{"a new Paperless without an inbox tag: every figure but the inbox is 0", "statistics-no-inbox-tag.json",
			[]string{"documents", "characters", "tags", "correspondents", "document_types", "storage_paths"},
			[]Field{count("documents", 0), count("characters", 0), count("tags", 0), count("correspondents", 0), count("document_types", 0), count("storage_paths", 0)}},
		{"documents in the inbox are amber, in the chosen order", "statistics-inbox.json", []string{"inbox", "documents", "storage_paths"},
			[]Field{inbox(4), count("documents", 104), count("storage_paths", 2)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The config lets a tile show three; the widget reads however many it is given.
			srv := fakePaperless(t, tc.file)
			got, err := paperlessAt(t, srv, tc.fields...).Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

// Paperless-ngx gives no inbox count (null) without an inbox tag the token's user can see, and a
// figure that is null fails the widget: so the inbox fails a tile only where it is chosen.
func TestPaperlessWithoutAnInboxTagHasNoDataOnlyWhereTheInboxIsChosen(t *testing.T) {
	srv := fakePaperless(t, "statistics-no-inbox-tag.json")
	secrets := map[string]string{"api_key": testKey}

	_, err := paperlessAt(t, srv, "documents", "inbox").Fetch(context.Background(), testClient(), secrets)
	if err == nil || !strings.Contains(err.Error(), `"documents_inbox" is null, not a number`) || strings.Contains(err.Error(), "http://") {
		t.Errorf("with the inbox chosen: got %v, want an error saying documents_inbox is null, without the address", err)
	}
	if _, err := paperlessAt(t, srv, "documents", "tags").Fetch(context.Background(), testClient(), secrets); err != nil {
		t.Errorf("without the inbox chosen: got %v, want none", err)
	}
}

func TestPaperlessWithAWrongTokenIsAnErrorWithoutTheToken(t *testing.T) {
	srv := fakePaperless(t, "statistics.json")
	_, err := paperlessAt(t, srv, "documents", "tags").Fetch(context.Background(), testClient(), map[string]string{"api_key": "wrong-key"})
	if err == nil || !strings.Contains(err.Error(), "401 Unauthorized") {
		t.Fatalf("got %v, want an error naming the 401", err)
	}
	for _, leak := range []string{"wrong-key", "Invalid token", "http://"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error %q contains %q", err, leak)
		}
	}
}
