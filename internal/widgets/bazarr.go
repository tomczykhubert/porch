package widgets

// Bazarr's answers the figures come from. The two wanted lists are paged, and without a length they
// hold every wanted item (past the size cap in a big library): a length of 1 keeps the answer small,
// and the figure is the list's total.
const (
	bazarrBadges         = "/api/badges"
	bazarrEpisodesWanted = "/api/episodes/wanted?length=1"
	bazarrMoviesWanted   = "/api/movies/wanted?length=1"
)

// bazarr reads the numbers Bazarr shows as badges in its sidebar, and the totals of its two wanted
// lists. The key is Bazarr's single API key, sent in X-API-KEY, which can do anything the API can,
// including reading every setting; a wrong one answers 401 with a JSON message. Bazarr's own login
// does not apply to the API. What each figure means, and the oldest versions that have it:
// docs/widgets/bazarr.md.
var bazarr = recipe{
	name:      "bazarr",
	keyHeader: "X-API-KEY",
	fields: map[string]recipeField{
		// Subtitles missing from episodes, not episodes: one for each language (and forced or
		// hearing-impaired variant) a profile asks for and an episode lacks, so an episode missing two
		// counts 2. The name says so, as Bazarr's JSON key "episodes" reads as a count of episodes.
		"episode_subtitles": {path: bazarrBadges, value: []string{"episodes"}, label: "widget.bazarr.episode_subtitles", unit: Count},
		// The same for movies.
		"movie_subtitles": {path: bazarrBadges, value: []string{"movies"}, label: "widget.bazarr.movie_subtitles", unit: Count},
		// Entries of System → Status → Health: every one is something for the admin to fix, such as an
		// unreachable root folder or a missing languages profile. Bazarr's key for it is "status".
		"health": {path: bazarrBadges, value: []string{"status"}, label: "widget.bazarr.health", unit: Count, warn: moreThan(0)},
		// Providers Bazarr has paused after an error or a limit. Most pauses clear by themselves, so
		// this figure never warns.
		"providers": {path: bazarrBadges, value: []string{"providers"}, label: "widget.bazarr.providers", unit: Count},
		// Announcements not dismissed: news, not a fault.
		"announcements": {path: bazarrBadges, value: []string{"announcements"}, label: "widget.bazarr.announcements", unit: Count},
		// Episodes missing at least one subtitle, each once: the total of the Wanted page.
		"episodes": {path: bazarrEpisodesWanted, value: []string{"total"}, label: "widget.bazarr.episodes", unit: Count},
		// Movies missing at least one subtitle, each once.
		"movies": {path: bazarrMoviesWanted, value: []string{"total"}, label: "widget.bazarr.movies", unit: Count},
	},
}
