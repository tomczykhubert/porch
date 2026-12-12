package config

// The widgets a tile can carry, one struct per type: the keys each needs, decoded and validated like
// the rest of the file, with positions. The fetching is in internal/widgets.

// WidgetTypes lists the known widget types.
var WidgetTypes = []string{"immich", "proxmox"}

// ImmichWidget shows a photo library's size: photos, videos, and how full its disk is.
type ImmichWidget struct {
	Type   string `yaml:"type" required:"true" doc:"immich"`
	URL    URL    `yaml:"url" required:"true" doc:"Immich's address as the Porch server reaches it, e.g. http://immich:2283."`
	APIKey Secret `yaml:"api_key" required:"true" doc:"An API key of an admin account with the permissions server.statistics, server.storage and server.about."`
	// TLS options, the same on every widget type (see WidgetTLS).
	CA            *Secret `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate."`
	SkipTLSVerify bool    `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca."`
}

// ProxmoxWidget shows a Proxmox VE server or cluster: guests running of all, CPU and memory use.
type ProxmoxWidget struct {
	Type          string  `yaml:"type" required:"true" doc:"proxmox"`
	URL           URL     `yaml:"url" required:"true" doc:"Proxmox's address as the Porch server reaches it, e.g. https://pve.example.com:8006."`
	TokenID       Secret  `yaml:"token_id" required:"true" doc:"An API token's ID (user@realm!name) with the PVEAuditor role on /."`
	TokenSecret   Secret  `yaml:"token_secret" required:"true" doc:"The API token's secret."`
	CA            *Secret `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's: for a self-signed Proxmox, its /etc/pve/pve-root-ca.pem."`
	SkipTLSVerify bool    `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca."`
}

// Secrets lists the widget's secrets by name.
func (w ProxmoxWidget) Secrets() map[string]Secret {
	return map[string]Secret{"token_id": w.TokenID, "token_secret": w.TokenSecret}
}

// WidgetTLS is how a widget checks the app's certificate: also trusting CA, or not checking at
// all. Every widget type has the same two options.
type WidgetTLS struct {
	CA         *Secret
	SkipVerify bool
}

// Secrets lists the widget's secrets by name: the widget needs all of them, and they tell two
// widgets with different credentials apart.
func (w ImmichWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

// Secrets returns the secrets of whichever type the widget is.
func (w Widget) Secrets() map[string]Secret {
	switch {
	case w.Immich != nil:
		return w.Immich.Secrets()
	case w.Proxmox != nil:
		return w.Proxmox.Secrets()
	}
	return nil
}

// TLS returns the TLS options of whichever type the widget is.
func (w Widget) TLS() WidgetTLS {
	switch {
	case w.Immich != nil:
		return WidgetTLS{CA: w.Immich.CA, SkipVerify: w.Immich.SkipTLSVerify}
	case w.Proxmox != nil:
		return WidgetTLS{CA: w.Proxmox.CA, SkipVerify: w.Proxmox.SkipTLSVerify}
	}
	return WidgetTLS{}
}

// Address returns the app's address of whichever type the widget is.
func (w Widget) Address() string {
	switch {
	case w.Immich != nil:
		return string(w.Immich.URL)
	case w.Proxmox != nil:
		return string(w.Proxmox.URL)
	}
	return ""
}
