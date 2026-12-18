package widgets

// The wanted lists are paged, and without a length they hold every wanted item: a length of 1 keeps
// the answer small, and the figure is the list's total.
const (
	bazarrBadges         = "/api/badges"
	bazarrEpisodesWanted = "/api/episodes/wanted?length=1"
	bazarrMoviesWanted   = "/api/movies/wanted?length=1"
)

// bazarr reads the badges of Bazarr's sidebar and the totals of its two wanted lists. What each
// figure means, and the oldest versions that have it: docs/widgets/bazarr.md.
var bazarr = recipe{
	name:      "bazarr",
	keyHeader: "X-API-KEY",
	fields: map[string]recipeField{
		// Missing subtitles, not episodes: an episode missing two counts 2. Bazarr's key "episodes"
		// reads as a count of episodes, so the name says otherwise.
		"episode_subtitles": {path: bazarrBadges, value: []string{"episodes"}, label: "widget.bazarr.episode_subtitles", unit: Count},
		"movie_subtitles":   {path: bazarrBadges, value: []string{"movies"}, label: "widget.bazarr.movie_subtitles", unit: Count},
		// Entries of System → Status → Health. Bazarr's key for it is "status".
		"health": {path: bazarrBadges, value: []string{"status"}, label: "widget.bazarr.health", unit: Count, warn: moreThan(0)},
		// Providers Bazarr has paused. Most pauses clear by themselves, so this never warns.
		"providers": {path: bazarrBadges, value: []string{"providers"}, label: "widget.bazarr.providers", unit: Count},
		// Announcements not dismissed: news, not a fault.
		"announcements": {path: bazarrBadges, value: []string{"announcements"}, label: "widget.bazarr.announcements", unit: Count},
		// Episodes missing at least one subtitle, each once.
		"episodes": {path: bazarrEpisodesWanted, value: []string{"total"}, label: "widget.bazarr.episodes", unit: Count},
		// Movies missing at least one subtitle, each once.
		"movies": {path: bazarrMoviesWanted, value: []string{"total"}, label: "widget.bazarr.movies", unit: Count},
	},
}
