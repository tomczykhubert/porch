package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/weather"
)

const withWeather = `version: 1
locale: pl
weather: { latitude: 50.06, longitude: 19.94, label: Somewhere }
tabs:
  - name: Home
    groups:
      - tiles:
          - { name: A, url: "https://a.example.com" }
  - name: Other
    groups:
      - tiles:
          - { name: B, url: "https://b.example.com" }
`

// newWeatherServer serves cfgSrc with a weather service asking a fake Open-Meteo.
func newWeatherServer(t *testing.T, cfgSrc string) *httptest.Server {
	t.Helper()
	meteo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"current":{"temperature_2m":3.6,"weather_code":61,"is_day":1}}`))
	}))
	t.Cleanup(meteo.Close)
	srv := httptest.NewServer(New(Options{
		Config:  config.NewStore(mustConfig(t, cfgSrc)),
		Weather: weather.New(meteo.URL, slog.New(slog.NewTextHandler(io.Discard, nil))),
		Assets:  fstest.MapFS{},
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestWeatherEndpoint(t *testing.T) {
	srv := newWeatherServer(t, withWeather)
	res, body := get(t, srv, "/api/weather")
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("status %d %s: %s", res.StatusCode, res.Header.Get("Content-Type"), body)
	}
	var w api.Weather
	if err := json.Unmarshal([]byte(body), &w); err != nil {
		t.Fatal(err)
	}
	want := api.Weather{Temperature: 3.6, Icon: "rain", Description: "Lekki deszcz", Place: "Somewhere"}
	if w != want {
		t.Errorf("got %+v, want %+v (description in the config's locale)", w, want)
	}
}

func TestWeatherEndpointWithoutPlace(t *testing.T) {
	srv := newWeatherServer(t, "version: 1\n")
	if res, _ := get(t, srv, "/api/weather"); res.StatusCode != http.StatusNoContent {
		t.Errorf("status %d, want 204", res.StatusCode)
	}
}

func TestPageHasOneClockCard(t *testing.T) {
	srv := newWeatherServer(t, withWeather)
	_, page := get(t, srv, "/")
	if n := strings.Count(page, `<div class="card clock" data-weather>`); n != 1 {
		t.Errorf("%d clock cards with weather, want one above the tabs", n)
	}
	if !strings.Contains(page, `<symbol id="weather-rain"`) {
		t.Error("the weather icons are missing")
	}
	if strings.Contains(page, `"weather":`) {
		t.Error("boot data has weather before any reading")
	}

	// After a reading, the page carries it, so it shows before the client asks again.
	get(t, srv, "/api/weather")
	_, page = get(t, srv, "/")
	if !strings.Contains(page, `"weather":{"temperature":3.6,"icon":"rain","description":"Lekki deszcz","place":"Somewhere"}`) {
		t.Errorf("boot data lacks the cached weather:\n%s", page)
	}

	// Without a place: the clock alone, no weather part, no icons.
	_, page = get(t, newWeatherServer(t, oneTab), "/")
	if !strings.Contains(page, `<div class="card clock">`) || strings.Contains(page, "data-weather") || strings.Contains(page, `<symbol id="weather-`) {
		t.Error("a config without weather should give a clock card without weather")
	}
}
