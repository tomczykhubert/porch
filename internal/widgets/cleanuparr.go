package widgets

// The window is sent even though it is Cleanuparr's default: a change of that default would change
// what the figures and their labels mean. A recipe has no path built at fetch time, so it is fixed.
const cleanuparrStats = "/api/v2/stats?hours=168"

// cleanuparr reads what Cleanuparr did in the last 7 days, a rolling window. The key goes in
// X-Api-Key and nowhere else: a key in the query ends up in logs. Only totals are read: the
// breakdowns leave out every key whose count is 0. What each figure counts, and the oldest version
// that has them: docs/widgets/cleanuparr.md.
var cleanuparr = recipe{
	name:      "cleanuparr",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		// Downloads removed from the *arr apps' queues, for any reason, malware included.
		"removed": {path: cleanuparrStats, value: []string{"removals", "total"}, label: "widget.cleanuparr.removed", unit: Count},
		// Strikes, not downloads: a download can get several before it is removed.
		"strikes": {path: cleanuparrStats, value: []string{"strikes", "total"}, label: "widget.cleanuparr.strikes", unit: Count},
		// One for each download and kind of strike that was reset. Not part of "strikes".
		"recovered": {path: cleanuparrStats, value: []string{"strikes", "recovered"}, label: "widget.cleanuparr.recovered", unit: Count},
		// Removed after reaching their seeding goal: finished, not failed, so not in "removed".
		"cleaned": {path: cleanuparrStats, value: []string{"cleaned", "total"}, label: "widget.cleanuparr.cleaned", unit: Count},
		// Searches Cleanuparr started in the *arr apps.
		"searches": {path: cleanuparrStats, value: []string{"searches", "total"}, label: "widget.cleanuparr.searches", unit: Count},
		// Every logged event. A removal is two, so this measures activity, not downloads.
		"events": {path: cleanuparrStats, value: []string{"events", "total"}, label: "widget.cleanuparr.events", unit: Count},
	},
}
