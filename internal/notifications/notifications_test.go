package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/appclient"
	"github.com/tomczykhubert/porch/internal/config"
)

// written is when the messages in testdata were written (tools/fakeapps/ntfy.go).
var written = time.Unix(1797120600, 0)

// fakeNtfy answers every request with the same body and records what it was asked.
type fakeNtfy struct {
	*httptest.Server
	mu     sync.Mutex
	status int
	body   string
	header http.Header
	asked  []*http.Request
}

func newFake(t *testing.T, body string) *fakeNtfy {
	f := &fakeNtfy{status: http.StatusOK, body: body, header: http.Header{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.asked = append(f.asked, r)
		for k, v := range f.header {
			w.Header()[k] = v
		}
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(f.body))
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeNtfy) answer(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.body = status, body
}

func (f *fakeNtfy) requests() []*http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked
}

func (f *fakeNtfy) source(name string, topics ...string) config.NotificationSource {
	return config.NotificationSource{Name: name, URL: config.URL(f.URL), Topics: topics}
}

// newService returns a service with a clock the test moves, and its log.
func newService(env map[string]string) (*Service, *time.Time, *bytes.Buffer) {
	logs := &bytes.Buffer{}
	src := config.SecretSource{LookupEnv: func(k string) (string, bool) { v, ok := env[k]; return v, ok }}
	s := New(src, slog.New(slog.NewTextHandler(logs, nil)))
	s.wait = 5 * time.Second
	now := written
	s.store.Now = func() time.Time { return now }
	return s, &now, logs
}

func line(fields map[string]any) string {
	e := map[string]any{"event": "message", "topic": "home"}
	for k, v := range fields {
		e[k] = v
	}
	b, _ := json.Marshal(e)
	return string(b) + "\n"
}

func titles(n api.Notifications) string {
	var out []string
	for _, m := range n.Messages {
		out = append(out, m.Title)
	}
	return strings.Join(out, ", ")
}

func states(n api.Notifications) string {
	var out []string
	for _, s := range n.Sources {
		out = append(out, s.Name+" "+s.State)
	}
	return strings.Join(out, ", ")
}

