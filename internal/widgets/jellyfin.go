package widgets

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
)

// jellyfin shows a Jellyfin server's playback and libraries, read with an API key. Jellyfin gives
// every API key an administrator's rights, and only an administrator sees every user's sessions;
// with it, the library counts cover every library, whatever a user may see. It asks, with no
// query, the sessions and the libraries' counts, each only when a shown figure reads it.
type jellyfin struct {
	url   string
	shown []string // names from jellyfinMenu
}

const (
	jellyfinSessionsPath = "/Sessions"
	jellyfinCountsPath   = "/Items/Counts"
)

// jellyfinMenu is what each name of the config's fields shows. Artists, trailers and programs are
// not on it: Jellyfin before 12.0 leaves those counts at 0, which would show as a true figure
// (docs/development/decisions/widget-apps.md, Jellyfin).
var jellyfinMenu = map[string]jellyfinFigure{
	"playing":      {label: "widget.jellyfin.playing"},
	"paused":       {label: "widget.jellyfin.paused"},
	"movies":       {label: "widget.jellyfin.movies", count: "MovieCount"},
	"series":       {label: "widget.jellyfin.series", count: "SeriesCount"},
	"episodes":     {label: "widget.jellyfin.episodes", count: "EpisodeCount"},
	"albums":       {label: "widget.jellyfin.albums", count: "AlbumCount"},
	"songs":        {label: "widget.jellyfin.songs", count: "SongCount"},
	"books":        {label: "widget.jellyfin.books", count: "BookCount"},
	"music_videos": {label: "widget.jellyfin.music_videos", count: "MusicVideoCount"},
	"collections":  {label: "widget.jellyfin.collections", count: "BoxSetCount"},
}

// jellyfinFigure is one figure on the menu. Every figure is a count with no threshold: what plays
// and what the libraries hold never needs attention.
type jellyfinFigure struct {
	label string // i18n key
	count string // a library figure's key in the counts' answer; empty for a figure of the sessions
}

// jellyfinStreams is what the sessions say is on now.
type jellyfinStreams struct {
	playing int
	paused  int
}

func (w jellyfin) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	streams, counts, err := w.ask(ctx, client, secrets["api_key"])
	if err != nil {
		return nil, fmt.Errorf("jellyfin: %w", err)
	}
	fields := w.Placeholder()
	for i, name := range w.shown {
		switch name {
		case "playing":
			fields[i].Value = float64(streams.playing)
		case "paused":
			fields[i].Value = float64(streams.paused)
		default:
			n, err := numberAt(counts, []string{jellyfinMenu[name].count})
			if err != nil {
				return nil, fmt.Errorf("jellyfin: GET %s: %w", jellyfinCountsPath, err)
			}
			fields[i].Value = n
		}
	}
	return fields, nil
}

// Placeholder gives the shown figures' labels.
func (w jellyfin) Placeholder() []Field {
	fields := make([]Field, len(w.shown))
	for i, name := range w.shown {
		fields[i] = Field{Label: jellyfinMenu[name].label, Unit: Count}
	}
	return fields
}

// ask makes the requests the shown figures need, both at once: one after another, their times
// would add up against the single deadline of a widget's fetch. It returns the first failed
// request's error, the sessions' before the counts'.
func (w jellyfin) ask(ctx context.Context, client *http.Client, key string) (jellyfinStreams, any, error) {
	header := http.Header{"Authorization": {`MediaBrowser Token="` + key + `"`}}
	var streams jellyfinStreams
	var counts any
	var sessionsErr, countsErr error
	var wg sync.WaitGroup
	if w.needs(jellyfinSessionsPath) {
		wg.Go(func() { streams, sessionsErr = w.streams(ctx, client, header) })
	}
	if w.needs(jellyfinCountsPath) {
		wg.Go(func() { countsErr = getJSON(ctx, client, w.url, jellyfinCountsPath, header, &counts) })
	}
	wg.Wait()
	for _, err := range []error{sessionsErr, countsErr} {
		if err != nil {
			return jellyfinStreams{}, nil, err
		}
	}
	return streams, counts, nil
}

// needs reports whether a shown figure is read from the answer to path.
func (w jellyfin) needs(path string) bool {
	return slices.ContainsFunc(w.shown, func(name string) bool { return jellyfinMenu[name].path() == path })
}

// path is the request the figure is read from.
func (f jellyfinFigure) path() string {
	if f.count == "" {
		return jellyfinSessionsPath
	}
	return jellyfinCountsPath
}

// jellyfinSession is the part of a session the widget reads; pointers tell a missing field from a
// zero. A session has an item while something is on, paused or not; Jellyfin leaves the item out
// otherwise.
type jellyfinSession struct {
	NowPlayingItem *struct{} `json:"NowPlayingItem"`
	PlayState      *struct {
		IsPaused *bool `json:"IsPaused"`
	} `json:"PlayState"`
}

// streams asks for every session and counts those with an item on, playing or paused apart: a
// client left on pause keeps reporting, so Jellyfin keeps its stream until the client goes away,
// and a screen left paused would count as playing all night (docs/widgets/jellyfin.md).
func (w jellyfin) streams(ctx context.Context, client *http.Client, header http.Header) (jellyfinStreams, error) {
	const where = "GET " + jellyfinSessionsPath + ": "
	var sessions []jellyfinSession // null leaves it nil, [] makes it empty
	if err := getJSON(ctx, client, w.url, jellyfinSessionsPath, header, &sessions); err != nil {
		return jellyfinStreams{}, err
	}
	if sessions == nil {
		return jellyfinStreams{}, errors.New(where + "the answer is null, not a list of sessions")
	}
	var s jellyfinStreams
	for _, session := range sessions {
		switch {
		case session.NowPlayingItem == nil: // nothing on
		case session.PlayState == nil || session.PlayState.IsPaused == nil:
			return jellyfinStreams{}, errors.New(where + "a session with an item on lacks its play state")
		case *session.PlayState.IsPaused:
			s.paused++
		default:
			s.playing++
		}
	}
	return s, nil
}
