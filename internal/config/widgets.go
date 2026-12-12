package config

// The widgets a tile can carry, one struct per type: the keys each needs, decoded and validated like
// the rest of the file, with positions. The fetching is in internal/widgets.

// WidgetTypes lists the known widget types.
var WidgetTypes = []string{"immich"}

// ImmichWidget shows a photo library's size: photos, videos, and how full its disk is.
type ImmichWidget struct {
	Type   string `yaml:"type" required:"true" doc:"immich"`
	URL    URL    `yaml:"url" required:"true" doc:"Immich's address as the Porch server reaches it, e.g. http://immich:2283."`
	APIKey Secret `yaml:"api_key" required:"true" doc:"An API key of an admin account with the permissions server.statistics, server.storage and server.about."`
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
	}
	return nil
}

// Address returns the app's address of whichever type the widget is.
func (w Widget) Address() string {
	switch {
	case w.Immich != nil:
		return string(w.Immich.URL)
	}
	return ""
}
