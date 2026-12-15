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
// with it, the library counts cover every library, whatever a user may see. It makes up to two
// requests, only those the shown figures need, both at once and with no query: the sessions, and
// the libraries' counts. The server's version is never asked, as no figure depends on it.
type jellyfin struct {
	url   string
	shown []string // names from jellyfinMenu
}

// jellyfinAnswer is one of the requests the figures read.
type jellyfinAnswer int

const (
	jellyfinSessions jellyfinAnswer = iota
	jellyfinCounts
)

const (
	jellyfinSessionsPath = "/Sessions"
	jellyfinCountsPath   = "/Items/Counts"
)

// jellyfinMenu is what each name of the config's fields shows, and the request it is read from.
// Counts that Jellyfin before 12.0 leaves at 0 (artists, trailers, programs, all items) are not on
// it: a 0 there would look true.
var jellyfinMenu = map[string]jellyfinFigure{
	"playing":      {label: "widget.jellyfin.playing", answer: jellyfinSessions},
	"paused":       {label: "widget.jellyfin.paused", answer: jellyfinSessions},
	"movies":       {label: "widget.jellyfin.movies", answer: jellyfinCounts, count: "MovieCount"},
	"series":       {label: "widget.jellyfin.series", answer: jellyfinCounts, count: "SeriesCount"},
	"episodes":     {label: "widget.jellyfin.episodes", answer: jellyfinCounts, count: "EpisodeCount"},
	"albums":       {label: "widget.jellyfin.albums", answer: jellyfinCounts, count: "AlbumCount"},
	"songs":        {label: "widget.jellyfin.songs", answer: jellyfinCounts, count: "SongCount"},
	"books":        {label: "widget.jellyfin.books", answer: jellyfinCounts, count: "BookCount"},
	"music_videos": {label: "widget.jellyfin.music_videos", answer: jellyfinCounts, count: "MusicVideoCount"},
	"collections":  {label: "widget.jellyfin.collections", answer: jellyfinCounts, count: "BoxSetCount"},
}

// jellyfinFigure is one figure on the menu. Every figure is a count with no threshold: what plays
// and what the libraries hold never needs attention.
type jellyfinFigure struct {
	label  string // i18n key
	answer jellyfinAnswer
	count  string // for a library figure, its key in the counts' answer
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
		switch f := jellyfinMenu[name]; name {
		case "playing":
			fields[i].Value = float64(streams.playing)
		case "paused":
			fields[i].Value = float64(streams.paused)
		default:
			n, err := numberAt(counts, []string{f.count})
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
// would add up against the single deadline of a widget's fetch. The key goes in the one header
// every Jellyfin from 10.7 accepts with its default settings. When both requests fail, the error is
// always the sessions'.
func (w jellyfin) ask(ctx context.Context, client *http.Client, key string) (jellyfinStreams, any, error) {
	header := http.Header{"Authorization": {`MediaBrowser Token="` + key + `"`}}
	var streams jellyfinStreams
	var counts any
	var sessionsErr, countsErr error
	var wg sync.WaitGroup
	if w.needs(jellyfinSessions) {
		wg.Go(func() { streams, sessionsErr = w.streams(ctx, client, header) })
	}
	if w.needs(jellyfinCounts) {
		wg.Go(func() { countsErr = getJSON(ctx, client, w.url, jellyfinCountsPath, header, &counts) })
	}
	wg.Wait()
	if sessionsErr != nil {
		return jellyfinStreams{}, nil, sessionsErr
	}
	if countsErr != nil {
		return jellyfinStreams{}, nil, countsErr
	}
	return streams, counts, nil
}

// needs reports whether a shown figure is read from answer.
func (w jellyfin) needs(answer jellyfinAnswer) bool {
	return slices.ContainsFunc(w.shown, func(name string) bool { return jellyfinMenu[name].answer == answer })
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

// streams asks for every session and counts those with an item on, playing or paused. A stream is
// a session, so two people at one screen are one stream and one person on two devices two.
// Jellyfin stops a playing stream whose client no longer reports within about ten minutes, but by
// default keeps a paused one until the client goes away, so a screen left paused would count as
// playing all night: paused streams are a figure of their own.
func (w jellyfin) streams(ctx context.Context, client *http.Client, header http.Header) (jellyfinStreams, error) {
	const where = "GET " + jellyfinSessionsPath + ": "
	var sessions *[]jellyfinSession
	if err := getJSON(ctx, client, w.url, jellyfinSessionsPath, header, &sessions); err != nil {
		return jellyfinStreams{}, err
	}
	if sessions == nil {
		return jellyfinStreams{}, errors.New(where + "the answer is null, not a list of sessions")
	}
	var s jellyfinStreams
	for _, session := range *sessions {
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
