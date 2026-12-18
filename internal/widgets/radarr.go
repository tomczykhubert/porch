package widgets

// The missing and cutoff lists are paged: a page size of 1 keeps the answer small, and the figure
// is the list's total.
const (
	radarrQueue   = "/api/v3/queue/status"
	radarrMissing = "/api/v3/wanted/missing?pageSize=1"
	radarrCutoff  = "/api/v3/wanted/cutoff?pageSize=1"
	radarrHealth  = "/api/v3/health"
)

// radarr reads Radarr's queue, wanted lists and health. What each figure means, and the oldest
// versions that have it: docs/widgets/sonarr-radarr.md.
var radarr = recipe{
	name:      "radarr",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		// Every download in the client's queue, unmatched ones and delayed releases included.
		"queue": {path: radarrQueue, value: []string{"totalCount"}, label: "widget.radarr.queue", unit: Count},
		// Monitored movies without a file, released or not: Radarr has this from 5.6.
		"missing": {path: radarrMissing, value: []string{"totalRecords"}, label: "widget.radarr.missing", unit: Count},
		// The answer is the list itself, not paged: one entry per kind of problem, notices too.
		"health": {path: radarrHealth, count: true, label: "widget.radarr.health", unit: Count, warn: moreThan(0)},
		// Queued downloads Radarr cannot match to a movie, which usually need a manual import.
		"unknown": {path: radarrQueue, value: []string{"unknownCount"}, label: "widget.radarr.unknown", unit: Count, warn: moreThan(0)},
		// Monitored movies whose file is below the quality cutoff: Radarr has this from 5.6.
		"cutoff": {path: radarrCutoff, value: []string{"totalRecords"}, label: "widget.radarr.cutoff", unit: Count},
	},
}
