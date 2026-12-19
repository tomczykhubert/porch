package widgets

// One request gives the queue's total and, in "matching", the downloads of its status. A status
// Aurral doesn't know is not refused: "matching" then equals the total, and review would warn on
// every queued download. Porch never sends refresh, which makes Aurral update its downloads first.
const (
	aurralArtists = "/api/library?kind=artists&pageSize=1&compact=true"
	aurralAlbums  = "/api/library?kind=albums&pageSize=1&compact=true"
	aurralTracks  = "/api/library?kind=tracks&pageSize=1&compact=true"
	aurralMissing = "/api/library?kind=albums&status=missing&pageSize=1&compact=true"
	aurralQueue   = "/api/requests/page?view=queue&status=review&limit=1"
)

// aurral reads the totals of Aurral's library and its download queue. The key goes in X-Api-Key.
// What each figure counts: docs/widgets/aurral.md.
var aurral = recipe{
	name:      "aurral",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		"artists": {path: aurralArtists, value: []string{"total"}, label: "widget.aurral.artists", unit: Count},
		"albums":  {path: aurralAlbums, value: []string{"total"}, label: "widget.aurral.albums", unit: Count},
		"tracks":  {path: aurralTracks, value: []string{"total"}, label: "widget.aurral.tracks", unit: Count},
		// Albums with a track that has no file, whether the track is monitored or not.
		"missing": {path: aurralMissing, value: []string{"total"}, label: "widget.aurral.missing", unit: Count},
		// Every row of the queue: an album download is one row, however many tracks it has.
		"queue": {path: aurralQueue, value: []string{"total"}, label: "widget.aurral.queue", unit: Count},
		// Downloads held until someone approves or denies them; Aurral searches again after 3 days.
		"review": {path: aurralQueue, value: []string{"matching"}, label: "widget.aurral.review", unit: Count, warn: moreThan(0)},
	},
}
