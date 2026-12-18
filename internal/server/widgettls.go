package server

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/widgets"
)

// clientFor returns the HTTP client a widget's fetch uses, by its TLS options
// (docs/widgets/README.md#certificates): the shared client when it has none, else one of its own that also
// trusts its CA, or checks no certificate. done releases a client of its own after the fetch.
func (s *Widgets) clientFor(cw config.Widget) (client *http.Client, done func(), err error) {
	opts := cw.TLS()
	if opts.CA == nil && !opts.SkipVerify {
		return s.client, func() {}, nil
	}
	// InsecureSkipVerify only when the deployer set skip_tls_verify, which usable logs.
	tlsConfig := &tls.Config{InsecureSkipVerify: opts.SkipVerify}
	if opts.CA != nil {
		if tlsConfig.RootCAs, err = s.caPool(*opts.CA); err != nil {
			return nil, nil, err
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig
	client = &http.Client{Transport: transport, Timeout: widgets.Timeout}
	return client, transport.CloseIdleConnections, nil
}

// caPool is the system's trusted certificates plus the widget's CA, which must hold at least one
// certificate: a wrong file must not quietly trust nothing extra.
func (s *Widgets) caPool(ca config.Secret) (*x509.CertPool, error) {
	pem, err := ca.Resolve(s.secrets)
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
