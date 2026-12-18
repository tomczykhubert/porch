package widgets

// The slash is part of the path: without it Django redirects, which Porch never follows.
const paperlessStatistics = "/api/statistics/"

// paperless reads Paperless-ngx's statistics, which count what the token's user may see. The inbox
// count is null where that user sees no inbox tag, which fails a tile that shows it, so it is not
// among the defaults. What each count means, and the oldest versions that have it:
// docs/widgets/paperless.md.
var paperless = recipe{
	name:      "paperless",
	keyHeader: "Authorization",
	keyPrefix: "Token ",
	fields: map[string]recipeField{
		"documents": {path: paperlessStatistics, value: []string{"documents_total"}, label: "widget.paperless.documents", unit: Count},
		// Documents carrying an inbox tag: waiting to be sorted.
		"inbox":          {path: paperlessStatistics, value: []string{"documents_inbox"}, label: "widget.paperless.inbox", unit: Count, warn: moreThan(0)},
		"characters":     {path: paperlessStatistics, value: []string{"character_count"}, label: "widget.paperless.characters", unit: Count},
		"tags":           {path: paperlessStatistics, value: []string{"tag_count"}, label: "widget.paperless.tags", unit: Count},
		"correspondents": {path: paperlessStatistics, value: []string{"correspondent_count"}, label: "widget.paperless.correspondents", unit: Count},
		"document_types": {path: paperlessStatistics, value: []string{"document_type_count"}, label: "widget.paperless.document_types", unit: Count},
		"storage_paths":  {path: paperlessStatistics, value: []string{"storage_path_count"}, label: "widget.paperless.storage_paths", unit: Count},
	},
}
