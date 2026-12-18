package widgets

// Paperless-ngx's one answer the figures come from. The slash is part of the path: without it
// Django redirects, which Porch never follows.
const paperlessStatistics = "/api/statistics/"

// paperless reads Paperless-ngx's statistics. The counts follow the token's user: their own
// documents, those without an owner and those shared with them, or everyone's for a superuser (and,
// from 3.0, a user allowed to see global statistics). The token goes after "Token " in
// Authorization, and a wrong one answers 401. The inbox count is null where the token's user sees
// no inbox tag, which fails a tile that shows it: it is on the menu but not among the defaults.
// What each count means, and the oldest versions that have it: docs/widgets/paperless.md.
var paperless = recipe{
	name:      "paperless",
	keyHeader: "Authorization",
	keyPrefix: "Token ",
	fields: map[string]recipeField{
		// Documents the user may see.
		"documents": {path: paperlessStatistics, value: []string{"documents_total"}, label: "widget.paperless.documents", unit: Count},
		// Documents carrying an inbox tag: waiting to be sorted.
		"inbox": {path: paperlessStatistics, value: []string{"documents_inbox"}, label: "widget.paperless.inbox", unit: Count, warn: moreThan(0)},
		// Characters of text in the documents.
		"characters": {path: paperlessStatistics, value: []string{"character_count"}, label: "widget.paperless.characters", unit: Count},
		// Tags the user may see.
		"tags": {path: paperlessStatistics, value: []string{"tag_count"}, label: "widget.paperless.tags", unit: Count},
		// Correspondents the user may see.
		"correspondents": {path: paperlessStatistics, value: []string{"correspondent_count"}, label: "widget.paperless.correspondents", unit: Count},
		// Document types the user may see.
		"document_types": {path: paperlessStatistics, value: []string{"document_type_count"}, label: "widget.paperless.document_types", unit: Count},
		// Storage paths the user may see.
		"storage_paths": {path: paperlessStatistics, value: []string{"storage_path_count"}, label: "widget.paperless.storage_paths", unit: Count},
	},
}
