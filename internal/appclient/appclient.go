// Package appclient is how Porch's server asks the apps of the config for data: an HTTP client with
// an app's TLS options, and the rules that keep credentials and addresses out of other hosts and
// errors. Widgets and notifications share it.
package appclient

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
)

// Clients makes the client for each app. Use New.
type Clients struct {
	shared  *http.Client
	secrets config.SecretSource
}

// New: timeout is for a whole request, its answer included. A CA is read from secrets.
func New(secrets config.SecretSource, timeout time.Duration) *Clients {
	return &Clients{shared: &http.Client{Timeout: timeout}, secrets: secrets}
}

// For returns the shared client for an app without TLS options, else one of its own that also
// trusts its CA or checks no certificate (docs/widgets/README.md#certificates). done releases a
// client of its own after the fetch.
func (c *Clients) For(opts config.TLSOptions) (client *http.Client, done func(), err error) {
	if opts.CA == nil && !opts.SkipVerify {
		return c.shared, func() {}, nil
	}
	// InsecureSkipVerify only when the deployer set skip_tls_verify, which the caller logs.
	tlsConfig := &tls.Config{InsecureSkipVerify: opts.SkipVerify}
	if opts.CA != nil {
		if tlsConfig.RootCAs, err = c.CAPool(*opts.CA); err != nil {
			return nil, nil, err
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig
	client = &http.Client{Transport: transport, Timeout: c.shared.Timeout}
	return client, transport.CloseIdleConnections, nil
}

// CAPool is the system's trusted certificates plus the app's CA. The CA must hold a certificate: a
// wrong file must not quietly trust nothing extra.
func (c *Clients) CAPool(ca config.Secret) (*x509.CertPool, error) {
	pem, err := ca.Resolve(c.secrets)
	if err != nil {
		return nil, fmt.Errorf("ca: %w", err)
	}
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM([]byte(pem.Value())) {
		return nil, errors.New("ca: no PEM certificate in it")
	}
	return pool, nil
}

// WithoutRedirects copies client, sharing its transport, and follows no redirect: Go would carry a
// custom header such as an API key to the new host, and an address behind a forward-auth proxy
// redirects to its login.
func WithoutRedirects(client *http.Client) *http.Client {
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

// WithoutURL drops the URL that a *url.Error prints. The error inside still names the host and port
// of a network error.
func WithoutURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}

// BasicAuth is built by hand because the credentials are ready before the request is.
func BasicAuth(username, password string) http.Header {
	credentials := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
	return http.Header{"Authorization": {"Basic " + credentials}}
}
