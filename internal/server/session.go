package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/viewer"
)

// sessionHandler serves GET /api/session, which asks the proxy "is the session still there, and
// whose is it?" (docs/development/decisions/session-and-instant-load.md). It is never stored, so
// every answer is the proxy's current one.
func sessionHandler(store *config.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(api.Session{User: sessionID(viewer.User(r, store.Current()))})
	}
}

// sessionID names a user without revealing the name: the page only compares ids, and it sits in
// the browser's cache.
func sessionID(user string) string {
	sum := sha256.Sum256([]byte("porch-user:" + user))
	return hex.EncodeToString(sum[:8])
}
