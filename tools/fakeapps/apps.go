package main

import (
	"net/http"
	"os"
	"path/filepath"
)

// immichFiles maps a variant and an Immich API path to its recorded answer in the test data.
var immichFiles = map[string]map[string]string{
	"ok":   {"/api/server/statistics": "statistics.json", "/api/server/storage": "storage.json"},
	"full": {"/api/server/statistics": "statistics.json", "/api/server/storage": "storage-full.json"},
}

// New answers like Immich, from the recorded answers under dir (internal/widgets/testdata):
// /ok/... as recorded, /full/... with a disk past the widget's threshold, /down/... with 500, and
// 401 to a request without key.
func New(dir, key string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /down/", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	})
	for variant, files := range immichFiles {
		mux.HandleFunc("GET /"+variant+"/", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("x-api-key") != key {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"message":"Invalid API key"}`))
				return
			}
			file, ok := files[r.URL.Path[len(variant)+1:]]
			if !ok {
				http.NotFound(w, r)
				return
			}
			body, err := os.ReadFile(filepath.Join(dir, "immich", file))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
		})
	}
	return mux
}
