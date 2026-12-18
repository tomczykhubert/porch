package widgets

// The missing and cutoff lists are paged: a page size of 1 keeps the answer small, and the figure
// is the list's total.
const (
	sonarrQueue   = "/api/v3/queue/status"
	sonarrMissing = "/api/v3/wanted/missing?pageSize=1"
	sonarrCutoff  = "/api/v3/wanted/cutoff?pageSize=1"
	sonarrHealth  = "/api/v3/health"
)

// sonarr reads Sonarr's queue, wanted lists and health. What each figure means, and the oldest
// versions that have it: docs/widgets/sonarr-radarr.md.
var sonarr = recipe{
	name:      "sonarr",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		// Every download in the client's queue, unmatched ones and delayed releases included.
		"queue": {path: sonarrQueue, value: []string{"totalCount"}, label: "widget.sonarr.queue", unit: Count},
		// Monitored episodes that have aired and have no file.
		"missing": {path: sonarrMissing, value: []string{"totalRecords"}, label: "widget.sonarr.missing", unit: Count},
		// The answer is the list itself, not paged: one entry per kind of problem, notices too.
		"health": {path: sonarrHealth, count: true, label: "widget.sonarr.health", unit: Count, warn: moreThan(0)},
		// Queued downloads Sonarr cannot match to a series, which usually need a manual import.
		"unknown": {path: sonarrQueue, value: []string{"unknownCount"}, label: "widget.sonarr.unknown", unit: Count, warn: moreThan(0)},
		// Monitored episodes whose file is below the quality cutoff.
		"cutoff": {path: sonarrCutoff, value: []string{"totalRecords"}, label: "widget.sonarr.cutoff", unit: Count},
	},
}
