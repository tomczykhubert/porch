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
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/live"
	"github.com/tomczykhubert/porch/internal/widgets"
)

const (
	widgetTTL   = 30 * time.Second // figures older than this are not shown, and fetched again when someone looks
	widgetRetry = time.Minute      // after a failed fetch, wait this long before the next
	// widgetWait is how long /api/widgets gives the fetches it starts before answering "pending".
	widgetWait = time.Second
)

// Widgets fetches and keeps the figures of the tiles' widgets (docs/development/decisions/widgets.md). Figures
// are fetched only when someone looks, kept in a shared store, and reach the viewer formatted, by a
// key that names a widget without revealing its address or credentials.
type Widgets struct {
	store    *live.Store[[]widgets.Field]
	client   *http.Client
	secrets  config.SecretSource
	logger   *slog.Logger
	wait     time.Duration // widgetWait; shorter in tests
	reported sync.Map      // keys of widgets already logged as left out
	insecure sync.Map      // keys of widgets already logged as not checking certificates
}

// NewWidgets returns the widgets service; secrets are read from src at every fetch, so a replaced
// secret file applies without a restart.
func NewWidgets(src config.SecretSource, logger *slog.Logger) *Widgets {
	return &Widgets{
		store:   live.New[[]widgets.Field](widgetTTL, widgetRetry),
		client:  &http.Client{Timeout: widgets.Timeout},
		secrets: src,
		logger:  logger,
		wait:    widgetWait,
	}
}

// widgetsHandler serves GET /api/widgets: the viewer's widgets by key, for the client's refresh.
func widgetsHandler(s *Widgets) scopedHandler {
	return func(w http.ResponseWriter, r *http.Request, visible *config.Config) {
		w.Header().Set("Content-Type", "application/json")
		// Personal figures, fresh only for a moment: never kept in the browser's cache.
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(s.forConfig(r.Context(), visible))
	}
}

// forConfig returns the widgets of cfg (the part of the config the viewer may see) by key, as
// /api/widgets answers them. It starts the fetches that are due and gives them up to s.wait, all
// together, so an app that answers quickly has its figures in this answer, not in the client's
// next ask (RETRY_MS, web/src/widgetstate.ts).
func (s *Widgets) forConfig(ctx context.Context, cfg *config.Config) map[string]api.Widget {
	out := map[string]api.Widget{}
	if s == nil {
		return out
	}
	// Every widget is judged as of now, taken before the fetches are decided. Judged later, after
	// another widget's wait, figures that turned older than the TTL meanwhile would answer
	// "pending" with no fetch started for them.
	now := s.store.Now()
	shown := s.usableWidgets(cfg)
	entries := make([]live.Entry[[]widgets.Field], len(shown))
	for i, tw := range shown {
		entries[i] = s.start(tw)
	}
	ctx, cancel := context.WithTimeout(ctx, s.wait)
	defer cancel()
	for i, tw := range shown {
		if widgetState(entries[i], now) == "pending" {
			entries[i] = s.store.Await(ctx, tw.key)
		}
		out[tw.key] = widgetAnswer(entries[i], now, cfg.Locale)
	}
	return out
}

// placeholders returns, by key, what the page renders in each widget of cfg: placeholders with
// the last known labels (AdGuard's period), never figures, since the page is kept in the Service
// Worker's cache. It starts no fetch: only /api/widgets does.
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

// tileWidget is a widget of a tile, ready to fetch.
type tileWidget struct {
	key, tile string
	widget    widgets.Widget
	config    config.Widget
}

// usableWidgets lists the widgets of cfg. A widget whose secrets cannot be read is left out: its
// tile shows as a plain tile.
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
					out = append(out, tileWidget{key: key, tile: t.Name, widget: w, config: *t.Widget})
				}
			}
		}
	}
	return out
}

// start returns what is known about one widget, and starts its fetch when due.
func (s *Widgets) start(tw tileWidget) live.Entry[[]widgets.Field] {
	return s.store.Get(tw.key, func(ctx context.Context) ([]widgets.Field, error) {
		fields, err := s.fetch(ctx, tw.widget, tw.config)
		// Once per streak of failures: the operator learns why (a missing permission, a wrong
		// address) without a line every minute.
		if err != nil && !s.store.Peek(tw.key).Failed {
			s.logger.Warn("widget not refreshed", "tile", tw.tile, "type", tw.config.Type, "err", err)
		}
		return fields, err
	})
}

// fetch runs one widget's fetch within widgets.Timeout in all, however many requests it makes.
func (s *Widgets) fetch(ctx context.Context, w widgets.Widget, cw config.Widget) ([]widgets.Field, error) {
	ctx, cancel := context.WithTimeout(ctx, widgets.Timeout)
	defer cancel()
	secrets, err := s.resolve(cw)
	if err != nil {
		return nil, err
	}
	client, done, err := s.clientFor(cw)
	if err != nil {
		return nil, err
	}
	defer done()
	return w.Fetch(ctx, client, secrets)
}

// usable reports whether the widget's secrets and CA can be read; the first time they cannot, it
// logs which one and why (never a value). It also says, once, when the widget checks no
// certificate. Each is said once per widget while the server runs: the widgets service is not told
// of a config reload.
func (s *Widgets) usable(key, tile string, cw config.Widget) bool {
	_, err := s.resolve(cw)
	if ca := cw.TLS().CA; err == nil && ca != nil {
		_, err = s.caPool(*ca)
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

// resolve reads every secret of the widget by name.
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

// widgetKey names a widget in pages and responses without revealing its address or credentials.
// It covers where the secrets come from (never their values), so two tiles that differ only in
// credentials (a different token for each audience) never share figures; the chosen figures in
// their order, so the figures or last known labels of another choice are never shown; the other
// keys that change what is fetched (config.Widget.KeyOptions); and the person of a personal tile
// in cfg (config.Config.Person), so a tile given to another person by a reload, whose secret file
// may then hold their key, never shows them the first person's figures.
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
