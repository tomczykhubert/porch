package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ntfyWritten is the time the messages in the test data are written around.
const ntfyWritten = 1797120600

// ntfyProtected is the topic that needs a token, as with ntfy's access control.
const ntfyProtected = "servers"

// NewNtfy answers GET /ntfy/<topics>/json?poll=1&since=all|<Unix time> like ntfy, from the messages
// under dir (internal/notifications/testdata). It moves their times by as long as has passed since
// they were written, so they stay as old as they are and never expire.
func NewNtfy(dir, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ntfy/{topics}/json", func(w http.ResponseWriter, r *http.Request) {
		topics := strings.Split(r.PathValue("topics"), ",")
		if slices.Contains(topics, ntfyProtected) && r.Header.Get("Authorization") != "Bearer "+token {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":40301,"http":403,"error":"forbidden","link":"https://ntfy.sh/docs/publish/#authentication"}` + "\n"))
			return
		}
		var since int64
		if s := r.URL.Query().Get("since"); s != "all" {
			var err error
			if since, err = strconv.ParseInt(s, 10, 64); err != nil {
				http.Error(w, "the stand-in reads since=all or a Unix time", http.StatusBadRequest)
				return
			}
		}
		serveNtfyMessages(w, filepath.Join(dir, "messages.ndjson"), topics, since)
	})
	return mux
}

func serveNtfyMessages(w http.ResponseWriter, path string, topics []string, since int64) {
	body, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	moved := time.Now().Unix() - ntfyWritten
	for line := range bytes.Lines(body) {
		var m map[string]any
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.UseNumber() // keeps the times whole numbers
		if err := decoder.Decode(&m); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for _, key := range []string{"time", "expires"} {
			if at, ok := m[key].(json.Number); ok {
				n, _ := at.Int64()
				m[key] = n + moved
			}
		}
		if slices.Contains(topics, m["topic"].(string)) && m["time"].(int64) >= since {
			_ = json.NewEncoder(w).Encode(m)
		}
	}
}
