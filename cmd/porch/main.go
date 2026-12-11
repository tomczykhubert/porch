// Command porch serves the Porch start page.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tomczykhubert/porch/internal/assets"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/server"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: porch [flags] [serve|validate|schema|healthcheck]\n\n"+
			"  serve        run the server (default)\n"+
			"  validate     check the config file and print every problem found\n"+
			"  schema       print the JSON Schema of the config file\n"+
			"  healthcheck  exit 0 if the server on -listen answers /healthz (for container health checks)\n\nFlags:\n")
		flag.PrintDefaults()
	}
	listen := flag.String("listen", envOr("PORCH_LISTEN", ":8080"), "address to listen on (env PORCH_LISTEN)")
	configPath := flag.String("config", envOr("PORCH_CONFIG", "/config/porch.yaml"), "config file (env PORCH_CONFIG)")
	flag.Parse()

	switch cmd := flag.Arg(0); cmd {
	case "", "serve":
		logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
		cfg, err := loadConfig(*configPath, logger)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := run(*listen, cfg, logger); err != nil {
			logger.Error("exit", "err", err)
			os.Exit(1)
		}
	case "validate":
		if _, err := config.Load(*configPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("%s: OK\n", *configPath)
	case "schema":
		_, _ = os.Stdout.Write(config.SchemaJSON())
	case "healthcheck":
		if err := healthcheck(*listen); err != nil {
			fmt.Fprintln(os.Stderr, "unhealthy:", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		flag.Usage()
		os.Exit(2)
	}
}

// healthcheck asks the local server for /healthz. The image has no shell or curl, so the
// container's HEALTHCHECK runs the binary itself.
func healthcheck(listen string) error {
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
// (":8080", "0.0.0.0:8080", "[::]:8080") is reached over loopback.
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

// loadConfig reads the config file. A missing file is not an error: Porch starts with an empty
// page so a first run shows something; an invalid file is, so a typo never goes unnoticed.
func loadConfig(path string, logger *slog.Logger) (*config.Config, error) {
	cfg, err := config.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		logger.Warn("no config file, starting with an empty page", "path", path)
		return config.Default(), nil
	}
	return cfg, err
}

func run(listen string, cfg *config.Config, logger *slog.Logger) error {
	srv := &http.Server{
		Addr:              listen,
		Handler:           server.New(server.Options{Version: version, Config: cfg, Assets: assets.FS(), Logger: logger}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errc := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", listen, "version", version)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
