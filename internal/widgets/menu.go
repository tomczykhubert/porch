package widgets

import (
	"bytes"
	"context"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/tomczykhubert/porch/internal/config"
)

// NewMenu returns the figures of a widget's menu that its tile doesn't show, for the preview pane
// (docs/development/decisions/widgets.md); ok is false when there are none.
func NewMenu(w config.Widget) (Widget, bool) {
	var m restOfMenu
	for _, name := range w.MoreFields() {
		one, ok := newWidget(w, []string{name})
		if !ok {
			return nil, false
		}
		m = append(m, one)
	}
	return m, len(m) > 0
}

// restOfMenu fetches each figure as a tile showing it alone would, so it lists a figure exactly when
// such a tile would show it: one that some installations can't answer is left out, never shown as
// 0. Each widget keeps its one strict reading of its app, instead of a second, tolerant one. The
// figures share their answers, so a request that several of them need is made once.
type restOfMenu []Widget

// Fetch fails only when every figure fails, with the first one's error.
func (m restOfMenu) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	client = withSharedAnswers(client)
	fields := make([][]Field, len(m))
	errs := make([]error, len(m))
	var wg sync.WaitGroup
	for i, w := range m {
		wg.Go(func() { fields[i], errs[i] = w.Fetch(ctx, client, secrets) })
	}
	wg.Wait()
	var out []Field
	for i := range m {
		if errs[i] == nil {
			out = append(out, fields[i]...)
		}
	}
	if len(out) == 0 {
		return nil, errs[0]
	}
	return out, nil
}

// Placeholder is the Widget interface's; the server reads only the tiles' placeholders.
func (m restOfMenu) Placeholder() []Field {
	var out []Field
	for _, w := range m {
		out = append(out, w.Placeholder()...)
	}
	return out
}

// withSharedAnswers copies client so that alike requests through it (method, address, headers and
// body) get one answer: the first is sent, the others wait for it.
func withSharedAnswers(client *http.Client) *http.Client {
	c := *client
	next := c.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	c.Transport = &sharedAnswers{next: next, calls: map[string]*sharedCall{}}
	return &c
}

type sharedAnswers struct {
	next  http.RoundTripper
	mu    sync.Mutex
	calls map[string]*sharedCall
}

// sharedCall is one answer, read up to one byte past maxAnswer, so send still refuses a larger one.
type sharedCall struct {
	done   chan struct{} // closed once the answer is read
	status int
	header http.Header
	body   []byte
	err    error
}

func (s *sharedAnswers) RoundTrip(req *http.Request) (*http.Response, error) {
	key, ok := requestKey(req)
	if !ok {
		return s.next.RoundTrip(req)
	}
	s.mu.Lock()
	call, sent := s.calls[key]
	if !sent {
		call = &sharedCall{done: make(chan struct{})}
		s.calls[key] = call
	}
	s.mu.Unlock()
	if sent {
		if req.Body != nil {
			_ = req.Body.Close() // a RoundTripper closes the body it is given
		}
		select {
		case <-call.done:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	} else {
		call.send(s.next, req)
		close(call.done)
	}
	if call.err != nil {
		return nil, call.err
	}
	return &http.Response{
		Status: http.StatusText(call.status), StatusCode: call.status, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: call.header.Clone(), Body: io.NopCloser(bytes.NewReader(call.body)),
		ContentLength: int64(len(call.body)), Request: req,
	}, nil
}

func (c *sharedCall) send(next http.RoundTripper, req *http.Request) {
	res, err := next.RoundTrip(req)
	if err != nil {
		c.err = err
		return
	}
	defer res.Body.Close()
	c.status, c.header = res.StatusCode, res.Header
	c.body, c.err = io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
}

// requestKey is false for a body that can't be read twice: such a request is not shared. It names
// the headers too, so requests alike but for their credentials are never shared; it stays in memory
// for one fetch and is never logged.
func requestKey(req *http.Request) (string, bool) {
	var key strings.Builder
	key.WriteString(req.Method + " " + req.URL.String() + "\n")
	for _, name := range slices.Sorted(maps.Keys(req.Header)) {
		key.WriteString(name + ": " + strings.Join(req.Header[name], ", ") + "\n")
	}
	if req.Body == nil || req.Body == http.NoBody {
		return key.String(), true
	}
	if req.GetBody == nil {
		return "", false
	}
	body, err := req.GetBody()
	if err != nil {
		return "", false
	}
	defer body.Close()
	b, err := io.ReadAll(body)
	return key.String() + "\n" + string(b), err == nil
}