// The messages in testdata are made up. Their key set and order were checked against ntfy 2.39.0.
func TestMessagesOfASource(t *testing.T) {
	body, err := os.ReadFile("testdata/messages.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	f := newFake(t, string(body))
	s, _, _ := newService(nil)
	got := s.Get(context.Background(), []config.NotificationSource{f.source("Household", "home", "backups", "servers")})
	// Newest first; without the deleted, the cleared and the replaced message.
	want := "Disk almost full, Backup finished, Household, Parcel in the locker, Certificate renewed, New recipe, Backup finished, Smoke alarm test"
	if titles(got) != want || states(got) != "Household ok" {
		t.Fatalf("got %s (%s)\nwant %s", titles(got), states(got), want)
	}
	newest := api.Notification{
		Key: got.Messages[0].Key, Source: "Household", Time: 1797120360, Expires: 1799712360, Title: "Disk almost full",
		Message: "The pool holding photos is at 91%.", Priority: 4, Tags: []string{"warning"}, Link: "https://pve.example.com:8006",
	}
	if !reflect.DeepEqual(got.Messages[0], newest) {
		t.Errorf("newest: %+v", got.Messages[0])
	}
	if m := got.Messages[2]; m.Message != "The washing machine is done." || m.Priority != 3 {
		t.Errorf("the message without a title or a priority: %+v", m)
	}
	if m := got.Messages[6]; m.Link != "" {
		t.Errorf("a javascript: link passed: %+v", m)
	}
	if r := f.requests()[0]; r.URL.String() != "/home,backups,servers/json?poll=1&since=all" || r.Header.Get("Authorization") != "" {
		t.Errorf("asked %s with %v", r.URL, r.Header)
	}
}

func TestLaterReadsAskByTimeAndApplyWhatChanged(t *testing.T) {
	f := newFake(t, line(map[string]any{"id": "a", "time": 1000, "title": "A"})+line(map[string]any{"id": "b", "time": 2000, "title": "B"}))
	s, now, _ := newService(nil)
	sources := []config.NotificationSource{f.source("Home", "home")}
	s.Get(context.Background(), sources)

	*now = now.Add(29 * time.Second)
	s.Get(context.Background(), sources)
	if n := len(f.requests()); n != 1 {
		t.Fatalf("%d reads within 30 s, want 1", n)
	}

	*now = now.Add(time.Second)
	f.answer(http.StatusOK, line(map[string]any{"id": "b", "time": 2000, "title": "B"})+
		line(map[string]any{"id": "c", "sequence_id": "a", "time": 2001, "title": "A, updated"})+
		line(map[string]any{"id": "d", "sequence_id": "b", "time": 2002, "event": "message_delete"}))
	if got := s.Get(context.Background(), sources); titles(got) != "A, updated" {
		t.Errorf("got %s", titles(got))
	}
	if q := f.requests()[1].URL.Query().Get("since"); q != "1970" {
		t.Errorf("since=%s, want the newest message's time less the overlap", q)
	}
	*now = now.Add(ttl)
	s.Get(context.Background(), sources)
	if q := f.requests()[2].URL.Query().Get("since"); q != "1972" {
		t.Errorf("since=%s, want the time of the deletion less the overlap", q)
	}
}

// A browser remembers what it hides by the key.
func TestTheKeyNamesAMessageAndNothingElse(t *testing.T) {
	first := line(map[string]any{"id": "a", "sequence_id": "nightly", "topic": "home", "time": 1000})
	other := line(map[string]any{"id": "b", "sequence_id": "nightly", "topic": "backups", "time": 999})
	keys := func(f *fakeNtfy, name string, topics ...string) string {
		t.Helper()
		s, _, _ := newService(nil) // each time as after a restart
		got := s.Get(context.Background(), []config.NotificationSource{f.source(name, topics...)})
		var out []string
		for _, m := range got.Messages {
			if !regexp.MustCompile(`^[0-9a-f]{12}$`).MatchString(m.Key) {
				t.Errorf("key %q", m.Key)
			}
			out = append(out, m.Key)
		}
		return strings.Join(out, " ")
	}
	f := newFake(t, first)
	before := keys(f, "Home", "home")
	f.answer(http.StatusOK, first+line(map[string]any{"id": "c", "sequence_id": "nightly", "topic": "home", "time": 1001}))
	if after := keys(f, "Home", "home"); after != before {
		t.Errorf("an update changed the key: %s, then %s", before, after)
	}
	urgent := func(priority int) string {
		f.answer(http.StatusOK, first+line(map[string]any{"id": "c", "sequence_id": "nightly", "topic": "home", "time": 1001, "priority": priority}))
		return keys(f, "Home", "home")
	}
	if high := urgent(4); high == before || urgent(5) != high {
		t.Error("an update that raises the priority to 4 or 5 needs a key of its own, the same for both")
	}
	if urgent(2) != before || urgent(3) != before {
		t.Error("an update below priority 4 changed the key")
	}
	f.answer(http.StatusOK, first+other)
	if two := strings.Fields(keys(f, "Home", "home", "backups")); len(two) != 2 || two[0] == two[1] {
		t.Errorf("one sequence in two topics: %v, want two keys", two)
	}
	if elsewhere := keys(newFake(t, line(map[string]any{"id": "a", "sequence_id": "nightly", "topic": "s3cret", "time": 1000})), "Home", "s3cret"); elsewhere != before {
		t.Error("the key depends on the server or the topic, so their names could be guessed from it")
	}
}

func TestTagsAreClipped(t *testing.T) {
	tags := append([]string{" disk ", "", strings.Repeat("x", 300)}, make([]string, 30)...)
	for i := range 30 {
		tags[3+i] = fmt.Sprint(i)
	}
	s, _, _ := newService(nil)
	got := s.Get(context.Background(), []config.NotificationSource{newFake(t, line(map[string]any{"id": "a", "time": 1000, "tags": tags})).source("Home", "home")})
	if m := got.Messages[0]; len(m.Tags) != 19 || m.Tags[0] != "disk" || len(m.Tags[1]) != maxTitle {
		t.Errorf("tags: %q", m.Tags)
	}
}

func TestAFailedReadKeepsTheMessages(t *testing.T) {
	f := newFake(t, line(map[string]any{"id": "a", "time": 1000, "title": "A"}))
	s, now, logs := newService(nil)
	sources := []config.NotificationSource{f.source("Home", "home")}
	s.Get(context.Background(), sources)
	for _, broken := range []struct {
		status int
		body   string
	}{
		{http.StatusBadGateway, ""},
		{http.StatusOK, "<html>private</html>"},
		{http.StatusOK, line(map[string]any{"id": "b", "time": 1001}) + "{}\n"},
		{http.StatusOK, line(map[string]any{"id": "b", "sequence_id": "a", "time": 1001, "event": "message_delete"}) + "{}\n"},
	} {
		f.answer(broken.status, broken.body)
		*now = now.Add(time.Minute)
		if got := s.Get(context.Background(), sources); titles(got) != "A" || states(got) != "Home unavailable" {
			t.Errorf("%+v: got %s (%s)", broken, titles(got), states(got))
		}
	}
	if n := strings.Count(logs.String(), "notifications not refreshed"); n != 1 {
		t.Errorf("%d log lines for one streak of failures, want 1:\n%s", n, logs)
	}
	asked := len(f.requests())
	*now = now.Add(59 * time.Second)
	s.Get(context.Background(), sources)
	if n := len(f.requests()); n != asked {
		t.Error("asked again within a minute of a failure")
	}
}

func TestATopicWithoutMessagesIsNoFailure(t *testing.T) {
	s, _, _ := newService(nil)
	got := s.Get(context.Background(), []config.NotificationSource{newFake(t, "").source("Home", "home")})
	if titles(got) != "" || states(got) != "Home ok" {
		t.Errorf("got %s (%s)", titles(got), states(got))
	}
}

func TestTheFirstLookAfterARecoveryHasTheMessages(t *testing.T) {
	f := newFake(t, line(map[string]any{"id": "a", "time": 1000, "title": "A"}))
	f.answer(http.StatusBadGateway, "")
	s, now, _ := newService(nil)
	sources := []config.NotificationSource{f.source("Home", "home")}
	if got := s.Get(context.Background(), sources); states(got) != "Home unavailable" {
		t.Fatalf("got %s", states(got))
	}
	f.answer(http.StatusOK, line(map[string]any{"id": "a", "time": 1000, "title": "A"}))
	*now = now.Add(time.Hour)
	if got := s.Get(context.Background(), sources); titles(got) != "A" || states(got) != "Home ok" {
		t.Errorf("got %s (%s)", titles(got), states(got))
	}
}

// Nothing may be missed between two reads, however far ahead ntfy's clock is and however long
// nobody looked.
func TestAMessageDatedInTheFutureDoesNotMoveTheNextReadPastTheLast(t *testing.T) {
	f := newFake(t, line(map[string]any{"id": "a", "time": written.Unix() + 3600}))
	s, now, _ := newService(nil)
	sources := []config.NotificationSource{f.source("Home", "home")}
	s.Get(context.Background(), sources)
	*now = now.Add(10 * time.Minute)
	s.Get(context.Background(), sources)
	if got, want := f.requests()[1].URL.Query().Get("since"), fmt.Sprint(written.Unix()-30); got != want {
		t.Errorf("since=%s, want the time of the last read less the overlap, %s", got, want)
	}
}

func TestExpiredMessagesAreLeftOut(t *testing.T) {
	at := written.Unix()
	f := newFake(t, line(map[string]any{"id": "a", "time": at, "expires": at + 10, "title": "A"})+line(map[string]any{"id": "b", "time": at, "title": "B"}))
	s, now, _ := newService(nil)
	sources := []config.NotificationSource{f.source("Home", "home")}
	if got := s.Get(context.Background(), sources); titles(got) != "B, A" {
		t.Fatalf("got %s, want both, the later arrival first", titles(got))
	}
	*now = now.Add(10 * time.Second)
	if got := s.Get(context.Background(), sources); titles(got) != "B" {
		t.Errorf("got %s, want only the one that has not expired", titles(got))
	}
}

func TestSourcesOfTheSameTopicsShareOneRead(t *testing.T) {
	f := newFake(t, line(map[string]any{"id": "a", "time": 1000}))
	s, _, _ := newService(map[string]string{"T": "tk_secret"})
	one, other := f.source("One", "home"), f.source("Other", "home")
	one.Audiences = config.AudienceList{{"admin"}}
	if got := s.Get(context.Background(), []config.NotificationSource{one, other}); titles(got) != "One" || states(got) != "One ok, Other ok" {
		t.Errorf("got %s (%s), want the message once", titles(got), states(got))
	}
	if got := s.Get(context.Background(), []config.NotificationSource{other}); titles(got) != "Other" {
		t.Errorf("got %s, want the viewer's own source's name", titles(got))
	}
	if n := len(f.requests()); n != 1 {
		t.Errorf("%d reads, want 1", n)
	}
	// Another login may read other messages.
	other.Token = &config.Secret{Env: "T"}
	s.Get(context.Background(), []config.NotificationSource{other})
	if n := len(f.requests()); n != 2 {
		t.Errorf("%d reads, want one more with the token", n)
	}
}

func TestLogin(t *testing.T) {
	f := newFake(t, "")
	s, _, _ := newService(map[string]string{"T": "tk_secret", "U": "porch", "P": "pa55"})
	token, login := f.source("Token", "a"), f.source("Login", "b")
	token.Token = &config.Secret{Env: "T"}
	login.Username, login.Password = &config.Secret{Env: "U"}, &config.Secret{Env: "P"}
	s.Get(context.Background(), []config.NotificationSource{token})
	s.Get(context.Background(), []config.NotificationSource{login})
	if got := f.requests()[0].Header.Get("Authorization"); got != "Bearer tk_secret" {
		t.Errorf("token: %q", got)
	}
	if user, password, _ := f.requests()[1].BasicAuth(); user != "porch" || password != "pa55" {
		t.Errorf("login: %q %q", user, password)
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	elsewhere := newFake(t, line(map[string]any{"id": "a", "time": 1000}))
	f := newFake(t, "")
	f.header.Set("Location", elsewhere.URL)
	f.answer(http.StatusFound, "")
	s, _, _ := newService(nil)
	if got := s.Get(context.Background(), []config.NotificationSource{f.source("Home", "home")}); states(got) != "Home unavailable" {
		t.Errorf("got %s", states(got))
	}
	if len(elsewhere.requests()) != 0 {
		t.Error("the redirect was followed")
	}
}

func TestNothingPrivateIsLoggedOrAnswered(t *testing.T) {
	refusing := newFake(t, `{"code":40301,"error":"s3cret-body"}`)
	refusing.answer(http.StatusForbidden, refusing.body)
	garbled := newFake(t, `{"event":"message","message":"s3cret-body`)
	redirecting := newFake(t, "")
	redirecting.header.Set("Location", "https://auth.example.com/x/s3cret-topic/%zz")
	redirecting.answer(http.StatusFound, "")
	gone := newFake(t, "")
	gone.Close()
	s, _, logs := newService(map[string]string{"T": "s3cret-token"})
	var sources []config.NotificationSource
	for i, f := range []*fakeNtfy{refusing, garbled, redirecting, gone} {
		src := f.source(fmt.Sprintf("Source %d", i), "s3cret-topic")
		src.Token, src.SkipTLSVerify = &config.Secret{Env: "T"}, true
		sources = append(sources, src)
	}
	unset := refusing.source("Source 4", "s3cret-topic")
	unset.Token = &config.Secret{Env: "UNSET_TOKEN"}
	got := s.Get(context.Background(), append(sources, unset))
	if states(got) != "Source 0 unavailable, Source 1 unavailable, Source 2 unavailable, Source 3 unavailable, Source 4 unavailable" {
		t.Errorf("states: %s", states(got))
	}
	answer, _ := json.Marshal(got)
	for _, private := range []string{"s3cret", refusing.URL, garbled.URL, "since="} {
		if strings.Contains(logs.String(), private) || strings.Contains(string(answer), private) {
			t.Errorf("%q got out:\n%s\n%s", private, logs, answer)
		}
	}
	for _, why := range []string{"403 Forbidden", "not ntfy's", "connection refused", "UNSET_TOKEN"} {
		if !strings.Contains(logs.String(), why) {
			t.Errorf("the log does not say %q:\n%s", why, logs)
		}
	}
}

func TestTheLogSaysWhyThereWasNoAnswer(t *testing.T) {
	hang := make(chan struct{})
	for _, tc := range []struct {
		name, want string
		serve      http.HandlerFunc
	}{
		{"too slow", "no answer within", func(http.ResponseWriter, *http.Request) { <-hang }},
		{"not HTTP", "not valid HTTP", func(w http.ResponseWriter, _ *http.Request) {
			c, _, _ := http.NewResponseController(w).Hijack()
			_, _ = c.Write([]byte("s3cret-body\r\n\r\n"))
			c.Close()
		}},
		{"broken off", "broke off", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			_, _ = w.Write([]byte("s3cret-body"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.serve)
			t.Cleanup(srv.Close)
			if tc.name == "too slow" {
				t.Cleanup(func() { close(hang) }) // before Close, which waits for the request
			}
			s, _, logs := newService(nil)
			s.clients = appclient.New(config.SecretSource{}, 300*time.Millisecond)
			s.Get(context.Background(), []config.NotificationSource{{Name: "Home", URL: config.URL(srv.URL), Topics: config.Topics{"a"}}})
			if !strings.Contains(logs.String(), tc.want) || strings.Contains(logs.String(), "s3cret") {
				t.Errorf("log: %s, want %q", logs, tc.want)
			}
		})
	}
}

func TestASlowSourceIsPendingAndHoldsUpNoOther(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		_, _ = w.Write([]byte(line(map[string]any{"id": "s", "time": 2000, "title": "Slow"})))
	}))
	t.Cleanup(slow.Close)
	f := newFake(t, line(map[string]any{"id": "a", "time": 1000, "title": "A"}))
	s, _, _ := newService(nil)
	s.wait = 200 * time.Millisecond
	sources := []config.NotificationSource{{Name: "Slow", URL: config.URL(slow.URL), Topics: config.Topics{"x"}}, f.source("Home", "home")}
	if got := s.Get(context.Background(), sources); titles(got) != "A" || states(got) != "Slow pending, Home ok" {
		t.Errorf("got %s (%s)", titles(got), states(got))
	}
	close(release)
	s.store.Settle()
	if got := s.Get(context.Background(), sources); titles(got) != "Slow, A" || states(got) != "Slow ok, Home ok" {
		t.Errorf("after the read: %s (%s)", titles(got), states(got))
	}
}
