package widgets

// Sonarr's answers the figures come from. The missing and cutoff lists are paged: a page size of 1
// keeps the answer small, and the figure is the list's total.
const (
	sonarrQueue   = "/api/v3/queue/status"
	sonarrMissing = "/api/v3/wanted/missing?pageSize=1"
	sonarrCutoff  = "/api/v3/wanted/cutoff?pageSize=1"
	sonarrHealth  = "/api/v3/health"
)

// sonarr reads Sonarr's queue, wanted lists and health. The key is Sonarr's single API key, sent in
// X-Api-Key, which can do anything the web interface can; a wrong one answers 401 with no body.
// What each figure means, and the oldest versions that have it: docs/widgets/sonarr-radarr.md.
var sonarr = recipe{
	name:      "sonarr",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		// Every download in the client's queue, those Sonarr cannot match to a series included, and
		// releases held back by a delay profile.
		"queue": {path: sonarrQueue, value: []string{"totalCount"}, label: "widget.sonarr.queue", unit: Count},
		// Monitored episodes that have aired and have no file.
		"missing": {path: sonarrMissing, value: []string{"totalRecords"}, label: "widget.sonarr.missing", unit: Count},
		// Entries of the health list, one per kind of problem and notices included: the answer is
		// the list, and it is not paged.
		"health": {path: sonarrHealth, count: true, label: "widget.sonarr.health", unit: Count, warn: moreThan(0)},
		// The queued downloads Sonarr cannot match to a series, which usually need a manual import.
		"unknown": {path: sonarrQueue, value: []string{"unknownCount"}, label: "widget.sonarr.unknown", unit: Count, warn: moreThan(0)},
		// Monitored episodes whose file is below the quality cutoff, waiting for an upgrade.
		"cutoff": {path: sonarrCutoff, value: []string{"totalRecords"}, label: "widget.sonarr.cutoff", unit: Count},
	},
}
