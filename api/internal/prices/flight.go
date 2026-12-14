package prices

import (
	"context"
	"sync"
)

// maxCachedEntries bounds each cache; it restarts when it fills up.
const maxCachedEntries = 10_000

// shared answers a key from its cache or with one request however many callers
// want it. Only successful answers are cached.
type shared[K comparable, V any] struct {
	// slots holds one token per request in flight, across every shared that
	// was given the same channel.
	slots chan struct{}

	mu      sync.Mutex
	cache   map[K]V
	pending map[K]*fetch[V]
}

// fetch is one request in flight, shared by everyone asking for its key.
type fetch[V any] struct {
	done chan struct{}
	// waiters counts the callers still waiting; it is guarded by shared.mu.
	waiters int
	value   V
	reason  Reason
}

func newShared[K comparable, V any](slots chan struct{}) *shared[K, V] {
	return &shared[K, V]{slots: slots, cache: make(map[K]V), pending: make(map[K]*fetch[V])}
}

// get returns the value of a key, or the reason there is none. load runs at
// most once at a time per key.
func (s *shared[K, V]) get(ctx context.Context, key K, load func(context.Context) (V, Reason)) (V, Reason) {
	s.mu.Lock()
	if cached, ok := s.cache[key]; ok {
		s.mu.Unlock()
		return cached, ""
	}
	inFlight, ok := s.pending[key]
	if !ok {
		inFlight = &fetch[V]{done: make(chan struct{})}
		s.pending[key] = inFlight
		// A request already sent outlives a caller that gives up, so it
		// still fills the cache for the others.
		go s.run(context.WithoutCancel(ctx), key, inFlight, load)
	}
	inFlight.waiters++
	s.mu.Unlock()

	select {
	case <-inFlight.done:
		return inFlight.value, inFlight.reason
	case <-ctx.Done():
		s.mu.Lock()
		inFlight.waiters--
		s.mu.Unlock()
		var none V
		return none, ReasonSourceUnavailable
	}
}

func (s *shared[K, V]) run(ctx context.Context, key K, inFlight *fetch[V], load func(context.Context) (V, Reason)) {
	// Time spent waiting for a slot does not count against the request.
	s.slots <- struct{}{}
	defer func() { <-s.slots }()
	if s.abandoned(key, inFlight) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	inFlight.value, inFlight.reason = load(ctx)

	s.mu.Lock()
	defer s.mu.Unlock()
	if inFlight.reason == "" {
		if len(s.cache) >= maxCachedEntries {
			clear(s.cache)
		}
		s.cache[key] = inFlight.value
	}
	delete(s.pending, key)
	close(inFlight.done)
}

// hasPending reports whether a request for any key is still in flight or queued.
func (s *shared[K, V]) hasPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending) > 0
}

// abandoned drops a request that reached its turn with nobody left waiting, so
// a slow source cannot leave a backlog ahead of new callers.
func (s *shared[K, V]) abandoned(key K, inFlight *fetch[V]) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if inFlight.waiters > 0 {
		return false
	}
	inFlight.reason = ReasonSourceUnavailable
	delete(s.pending, key)
	close(inFlight.done)
	return true
}
