// Package live keeps values that the server fetches from elsewhere (an app's widget figures, the
// weather, whether a tile's app answers) and serves the last one at once. A stale value is
// refreshed by one background fetch per key, so a viewer never waits for an upstream once there is
// a value, and many tabs opening together cause one request, not many. After a failure the last
// good value stays and the next attempt waits.
//
// The store is generic because three kinds of value (widget fields, a weather reading, a tile
// state) share exactly this algorithm; a copy per kind is what it replaces.
package live

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Fetch gets a fresh value; an error keeps the last good one.
type Fetch[T any] func(ctx context.Context) (T, error)

// Entry is what the store knows about one key.
type Entry[T any] struct {
	Value  T
	Has    bool      // a good value exists
	At     time.Time // when Value was fetched
	Failed bool      // the last attempt failed
}

// ErrNotYet means there is no value yet and none can be fetched now: a fetch is under way, or the
// last attempt failed too recently.
var ErrNotYet = errors.New("no value yet")

// Store keeps one entry per key. Use New.
type Store[T any] struct {
	Now func() time.Time // replaceable in tests

	ttl, retry time.Duration
	bg         sync.WaitGroup

	mu   sync.Mutex
	keys map[string]*state[T]
}

type state[T any] struct {
	entry    Entry[T]
	fetching bool
	done     chan struct{} // closed when the running fetch ends
	tried    time.Time     // the last attempt, for retry
}

// New returns a store whose values are refreshed once older than ttl, and which waits retry after
// a failed attempt before the next one.
func New[T any](ttl, retry time.Duration) *Store[T] {
	return &Store[T]{Now: time.Now, ttl: ttl, retry: retry, keys: map[string]*state[T]{}}
}

// Peek returns what is known about key without fetching anything.
func (s *Store[T]) Peek(key string) Entry[T] {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.keys[key]; ok {
		return st.entry
	}
	return Entry[T]{}
}

// Get returns what is known about key at once, and starts one background fetch if it is due.
func (s *Store[T]) Get(key string, fetch Fetch[T]) Entry[T] {
	e, due := s.claim(key)
	if due {
		s.bg.Go(func() { _ = s.run(context.Background(), key, fetch) })
	}
	return e
}

// Wait is Get for a caller that needs a first value: with none yet and a fetch due, it fetches in
// the caller and returns the result or the fetch's error. With none and no fetch due, it returns
// ErrNotYet.
func (s *Store[T]) Wait(ctx context.Context, key string, fetch Fetch[T]) (Entry[T], error) {
	e, due := s.claim(key)
	switch {
	case e.Has && due:
		s.bg.Go(func() { _ = s.run(context.Background(), key, fetch) })
		return e, nil
	case e.Has:
		return e, nil
	case due:
		err := s.run(ctx, key, fetch)
		return s.Peek(key), err
	default:
		return e, ErrNotYet
	}
}

// Await returns what is known about key once the fetch running for it has ended, or when ctx ends,
// whichever comes first; with no fetch running it returns at once. It lets a caller that has just
// started a fetch with Get give it a moment, without ever waiting longer than it chose to.
func (s *Store[T]) Await(ctx context.Context, key string) Entry[T] {
	s.mu.Lock()
	var done chan struct{}
	if st, ok := s.keys[key]; ok && st.fetching {
		done = st.done
	}
	s.mu.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
		}
	}
	return s.Peek(key)
}

// Settle waits for the background fetches started so far (for tests).
func (s *Store[T]) Settle() { s.bg.Wait() }

// claim returns the entry for key and whether a fetch is due; a due fetch is marked as running, so
// no other caller starts one.
func (s *Store[T]) claim(key string) (Entry[T], bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.keys[key]
	if !ok {
		st = &state[T]{}
		s.keys[key] = st
	}
	now := s.Now()
	stale := !st.entry.Has || now.Sub(st.entry.At) >= s.ttl
	waiting := st.entry.Failed && now.Sub(st.tried) < s.retry
	due := stale && !st.fetching && !waiting
	if due {
		st.fetching, st.done, st.tried = true, make(chan struct{}), now
	}
	return st.entry, due
}

// run fetches a value for key and records the outcome.
func (s *Store[T]) run(ctx context.Context, key string, fetch Fetch[T]) error {
	v, err := fetch(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.keys[key]
	st.fetching = false
	defer close(st.done) // after the outcome is recorded, so Await sees it
	if err != nil {
		st.entry.Failed = true
		return err
	}
	st.entry = Entry[T]{Value: v, Has: true, At: s.Now()}
	return nil
}
