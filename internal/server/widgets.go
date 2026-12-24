package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/appclient"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/live"
	"github.com/tomczykhubert/porch/internal/widgets"
)

const (
	widgetTTL   = 30 * time.Second // figures older than this are not shown, and fetched again when someone looks
	widgetRetry = time.Minute      // after a failed fetch, wait this long before the next
	// widgetWait is how long /api/widgets gives the fetches it starts before answering "pending".
	widgetWait = time.Second
	// menuTTL is widgetTTL for the rest of a widget's menu, which only the preview pane lists: the
	// pane asks every minute, so an app gets the menu's requests every other minute at most.
	menuTTL = 2 * time.Minute
)

// Widgets fetches the widgets' figures only when someone looks, and keeps them in a store all
// viewers share (docs/development/decisions/widgets.md).
type Widgets struct {
	store    *live.Store[[]widgets.Field]
	menus    *live.Store[[]widgets.Field] // the rest of each widget's menu, by the widget's key
	clients  *appclient.Clients
	secrets  config.SecretSource
	logger   *slog.Logger
	wait     time.Duration // widgetWait; shorter in tests
	reported sync.Map      // keys of widgets already logged as left out
	insecure sync.Map      // keys of widgets already logged as not checking certificates
}

// NewWidgets: secrets are read from src at every fetch, so a replaced secret file applies without
// a restart.
func NewWidgets(src config.SecretSource, logger *slog.Logger) *Widgets {
	return &Widgets{
		store:   live.New[[]widgets.Field](widgetTTL, widgetRetry),
		menus:   live.New[[]widgets.Field](menuTTL, widgetRetry),
		clients: appclient.New(src, widgets.Timeout),
		secrets: src,
		logger:  logger,
		wait:    widgetWait,
	}
}

// widgetsHandler answers the widgets on the viewer's page. With ?key= it answers the one widget of
// that key, on the page or off it, for the preview pane, and with menu=1 the rest of its menu; a key
// outside the viewer's widgets, or a widget without more figures, is not found.
func widgetsHandler(s *Widgets) scopedHandler {
	return func(w http.ResponseWriter, r *http.Request, visible *config.Config) {
		// Personal figures, fresh only for a moment: never kept in the browser's cache.
		w.Header().Set("Cache-Control", "no-store")
		asked := s.usableWidgets(visible)
		query := r.URL.Query()
		menu := query.Has("key") && query.Get("menu") == "1"
		if query.Has("key") {
			asked = slices.DeleteFunc(asked, func(tw tileWidget) bool { return tw.key != query.Get("key") })
		} else {
			asked = slices.DeleteFunc(asked, func(tw tileWidget) bool { return tw.off })
		}
		if menu {
			asked = menusOf(asked)
		}
		if query.Has("key") && len(asked) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.answer(r.Context(), asked, menu, visible.Locale))
	}
}

// menusOf gives each widget that has more figures than its tile shows the rest of its menu instead,
// and leaves out the others.
func menusOf(asked []tileWidget) []tileWidget {
	var out []tileWidget
	for _, tw := range asked {
		if m, ok := widgets.NewMenu(tw.config); ok {
			tw.widget = m
			out = append(out, tw)
		}
	}
	return out
}

// answer starts the fetches that are due and gives them up to s.wait, all together, so an app
// that answers quickly has its figures in this answer, not in the client's next ask (RETRY_MS,
// web/src/widgetstate.ts). With menu, asked holds the rest of each widget's menu (menusOf).
func (s *Widgets) answer(ctx context.Context, asked []tileWidget, menu bool, locale string) map[string]api.Widget {
	out := map[string]api.Widget{}
	if s == nil {
		return out
	}
	store, ttl, failure := s.store, widgetTTL, widgetFailure{slog.LevelWarn, "widget not refreshed"}
	if menu {
		// Info: a figure off the defaults may fail on every fetch where the app's version lacks it.
		store, ttl, failure = s.menus, menuTTL, widgetFailure{slog.LevelInfo, "the rest of the widget's menu not refreshed"}
	}
	// Every widget is judged as of one instant, taken before the fetches start. Judged after
	// another widget's wait, figures that passed the TTL meanwhile would be "pending" with no fetch.
	now := store.Now()
	entries := make([]live.Entry[[]widgets.Field], len(asked))
	for i, tw := range asked {
		entries[i] = s.start(store, tw, failure)
	}
	ctx, cancel := context.WithTimeout(ctx, s.wait)
	defer cancel()
	for i, tw := range asked {
		if widgetState(entries[i], now, ttl) == "pending" {
			entries[i] = store.Await(ctx, tw.key)
		}
		out[tw.key] = widgetAnswer(entries[i], now, ttl, locale)
	}
	return out
}

// placeholders gives the last known labels (AdGuard's period), never figures: the page is kept in
// the Service Worker's cache. It starts no fetch: only /api/widgets does.
func (s *Widgets) placeholders(cfg *config.Config) map[string][]api.WidgetField {
	out := map[string][]api.WidgetField{}
	for _, tw := range s.usableWidgets(cfg) {
		fields := tw.widget.Placeholder()
		if last := s.store.Peek(tw.key); last.Has {
			fields = last.Value
		}
		for _, f := range fields {
			out[tw.key] = append(out[tw.key], placeholderField(f, cfg.Locale))
		}
	}
	return out
}

