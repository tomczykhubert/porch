package config

import (
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Store holds the current configuration; readers always get a complete, valid one.
type Store struct{ p atomic.Pointer[Config] }

// NewStore returns a store holding c.
func NewStore(c *Config) *Store {
	s := &Store{}
	s.p.Store(c)
	return s
}

// Current returns the configuration in effect. Callers must not modify it.
func (s *Store) Current() *Config { return s.p.Load() }

// Set replaces the configuration.
func (s *Store) Set(c *Config) { s.p.Store(c) }

// DefaultSettle is how long Watcher waits after the last file-system event before reading the
// file, so one save that arrives as several events (write, chmod, rename) is read once, whole.
const DefaultSettle = 150 * time.Millisecond

// Watcher keeps a Store in step with the config file. It is woken by file-system events and
// does nothing in between. It watches the file's directory, not the file, so replacing the file
// (editors and Ansible write a new file and rename it), deleting and recreating it, and
// Kubernetes' symlink swaps are all seen. A changed file that is invalid is logged and the
// current configuration kept. Where events do not arrive (some network file systems), a
// restart applies changes.
type Watcher struct {
	Path   string
	Store  *Store
	Logger *slog.Logger
	Settle time.Duration // default DefaultSettle

	mu      sync.Mutex
	last    [sha256.Size]byte
	missing bool
	readErr string
}

// Load reads the file once at start. A missing file gives the default configuration (an
// empty page) so a first run shows something; an invalid file is an error, so the server
// refuses to start rather than run with a config the deployer did not write.
func (w *Watcher) Load() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	data, err := os.ReadFile(w.Path)
	if errors.Is(err, fs.ErrNotExist) {
		w.missing = true
		w.Logger.Warn("no config file, starting with an empty page; it is picked up when it appears", "path", w.Path)
		w.Store.Set(Default())
		return nil
	}
	if err != nil {
		return err
	}
	c, err := Parse(w.Path, data)
	if err != nil {
		return err
	}
	w.last = sha256.Sum256(data)
	w.Store.Set(c)
	return nil
}

// Run watches the file's directory until ctx ends. If watching is impossible (the directory
// does not exist, or the system refuses), it logs that changes need a restart and returns.
func (w *Watcher) Run(ctx context.Context) {
	settle := w.Settle
	if settle <= 0 {
		settle = DefaultSettle
	}
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		w.Logger.Warn("cannot watch the config file; restart to apply changes", "err", err)
		return
	}
	defer fw.Close()
	dir := filepath.Dir(w.Path)
	if err := fw.Add(dir); err != nil {
		w.Logger.Warn("cannot watch the config directory; restart to apply changes", "dir", dir, "err", err)
		return
	}
	w.Logger.Info("watching the config file for changes", "path", w.Path)

	var timer *time.Timer
	var fire <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case _, ok := <-fw.Events:
			if !ok {
				return
			}
			// Any change in the directory may concern the file (renames, symlink swaps);
			// Check compares the content, so unrelated events cost one read.
			if timer == nil {
				timer = time.NewTimer(settle)
			} else {
				timer.Reset(settle)
			}
			fire = timer.C
		case <-fire:
			fire = nil
			w.Check()
		case err, ok := <-fw.Errors:
			if !ok {
				return
			}
			w.Logger.Warn("config watcher error", "err", err)
		}
	}
}

// Check reloads the file if its content changed. An invalid file is logged and the current
// configuration kept; so is a file that disappeared. The same problem is logged once.
func (w *Watcher) Check() {
	w.mu.Lock()
	defer w.mu.Unlock()
	data, err := os.ReadFile(w.Path)
	if errors.Is(err, fs.ErrNotExist) {
		if !w.missing {
			w.Logger.Warn("config file is gone; keeping the current config", "path", w.Path)
		}
		w.missing = true
		return
	}
	w.missing = false
	if err != nil {
		if err.Error() != w.readErr {
			w.Logger.Error("cannot read config file; keeping the current config", "path", w.Path, "err", err)
		}
		w.readErr = err.Error()
		return
	}
	w.readErr = ""
	sum := sha256.Sum256(data)
	if sum == w.last {
		return
	}
	w.last = sum
	c, err := Parse(w.Path, data)
	if err != nil {
		w.logInvalid(err)
		return
	}
	w.Store.Set(c)
	w.Logger.Info("config reloaded", "path", w.Path)
}

// logInvalid logs one record per problem, so each stays readable in a log viewer.
func (w *Watcher) logInvalid(err error) {
	var errs *Errors
	if !errors.As(err, &errs) {
		w.Logger.Error("config not reloaded; keeping the current config", "path", w.Path, "err", err)
		return
	}
	_ = errs.Error() // sorts by position
	w.Logger.Error("config not reloaded; keeping the current config", "path", w.Path, "problems", len(errs.List))
	for _, e := range errs.List {
		w.Logger.Error("config problem", "line", e.Line, "column", e.Column, "key", e.Path, "problem", e.Msg)
	}
}
