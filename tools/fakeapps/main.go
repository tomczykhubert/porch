// Command fakeapps answers like the apps Porch's widgets read, from the answers in
// internal/widgets/testdata, and like ntfy, from the messages in internal/notifications/testdata,
// for `make dev`, the end-to-end tests, the speed measurement and the screenshots. It is not part of
// the product.
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:18090", "address to listen on")
	dir := flag.String("dir", "internal/widgets/testdata", "the recorded answers")
	ntfyDir := flag.String("ntfy-dir", "internal/notifications/testdata", "the messages ntfy keeps")
	key := flag.String("key", "test-key", "the API key (Immich, Seerr, Sonarr, Radarr, Bazarr, Cleanuparr, qBittorrent, Aurral, SparkyFitness, Sure), Paperless-ngx's and ntfy's token and the token secret (Proxmox VE and Backup Server) the fake apps accept")
	flag.Parse()
	mux := http.NewServeMux()
	mux.Handle("/", New(*dir, *key))
	mux.Handle("/ntfy/", NewNtfy(*ntfyDir, *key))
	srv := &http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintln(os.Stderr, "fakeapps:", err)
		os.Exit(1)
	}
}
