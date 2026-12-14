package widgets

import (
	"context"
	"encoding/base64"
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
// fixed in the widget's code, or holds a value the config checked to be one path segment, and
// credentials go only in header, never in the URL: Go's errors print the URL.
func getJSON(ctx context.Context, client *http.Client, base, path string, header http.Header, out any) error {
	return getJSONQuery(ctx, client, base, path, nil, header, out)
}

// getJSONQuery is getJSON with a query, from the config or worked out at fetch time, each value of
// a key sent in its order. The errors still name the path alone: a query from the config is its
// text, as long as the config makes it, and one worked out changes on every fetch, while the path
// stays what the widget's code holds.
func getJSONQuery(ctx context.Context, client *http.Client, base, path string, query url.Values, header http.Header, out any) error {
	req, err := newRequest(ctx, http.MethodGet, base, path, query, nil, header)
	if err != nil {
		return err
	}
	return send(client, req, path, out)
}

// postJSON is getJSON for an API asked with POST and a JSON body, as Connect RPC is (Backrest): the
// body is a constant in the widget's code, sent as application/json.
func postJSON(ctx context.Context, client *http.Client, base, path, body string, header http.Header, out any) error {
	req, err := newRequest(ctx, http.MethodPost, base, path, nil, strings.NewReader(body), header)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return send(client, req, path, out)
}

// newRequest builds a widget's request to path at base, with the query and header given (the
// header copied, so the request may add to it). Its error names the method and path only.
func newRequest(ctx context.Context, method, base, path string, query url.Values, body io.Reader, header http.Header) (*http.Request, error) {
	address := strings.TrimSuffix(base, "/") + path
	if q := query.Encode(); q != "" {
		address += "?" + q
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, withoutURL(err))
	}
	if header != nil {
		req.Header = header.Clone()
	}
	return req, nil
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

// basicAuth is the header of HTTP basic authentication, for an app with a login of its own. It is
// built by hand because the request helper, not the widget, makes the request.
func basicAuth(username, password string) http.Header {
	credentials := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
	return http.Header{"Authorization": {"Basic " + credentials}}
}

// optionalLogin is basic auth when the config has a username and password, and no header at all
// without them: for an app whose own login may be off, as it often is behind an SSO proxy (AdGuard
// Home, Alertmanager, Backrest). The config sets both or neither.
func optionalLogin(secrets map[string]string) http.Header {
	if secrets["username"] == "" {
		return nil
	}
	return basicAuth(secrets["username"], secrets["password"])
}
