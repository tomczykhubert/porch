package widgets

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/tomczykhubert/porch/internal/appclient"
)

// maxAnswer caps how much of an answer is read, so no app can fill the server's memory.
const maxAnswer = 1 << 20 // 1 MiB

// getJSON decodes the JSON answer to GET path at base into out. path goes into errors, so it is
// fixed in code or checked by the config. Credentials go only in header: Go's errors print the URL.
func getJSON(ctx context.Context, client *http.Client, base, path string, header http.Header, out any) error {
	return getJSONQuery(ctx, client, base, path, nil, header, out)
}

// getJSONQuery is getJSON with a query. Its errors still name the path alone: a query may be the
// config's text, or change on every fetch.
func getJSONQuery(ctx context.Context, client *http.Client, base, path string, query url.Values, header http.Header, out any) error {
	req, err := newRequest(ctx, http.MethodGet, base, path, query, nil, header)
	if err != nil {
		return err
	}
	return send(client, req, path, out)
}

// postJSON is getJSON for an API asked with POST and a JSON body, as Connect RPC is (Backrest).
func postJSON(ctx context.Context, client *http.Client, base, path, body string, header http.Header, out any) error {
	req, err := newRequest(ctx, http.MethodPost, base, path, nil, strings.NewReader(body), header)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return send(client, req, path, out)
}

// newRequest copies header, so the request may add to it. Its error names the method and path only.
func newRequest(ctx context.Context, method, base, path string, query url.Values, body io.Reader, header http.Header) (*http.Request, error) {
	address := strings.TrimSuffix(base, "/") + path
	if q := query.Encode(); q != "" {
		address += "?" + q
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, appclient.WithoutURL(err))
	}
	if header != nil {
		req.Header = header.Clone()
	}
	return req, nil
}

// send follows no redirect, takes any status but 200 as an error and reads at most maxAnswer bytes.
// Its errors name the method, path and status code, never the body or the address.
func send(client *http.Client, req *http.Request, path string, out any) error {
	where := req.Method + " " + path
	res, err := appclient.WithoutRedirects(client).Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", where, appclient.WithoutURL(err))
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

// optionalLogin is basic auth when the config has a username, and no header without one: an app's
// own login is often off behind an SSO proxy. The config sets username and password, or neither.
func optionalLogin(secrets map[string]string) http.Header {
	if secrets["username"] == "" {
		return nil
	}
	return appclient.BasicAuth(secrets["username"], secrets["password"])
}
