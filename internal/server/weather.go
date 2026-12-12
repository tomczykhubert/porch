package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/i18n"
	"github.com/tomczykhubert/porch/internal/weather"
)

// weatherHandler serves GET /api/weather: the current weather for the configured place, 204 when
// none is configured, 503 when Open-Meteo has not answered yet.
func weatherHandler(svc *weather.Service, logger *slog.Logger) scopedHandler {
	return func(w http.ResponseWriter, r *http.Request, visible *config.Config) {
		if visible.Weather == nil || svc == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		reading, ok, err := svc.Get(r.Context(), *visible.Weather)
		if err != nil && !errors.Is(err, weather.ErrNotYet) {
			logger.Warn("no weather reading", "err", err)
		}
		if !ok {
			http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, no-cache")
		_ = json.NewEncoder(w).Encode(weatherView(reading, visible.Weather.Label, visible.Locale))
	}
}

// cachedWeather is the last reading for the page, without waiting for Open-Meteo; nil if none.
func cachedWeather(svc *weather.Service, cfg *config.Config) *api.Weather {
	if svc == nil || cfg.Weather == nil {
		return nil
	}
	reading, ok := svc.Cached(*cfg.Weather)
	if !ok {
		return nil
	}
	v := weatherView(reading, cfg.Weather.Label, cfg.Locale)
	return &v
}

func weatherView(r weather.Reading, place, locale string) api.Weather {
	icon, key := weather.Condition(r.Code, r.IsDay)
	return api.Weather{Temperature: r.Temperature, Icon: icon, Description: i18n.T(locale, key), Place: place}
}
