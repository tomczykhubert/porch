package config

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuffer is a log sink safe for the watcher's goroutine and the test to share.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) peek() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func (s *syncBuffer) take() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.b.String()
	s.b.Reset()
	return out
}

type watchFixture struct {
	t     *testing.T
	path  string
	w     *Watcher
	store *Store
	log   *syncBuffer
}

func newWatchFixture(t *testing.T) *watchFixture {
	f := &watchFixture{t: t, path: filepath.Join(t.TempDir(), "porch.yaml"), store: &Store{}, log: &syncBuffer{}}
	f.w = &Watcher{Path: f.path, Store: f.store, Logger: slog.New(slog.NewTextHandler(f.log, nil)), Settle: 20 * time.Millisecond}
	return f
}

// write replaces the file the way editors and Ansible do: a new file renamed over the old one.
func (f *watchFixture) write(content string) {
	f.t.Helper()
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Rename(tmp, f.path); err != nil {
		f.t.Fatal(err)
	}
}

func (f *watchFixture) logged() string { return f.log.take() }

// waitFor polls cond until it holds or 3 s pass; file-system events arrive asynchronously.
func (f *watchFixture) waitFor(what string, cond func() bool) {
	f.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			f.t.Fatalf("timed out waiting for %s; log:\n%s", what, f.logged())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWatcher(t *testing.T) {
	f := newWatchFixture(t)

	// No file at start: the default config and a warning.
	if err := f.w.Load(); err != nil {
		t.Fatal(err)
	}
	if c := f.store.Current(); c.Locale != "en" || len(c.Tabs) != 0 {
		t.Fatalf("default config expected, got %+v", c)
	}
	if !strings.Contains(f.logged(), "no config file") {
		t.Error("missing file not logged")
	}

	// The file appears: picked up.
	f.write("version: 1\nlocale: pl\n")
	f.w.Check()
	if got := f.store.Current().Locale; got != "pl" {
		t.Fatalf("after the file appeared: locale %q", got)
	}
	if !strings.Contains(f.logged(), "config reloaded") {
		t.Error("reload not logged")
	}

	// Unchanged content: nothing happens.
	before := f.store.Current()
	f.w.Check()
	if f.store.Current() != before || f.logged() != "" {
		t.Error("unchanged file reloaded")
	}

	// A broken edit keeps the last good config and logs every problem.
	f.write("version: 1\nlocale: pl\ntheme: drak\nsites:\n  - name: A\n    url: a.example\n")
	f.w.Check()
	if f.store.Current() != before {
		t.Error("broken config replaced the good one")
	}
	log := f.logged()
	for _, want := range []string{"config not reloaded", "problems=2", "line=3 column=8 key=theme", "drak", "line=6 column=10 key=sites[0].url", "is not a URL"} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	// The same broken content is not reported again on the next check.
	f.w.Check()
	if f.logged() != "" {
		t.Error("the same broken file was reported twice")
	}

	// Fixed: applied.
	f.write("version: 1\nlocale: en\ntabs:\n  - name: Home\n")
	f.w.Check()
	if c := f.store.Current(); c.Locale != "en" || len(c.Tabs) != 1 {
		t.Fatalf("after the fix: %+v", c)
	}

	// Deleted: keep the current config, warn once.
	current := f.store.Current()
	if err := os.Remove(f.path); err != nil {
		t.Fatal(err)
	}
	f.w.Check()
	f.w.Check()
	if f.store.Current() != current {
		t.Error("config dropped when the file disappeared")
	}
	if n := strings.Count(f.logged(), "config file is gone"); n != 1 {
		t.Errorf("deletion warned %d times, want 1", n)
	}
}

func TestWatcherLoadRefusesInvalidFile(t *testing.T) {
	f := newWatchFixture(t)
	f.write("version: 1\ntheme: drak\n")
	err := f.w.Load()
	if err == nil || !strings.Contains(err.Error(), `unknown value "drak"`) {
		t.Errorf("want a validation error, got %v", err)
	}
}

// End to end with real file-system events: edits are applied without calling Check.
func TestWatcherRunFollowsTheFile(t *testing.T) {
	f := newWatchFixture(t)
	f.write("version: 1\nlocale: en\n")
	if err := f.w.Load(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.w.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	f.waitFor("the watcher to start", func() bool { return strings.Contains(f.log.peek(), "watching the config file") })

	f.write("version: 1\nlocale: pl\n")
	f.waitFor("the edit to apply", func() bool { return f.store.Current().Locale == "pl" })

	good := f.store.Current()
	f.write("version: 1\nlocale: xx\n")
	f.waitFor("the broken edit to be reported", func() bool { return strings.Contains(f.log.peek(), "config problem") })
	if f.store.Current() != good {
		t.Error("a broken edit replaced the config")
	}

	// Deleted, then recreated: still watched (the directory is watched, not the file).
	if err := os.Remove(f.path); err != nil {
		t.Fatal(err)
	}
	f.waitFor("the deletion to be noticed", func() bool { return strings.Contains(f.log.peek(), "config file is gone") })
	f.write("version: 1\nlocale: en\ntheme: dark\n")
	f.waitFor("the recreated file to apply", func() bool { return f.store.Current().Theme == "dark" })
}

func TestWatcherRunWithoutDirectory(t *testing.T) {
	f := newWatchFixture(t)
	f.w.Path = filepath.Join(t.TempDir(), "missing-dir", "porch.yaml")
	if err := f.w.Load(); err != nil {
		t.Fatal(err)
	}
	f.w.Run(context.Background()) // returns at once
	if log := f.logged(); !strings.Contains(log, "restart to apply changes") {
		t.Errorf("log:\n%s", log)
	}
}
