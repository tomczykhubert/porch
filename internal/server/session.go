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

// sessionHandler serves GET /api/session, which the page asks on load and on every return to the
// tab (docs/development/decisions/session-and-instant-load.md). Behind the proxy it is the question "is the
// session still there, and whose is it?": a redirect, a 401 or a 403 from the proxy means gone,
// another user means another account in the same browser. It is never stored, so every answer is
// the proxy's current one.
func sessionHandler(store *config.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(api.Session{User: sessionID(viewer.User(r, store.Current()))})
	}
}

// sessionID names a user without revealing the name: the page only compares ids, and the name
// need not be in a page that sits in the browser's cache.
func sessionID(user string) string {
	sum := sha256.Sum256([]byte("porch-user:" + user))
	return hex.EncodeToString(sum[:8])
}
