// Command fakeapps answers like the apps Porch's widgets read (Immich, Proxmox, AdGuard Home,
// Alertmanager, Proxmox Backup Server, Backrest, Jellyfin, Seerr, Sonarr, Radarr, Bazarr,
// Cleanuparr, Paperless-ngx, SparkyFitness), from the answers in internal/widgets/testdata, for
// `make dev`, the end-to-end tests, the speed measurement and the screenshots. It is not part of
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
	key := flag.String("key", "test-key", "the API key (Immich, Seerr, Sonarr, Radarr, Bazarr, Cleanuparr, SparkyFitness), Paperless-ngx's token and the token secret (Proxmox VE and Backup Server) the fake apps accept")
	flag.Parse()
	srv := &http.Server{Addr: *listen, Handler: New(*dir, *key), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintln(os.Stderr, "fakeapps:", err)
		os.Exit(1)
	}
}