type tileWidget struct {
	key, tile string
	off       bool // its tile is off the page: nobody sees its figures there
	widget    widgets.Widget
	config    config.Widget
}

// usableWidgets leaves out a widget whose secrets cannot be read: its tile shows as a plain tile.
func (s *Widgets) usableWidgets(cfg *config.Config) []tileWidget {
	if s == nil {
		return nil
	}
	var out []tileWidget
	for _, tab := range cfg.Tabs {
		for _, g := range tab.Groups {
			for _, t := range g.Tiles {
				if t.Widget == nil {
					continue
				}
				key := widgetKey(cfg, tab.Name, g.Name, t)
				if w, ok := widgets.New(*t.Widget); ok && s.usable(key, t.Name, *t.Widget) {
					out = append(out, tileWidget{key: key, tile: t.Name, off: !t.Page, widget: w, config: *t.Widget})
				}
			}
		}
	}
	return out
}

// widgetFailure is how a failed fetch is logged.
type widgetFailure struct {
	level slog.Level
	msg   string
}

func (s *Widgets) start(store *live.Store[[]widgets.Field], tw tileWidget, failure widgetFailure) live.Entry[[]widgets.Field] {
	return store.Get(tw.key, func(ctx context.Context) ([]widgets.Field, error) {
		fields, err := s.fetch(ctx, tw.widget, tw.config)
		// Once per streak of failures: the operator learns why without a line every minute.
		if err != nil && !store.Peek(tw.key).Failed {
			s.logger.Log(ctx, failure.level, failure.msg, "tile", tw.tile, "type", tw.config.Type, "err", err)
		}
		return fields, err
	})
}

// fetch gives the widget widgets.Timeout in all, however many requests it makes.
func (s *Widgets) fetch(ctx context.Context, w widgets.Widget, cw config.Widget) ([]widgets.Field, error) {
	ctx, cancel := context.WithTimeout(ctx, widgets.Timeout)
	defer cancel()
	secrets, err := s.resolve(cw)
	if err != nil {
		return nil, err
	}
	client, done, err := s.clients.For(cw.TLS())
	if err != nil {
		return nil, err
	}
	defer done()
	return w.Fetch(ctx, client, secrets)
}

// usable logs which secret or CA cannot be read and why (never a value), and that the widget
// checks no certificate. Each is said once per widget while the server runs: the widgets service
// is not told of a config reload.
func (s *Widgets) usable(key, tile string, cw config.Widget) bool {
	_, err := s.resolve(cw)
	if ca := cw.TLS().CA; err == nil && ca != nil {
		_, err = s.clients.CAPool(*ca)
	}
	if err != nil {
		if _, seen := s.reported.LoadOrStore(key, true); !seen {
			s.logger.Warn("widget left out: its secret or CA cannot be read", "tile", tile, "type", cw.Type, "err", err)
		}
		return false
	}
	if _, seen := s.insecure.LoadOrStore(key, true); !seen && cw.TLS().SkipVerify {
		s.logger.Warn("TLS verification is off for this widget: anyone in between can read its credentials", "tile", tile, "type", cw.Type)
	}
	return true
}

func (s *Widgets) resolve(cw config.Widget) (map[string]string, error) {
	out := map[string]string{}
	for name, secret := range cw.Secrets() {
		v, err := secret.Resolve(s.secrets)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out[name] = v.Value()
	}
	return out, nil
}

// widgetKey names a widget in pages and responses without revealing its address or credentials. It
// covers all that changes the figures, so no two widgets share them by mistake: where the secrets
// come from (never their values), the chosen figures in order, config.Widget.KeyOptions, and the
// person of a personal tile, whose secret file a reload may give to someone else.
func widgetKey(cfg *config.Config, tab, group string, t config.Tile) string {
	parts := []string{tab, group, t.Name, t.Widget.Type, t.Widget.Address()}
	if person := cfg.Person(t); person != "" {
		parts = append(parts, "person="+strconv.Quote(person)) // quoted, as the options below
	}
	if fields := t.Widget.Fields(); fields != nil {
		parts = append(parts, "fields="+strings.Join(fields, ","))
	}
	for _, option := range t.Widget.KeyOptions() {
		// Quoted: the parts are joined with NUL, so a NUL inside a value could make two lists of
		// options read alike.
		parts = append(parts, strconv.Quote(option))
	}
	secrets := t.Widget.Secrets()
	for _, name := range slices.Sorted(maps.Keys(secrets)) {
		parts = append(parts, name+"=env:"+secrets[name].Env+",file:"+secrets[name].File)
	}
	if tls := t.Widget.TLS(); tls.CA != nil || tls.SkipVerify {
		ca := ""
		if tls.CA != nil {
			ca = "env:" + tls.CA.Env + ",file:" + tls.CA.File
		}
		parts = append(parts, "ca="+ca, "skip="+strconv.FormatBool(tls.SkipVerify))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:6])
}
