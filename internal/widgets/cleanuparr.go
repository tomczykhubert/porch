package widgets

// Cleanuparr's one answer the figures come from. The window is sent every time, even though 168 is
// Cleanuparr's default: a change of that default would then change what the figures and their
// labels ("…, 7 days") mean. It is a constant in the path, as a window set in the config would be
// a path built at fetch time, which a recipe does not have.
const cleanuparrStats = "/api/v2/stats?hours=168"

// cleanuparr reads what Cleanuparr did in the last 7 days (a rolling window, not calendar days).
// The key is Cleanuparr's one API key, the admin's, with full rights; it goes in X-Api-Key and
// nowhere else: Cleanuparr needs nothing more, and a key in the query ends up in logs. A wrong key
// or none, an Authorization header alone included, is 401 with an empty body. Cleanuparr's setting
// that skips authentication for local addresses does not matter here, as the key is always sent.
// Only totals are read: the breakdowns leave out every key whose count is 0. Nothing warns, as each
// figure counts what Cleanuparr did by itself.
// What each figure counts, and the oldest version that has them: docs/widgets/cleanuparr.md.
var cleanuparr = recipe{
	name:      "cleanuparr",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		// Downloads removed from the queues of Sonarr, Radarr and the other *arr apps, for any reason,
		// malware included.
		"removed": {path: cleanuparrStats, value: []string{"removals", "total"}, label: "widget.cleanuparr.removed", unit: Count},
		// Strikes issued: a download can get several before it is removed, so this is not a number of
		// downloads.
		"strikes": {path: cleanuparrStats, value: []string{"strikes", "total"}, label: "widget.cleanuparr.strikes", unit: Count},
		// Downloads that recovered and had their strikes reset: one for each download and kind of strike,
		// however many strikes it cleared. Not part of "strikes".
		"recovered": {path: cleanuparrStats, value: []string{"strikes", "recovered"}, label: "widget.cleanuparr.recovered", unit: Count},
		// Downloads removed after reaching their seeding goal: finished, not failed, so not in "removed".
		"cleaned": {path: cleanuparrStats, value: []string{"cleaned", "total"}, label: "widget.cleanuparr.cleaned", unit: Count},
		// Searches Cleanuparr started in the *arr apps: for missing items, upgrades and replacements.
		"searches": {path: cleanuparrStats, value: []string{"searches", "total"}, label: "widget.cleanuparr.searches", unit: Count},
		// Every event Cleanuparr logged. A removal is two events, and strike resets and searches count
		// too, so this is a measure of activity, not of downloads.
		"events": {path: cleanuparrStats, value: []string{"events", "total"}, label: "widget.cleanuparr.events", unit: Count},
	},
}
