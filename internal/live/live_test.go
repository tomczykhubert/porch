package live

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const ttl, retry = time.Minute, 2 * time.Minute

// clock is a fake time the tests move by hand.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newStore(c *clock) *Store[int] {
	s := New[int](ttl, retry)
	s.Now = c.now
	return s
}

// counter returns a fetch that answers its call count, and the count itself.
func counter() (Fetch[int], *atomic.Int32) {
	var n atomic.Int32
	return func(context.Context) (int, error) { return int(n.Add(1)), nil }, &n
}

func TestGetServesLastValueAtOnceAndRefreshesStaleInBackground(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	s := newStore(c)
	fetch, _ := counter()

	if e := s.Get("k", fetch); e.Has {
		t.Fatalf("before any fetch: %+v, want no value", e)
	}
	s.Settle()
	if e := s.Get("k", fetch); !e.Has || e.Value != 1 {
		t.Fatalf("after the first fetch: %+v, want 1", e)
	}

	c.t = c.t.Add(ttl)
	if e := s.Get("k", fetch); e.Value != 1 {
		t.Errorf("stale: got %d at once, want the last value 1", e.Value)
	}
	s.Settle()
	if e := s.Peek("k"); e.Value != 2 {
		t.Errorf("after the background refresh: %d, want 2", e.Value)
	}
}

func TestGetStartsOneFetchPerKeyAtATime(t *testing.T) {
	s := newStore(&clock{t: time.Unix(1000, 0)})
	release := make(chan struct{})
	var calls atomic.Int32
	fetch := func(context.Context) (int, error) {
		calls.Add(1)
		<-release
		return 7, nil
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { s.Get("k", fetch) })
	}
	wg.Wait()
	close(release)
	s.Settle()
	if n := calls.Load(); n != 1 {
		t.Errorf("fetches: %d, want 1", n)
	}
}

func TestFailureKeepsLastValueAndWaitsBeforeRetrying(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	s := newStore(c)
	good, _ := counter()
	s.Get("k", good)
	s.Settle()
	first := s.Peek("k")

	var failures atomic.Int32
	failing := func(context.Context) (int, error) { failures.Add(1); return 0, errors.New("down") }
	c.t = c.t.Add(ttl)
	s.Get("k", failing)
	s.Settle()
	e := s.Peek("k")
	if !e.Has || e.Value != first.Value || !e.At.Equal(first.At) || !e.Failed {
		t.Fatalf("after a failure: %+v, want the last value kept and Failed", e)
	}

	c.t = c.t.Add(retry - time.Second)
	s.Get("k", failing)
	s.Settle()
	if n := failures.Load(); n != 1 {
		t.Errorf("attempts within the retry wait: %d, want 1", n)
	}

	c.t = c.t.Add(time.Second)
	s.Get("k", good)
	s.Settle()
	if e := s.Peek("k"); e.Failed || e.Value != 2 {
		t.Errorf("after a success: %+v, want a fresh value and Failed cleared", e)
	}
}

func TestWaitFetchesFirstValueInCaller(t *testing.T) {
	s := newStore(&clock{t: time.Unix(1000, 0)})
	fetch, _ := counter()
	e, err := s.Wait(context.Background(), "k", fetch)
	if err != nil || !e.Has || e.Value != 1 {
		t.Fatalf("got %+v, %v; want the fetched value", e, err)
	}

	release := make(chan struct{})
	slow := func(context.Context) (int, error) { <-release; return 9, nil }
	s.Get("other", slow) // a fetch is now running for "other"
	if _, err := s.Wait(context.Background(), "other", slow); !errors.Is(err, ErrNotYet) {
		t.Errorf("while a fetch runs: %v, want ErrNotYet", err)
	}
	close(release)
	s.Settle()
}

func TestAwaitReturnsWhenTheRunningFetchEnds(t *testing.T) {
	s := newStore(&clock{t: time.Unix(1000, 0)})
	release := make(chan struct{})
	s.Get("k", func(context.Context) (int, error) { <-release; return 7, nil })
	go close(release)
	if e := s.Await(context.Background(), "k"); !e.Has || e.Value != 7 {
		t.Errorf("got %+v, want the value the fetch brought", e)
	}
}

func TestAwaitGivesUpWhenTheContextEnds(t *testing.T) {
	s := newStore(&clock{t: time.Unix(1000, 0)})
	release := make(chan struct{})
	s.Get("k", func(context.Context) (int, error) { <-release; return 7, nil })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if e := s.Await(ctx, "k"); e.Has {
		t.Errorf("got %+v, want nothing yet", e)
	}
	close(release)
	s.Settle()
}

func TestAwaitWithoutARunningFetchReturnsAtOnce(t *testing.T) {
	s := newStore(&clock{t: time.Unix(1000, 0)})
	fetch, _ := counter()
	s.Get("k", fetch)
	s.Settle()
	// A context without a deadline: waiting for anything would hang the test.
	for _, key := range []string{"k", "never asked"} {
		if e := s.Await(context.Background(), key); e.Has != (key == "k") {
			t.Errorf("%s: %+v", key, e)
		}
	}
}

func TestPeekNeverFetches(t *testing.T) {
	s := newStore(&clock{t: time.Unix(1000, 0)})
	if e := s.Peek("k"); e.Has {
		t.Errorf("got %+v, want nothing", e)
	}
	s.Settle() // returns at once: nothing was started
}
