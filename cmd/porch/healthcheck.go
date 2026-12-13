package main

import (
	"fmt"
	"net"
	"net/http"
	"time"
)

// healthcheck asks the local server for /healthz. The image has no shell or curl, so the
// container's HEALTHCHECK runs the binary itself.
func healthcheck(listen string) error {
	if err := probe(listen); err != nil {
		return fmt.Errorf("unhealthy: %w", err)
	}
	return nil
}

func probe(listen string) error {
	url, err := healthcheckURL(listen)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", url, res.Status)
	}
	return nil
}

// healthcheckURL turns a listen address into the URL to probe: an empty or unspecified host
// (":7672", "0.0.0.0:7672", "[::]:7672") is reached over loopback.
func healthcheckURL(listen string) (string, error) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", fmt.Errorf("listen address %q: %w", listen, err)
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/healthz", nil
}
