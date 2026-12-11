// Package api holds the data shapes the server sends to the client. TypeScript types are
// generated from this package (see tygo.yaml); run `make generate` after changing it.
package api

// BootData is embedded in every page as JSON and read by the client before it renders.
type BootData struct {
	// Version of the running server, e.g. "v0.1.0" or "dev".
	Version string `json:"version"`
	// Locale is the BCP 47 tag of the UI language, e.g. "en".
	Locale string `json:"locale"`
}
