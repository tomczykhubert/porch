// Package weather fetches the current weather from Open-Meteo for the clock card. The server
// fetches it, so the browser never contacts a third party. Readings are kept and served at once;
// a stale one is refreshed in the background, so a viewer never waits for Open-Meteo once there is
// a reading, and many tabs opening together cause one request, not many.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
)

// DefaultURL is Open-Meteo's forecast API (free, no key).
const DefaultURL = "https://api.open-meteo.com/v1/forecast"

const (
	ttl        = 15 * time.Minute // a reading older than this is refreshed
	retryAfter = 2 * time.Minute  // after a failed attempt, wait this long before the next
)

// ErrNotYet means there is no reading for the place yet and none can be fetched right now (one
// is already being fetched, or the last attempt failed less than retryAfter ago).
var ErrNotYet = errors.New("no weather reading yet")

// Reading is the weather at one moment.
type Reading struct {
	Temperature float64
	Code        int // WMO weather code
	IsDay       bool
	At          time.Time // when it was fetched
}

// Service fetches and keeps readings, one per place. Use New.
type Service struct {
	url    string
	client *http.Client
	logger *slog.Logger
	now    func() time.Time
	bg     sync.WaitGroup // background refreshes, waited for by tests

	mu       sync.Mutex
	readings map[place]Reading
	tried    map[place]time.Time // last attempt, for retryAfter
	fetching map[place]bool
}

type place struct {
	lat, lon float64
	units    string
}

// New returns a service asking baseURL (DefaultURL in production); failed background refreshes
// are logged to logger.
func New(baseURL string, logger *slog.Logger) *Service {
	return &Service{
		url:      baseURL,
		client:   &http.Client{Timeout: 5 * time.Second},
		logger:   logger,
		now:      time.Now,
		readings: map[place]Reading{},
		tried:    map[place]time.Time{},
		fetching: map[place]bool{},
	}
}

// Cached returns the last reading for w, however old, without asking Open-Meteo.
func (s *Service) Cached(w config.Weather) (Reading, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.readings[placeOf(w)]
	return r, ok
}

// Get returns the reading for w. A reading that exists is returned at once, and if it is stale one
// background fetch refreshes it. Without any reading yet, Get fetches and waits (or returns
// ErrNotYet if a fetch is under way or recently failed).
func (s *Service) Get(ctx context.Context, w config.Weather) (Reading, bool, error) {
	p := placeOf(w)
	s.mu.Lock()
	r, ok := s.readings[p]
	due := (!ok || s.now().Sub(r.At) >= ttl) && !s.fetching[p] && s.now().Sub(s.tried[p]) >= retryAfter
	if due {
		s.fetching[p], s.tried[p] = true, s.now()
	}
	s.mu.Unlock()

	switch {
	case ok && due:
		s.bg.Go(func() {
			if _, err := s.refresh(context.Background(), p); err != nil {
				s.logger.Warn("weather not refreshed; showing the last reading", "err", err)
			}
		})
		return r, true, nil
	case ok:
		return r, true, nil
	case due:
		r, err := s.refresh(ctx, p)
		return r, err == nil, err
	default:
		return Reading{}, false, ErrNotYet
	}
}

func placeOf(w config.Weather) place { return place{w.Latitude, w.Longitude, w.Units} }

// refresh fetches a reading for p and keeps it if the fetch worked.
func (s *Service) refresh(ctx context.Context, p place) (Reading, error) {
	r, err := s.fetch(ctx, p)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fetching[p] = false
	if err == nil {
		s.readings[p] = r
	}
	return r, err
}

func (s *Service) fetch(ctx context.Context, p place) (Reading, error) {
	q := url.Values{
		"latitude":  {strconv.FormatFloat(p.lat, 'f', -1, 64)},
		"longitude": {strconv.FormatFloat(p.lon, 'f', -1, 64)},
		"current":   {"temperature_2m,weather_code,is_day"},
		"timezone":  {"auto"},
	}
	if p.units == "imperial" {
		q.Set("temperature_unit", "fahrenheit")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+"?"+q.Encode(), nil)
	if err != nil {
		return Reading{}, err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return Reading{}, fmt.Errorf("open-meteo: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Reading{}, fmt.Errorf("open-meteo: %s", res.Status)
	}
	var body struct {
		Current *struct {
			Temperature *float64 `json:"temperature_2m"`
			Code        *int     `json:"weather_code"`
			IsDay       int      `json:"is_day"`
		} `json:"current"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return Reading{}, fmt.Errorf("open-meteo: %w", err)
	}
	c := body.Current
	if c == nil || c.Temperature == nil || c.Code == nil {
		return Reading{}, fmt.Errorf("open-meteo: no current weather in the answer")
	}
	return Reading{Temperature: *c.Temperature, Code: *c.Code, IsDay: c.IsDay == 1, At: s.now()}, nil
}

// Condition names a WMO weather code: the icon to draw and the i18n key of its description.
func Condition(code int, isDay bool) (icon, key string) {
	clear, partly := "clear-night", "partly-cloudy-night"
	if isDay {
		clear, partly = "clear-day", "partly-cloudy-day"
	}
	switch code {
	case 0:
		return clear, "weather.clear"
	case 1:
		return clear, "weather.mostly_clear"
	case 2:
		return partly, "weather.partly_cloudy"
	case 3:
		return "cloudy", "weather.overcast"
	case 45, 48:
		return "fog", "weather.fog"
	case 51, 53, 55:
		return "drizzle", "weather.drizzle"
	case 56, 57:
		return "drizzle", "weather.freezing_drizzle"
	case 61:
		return "rain", "weather.rain_light"
	case 63:
		return "rain", "weather.rain"
	case 65:
		return "rain", "weather.rain_heavy"
	case 66, 67:
		return "rain", "weather.freezing_rain"
	case 71:
		return "snow", "weather.snow_light"
	case 73:
		return "snow", "weather.snow"
	case 75:
		return "snow", "weather.snow_heavy"
	case 77:
		return "snow", "weather.snow_grains"
	case 80, 81, 82:
		return "rain", "weather.showers"
	case 85, 86:
		return "snow", "weather.snow_showers"
	case 95:
		return "storm", "weather.thunderstorm"
	case 96, 99:
		return "storm", "weather.thunderstorm_hail"
	}
	return "cloudy", "weather.unknown"
}
