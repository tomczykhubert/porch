// Command porch serves the Porch start page.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/tomczykhubert/porch/internal/assets"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/icons"
	"github.com/tomczykhubert/porch/internal/notifications"
	"github.com/tomczykhubert/porch/internal/server"
	"github.com/tomczykhubert/porch/internal/status"
	"github.com/tomczykhubert/porch/internal/weather"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Usage: porch [flags] [command]

Commands:
  serve        run the server (default)
  validate     check the config file and print every problem found
  schema       print the JSON Schema of the config file
  healthcheck  exit 0 if the server on -listen answers /healthz (for container health checks)

Flags:
`

type options struct {
	listen     string
	configPath string
}

func main() {
	opts := parseFlags()
	os.Exit(runCommand(flag.Arg(0), opts))
}

// defaultListen is 7672: the common ports are taken by other apps, and the first `compose up`
// would fail. The Dockerfile and the examples repeat it, and a test keeps them equal.
const defaultListen = ":7672"

func parseFlags() options {
	var o options
	flag.StringVar(&o.listen, "listen", envOr("PORCH_LISTEN", defaultListen), "address to listen on (env PORCH_LISTEN)")
	flag.StringVar(&o.configPath, "config", envOr("PORCH_CONFIG", "/config/porch.yaml"), "config file (env PORCH_CONFIG)")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), usage)
		flag.PrintDefaults()
	}
	flag.Parse()
	return o
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

// runCommand is the one place that reports a command's error.
func runCommand(name string, opts options) int {
	var err error
	switch name {
	case "", "serve":
		err = serve(opts)
	case "validate":
		err = validate(opts.configPath)
	case "schema":
		_, err = os.Stdout.Write(config.SchemaJSON())
	case "healthcheck":
		err = healthcheck(opts.listen)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", name)
		flag.Usage()
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// serve follows config changes until SIGINT or SIGTERM. An invalid config file stops it before it
// listens.
func serve(opts options) error {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	store := &config.Store{}
	watcher := &config.Watcher{Path: opts.configPath, Store: store, Logger: logger}
	if err := watcher.Load(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go watcher.Run(ctx)

	iconDir := icons.Dir(filepath.Join(filepath.Dir(opts.configPath), "icons"))
	handler := server.New(server.Options{
		Version:       version,
		Config:        store,
		Icons:         iconDir,
		Weather:       weather.New(weather.DefaultURL, logger),
		Status:        status.New(),
		Widgets:       server.NewWidgets(config.OS, logger),
		Notifications: notifications.New(config.OS, logger),
		Assets:        assets.FS(),
		Logger:        logger,
	})
	return listenAndServe(ctx, opts.listen, handler, logger)
}

// listenAndServe serves until ctx ends, then gives in-flight requests a moment to finish.
func listenAndServe(ctx context.Context, listen string, handler http.Handler, logger *slog.Logger) error {
	srv := &http.Server{Addr: listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", listen, "version", version)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err // could not listen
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

// validate prints every problem in the config file, or that it is fine.
func validate(path string) error {
	if _, err := config.Load(path); err != nil {
		return err
	}
	fmt.Printf("%s: OK\n", path)
	return nil
}
