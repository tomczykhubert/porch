package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// maxAnswer caps how much of an app's answer is read: a widget reads a few counts, and an app (or
// whatever answers at its address) must not make the server hold an unbounded body.
const maxAnswer = 1 << 20 // 1 MiB

// getJSON asks the app at base for path and decodes its JSON answer into out (a pointer). path is
// fixed in the widget's code, and credentials go only in header, never in the URL: Go's errors
// print the URL.
func getJSON(ctx context.Context, client *http.Client, base, path string, header http.Header, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+path, nil)
	if err != nil {
		return fmt.Errorf("GET %s: %w", path, withoutURL(err))
	}
	if header != nil {
		req.Header = header.Clone()
	}
	return send(client, req, path, out)
}

// send does a widget's request and decodes the answer: no redirect followed, any status but 200
// an error naming the status code and Go's text for it (never the body or the app's own reason
// phrase), at most maxAnswer bytes read. Its errors name the method and path only, never the
// address.
func send(client *http.Client, req *http.Request, path string, out any) error {
	where := req.Method + " " + path
	res, err := withoutRedirects(client).Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", where, withoutURL(err))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %d %s", where, res.StatusCode, http.StatusText(res.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return fmt.Errorf("%s: %w", where, err)
	}
	if len(body) > maxAnswer {
		return fmt.Errorf("%s: the answer is over 1 MiB", where)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("%s: %w", where, err)
	}
	return nil
}

// withoutRedirects returns a copy of client that never follows a redirect, sharing its transport
// and connections: Go would carry custom headers such as Immich's x-api-key to a new host, and an
// address behind the forward-auth proxy redirects to its login. A redirect then is an answer that
// is not 200.
func withoutRedirects(client *http.Client) *http.Client {
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

// withoutURL drops the URL that a *url.Error prints, keeping the error inside it, which still names
// the host:port of a network error or the names of a certificate.
func withoutURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}
