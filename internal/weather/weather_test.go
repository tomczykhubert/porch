package weather

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/i18n"
)

// fakeOpenMeteo answers like Open-Meteo with a temperature it can change, counts requests, and can
// be switched to failing.
type fakeOpenMeteo struct {
	*httptest.Server
	requests    atomic.Int32
	failing     atomic.Bool
	temperature atomic.Pointer[float64]
	lastURL     atomic.Pointer[string]
}

func newFake(t *testing.T) *fakeOpenMeteo {
	f := &fakeOpenMeteo{}
	f.setTemperature(3.6)
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		u := r.URL.String()
		f.lastURL.Store(&u)
		if f.failing.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		fmt.Fprintf(w, `{"current":{"temperature_2m":%v,"weather_code":51,"is_day":0}}`, *f.temperature.Load())
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeOpenMeteo) setTemperature(v float64) { f.temperature.Store(&v) }

var berlin = config.Weather{Latitude: 52.52, Longitude: 13.4, Units: "metric"}

// newService returns a service on f with a clock the test moves.
func newService(f *fakeOpenMeteo) (*Service, *time.Time) {
	s := New(f.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := time.Date(2026, 12, 11, 7, 45, 0, 0, time.UTC)
	s.store.Now = func() time.Time { return now }
	return s, &now
}

func get(t *testing.T, s *Service) (Reading, bool, error) {
	t.Helper()
	r, ok, err := s.Get(context.Background(), berlin)
	s.store.Settle()
	return r, ok, err
}

func TestFirstGetFetchesAndWaits(t *testing.T) {
	f := newFake(t)
	s, _ := newService(f)
	r, ok, err := get(t, s)
	if err != nil || !ok || r.Temperature != 3.6 || r.Code != 51 || r.IsDay {
		t.Fatalf("got %+v %v %v", r, ok, err)
	}
	u := *f.lastURL.Load()
	for _, want := range []string{"latitude=52.52", "longitude=13.4", "current=temperature_2m%2Cweather_code%2Cis_day"} {
		if !strings.Contains(u, want) {
			t.Errorf("request %s lacks %s", u, want)
		}
	}
	if strings.Contains(u, "fahrenheit") {
		t.Error("metric asked in fahrenheit")
	}
}

func TestStaleReadingIsServedAtOnceAndRefreshedOnceInTheBackground(t *testing.T) {
	f := newFake(t)
	s, now := newService(f)
	get(t, s)

	*now = now.Add(10 * time.Minute)
	get(t, s)
	if n := f.requests.Load(); n != 1 {
		t.Fatalf("asked %d times within the TTL, want 1", n)
	}

	*now = now.Add(10 * time.Minute) // past the TTL
	f.setTemperature(4.2)
	for range 5 { // several tabs at once
		r, ok, err := s.Get(context.Background(), berlin)
		if err != nil || !ok || r.Temperature != 3.6 {
			t.Fatalf("stale reading not served at once: %+v %v %v", r, ok, err)
		}
	}
	s.store.Settle()
	if n := f.requests.Load(); n != 2 {
		t.Errorf("asked %d times, want 2 (one background refresh for all tabs)", n)
	}
	if r, _ := s.Cached(berlin); r.Temperature != 4.2 {
		t.Errorf("after the refresh: %v, want 4.2", r.Temperature)
	}
}

func TestOutageKeepsTheLastReadingAndBacksOff(t *testing.T) {
	f := newFake(t)
	s, now := newService(f)
	get(t, s)

	*now = now.Add(20 * time.Minute)
	f.failing.Store(true)
	if r, ok, _ := get(t, s); !ok || r.Temperature != 3.6 {
		t.Errorf("during an outage: %+v %v; want the last reading", r, ok)
	}
	get(t, s) // right after the failed attempt: no new one
	if n := f.requests.Load(); n != 2 {
		t.Errorf("asked %d times, want 2 (no retry within %v)", n, retryAfter)
	}
	*now = now.Add(retryAfter)
	get(t, s)
	if n := f.requests.Load(); n != 3 {
		t.Errorf("asked %d times, want 3 (a retry after %v)", n, retryAfter)
	}
}

func TestNoReadingDuringAnOutage(t *testing.T) {
	f := newFake(t)
	f.failing.Store(true)
	s, _ := newService(f)
	if _, ok, err := get(t, s); ok || err == nil || errors.Is(err, ErrNotYet) {
		t.Errorf("first attempt: ok=%v err=%v; want the fetch error", ok, err)
	}
	if _, ok, err := get(t, s); ok || !errors.Is(err, ErrNotYet) {
		t.Errorf("right after: ok=%v err=%v; want ErrNotYet without asking", ok, err)
	}
	if n := f.requests.Load(); n != 1 {
		t.Errorf("asked %d times, want 1", n)
	}
}

func TestImperialAsksFahrenheit(t *testing.T) {
	f := newFake(t)
	s, _ := newService(f)
	w := berlin
	w.Units = "imperial"
	s.Get(context.Background(), w)
	if u := *f.lastURL.Load(); !strings.Contains(u, "temperature_unit=fahrenheit") {
		t.Errorf("request %s", u)
	}
}

func TestConditionCoversEveryCode(t *testing.T) {
	codes := []int{0, 1, 2, 3, 45, 48, 51, 53, 55, 56, 57, 61, 63, 65, 66, 67, 71, 73, 75, 77, 80, 81, 82, 85, 86, 95, 96, 99}
	for _, code := range codes {
		icon, key := Condition(code, true)
		if key == "weather.unknown" {
			t.Errorf("code %d has no description", code)
		}
		if icon == "" || i18n.T("en", key) == key {
			t.Errorf("code %d: icon %q, key %q not in the locale files", code, icon, key)
		}
	}
	if icon, _ := Condition(0, false); icon != "clear-night" {
		t.Errorf("clear at night: %s", icon)
	}
	if _, key := Condition(42, true); key != "weather.unknown" {
		t.Errorf("unknown code: %s", key)
	}
}
