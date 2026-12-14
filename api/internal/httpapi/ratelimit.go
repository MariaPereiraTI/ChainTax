package httpapi

import (
	"sync"
	"time"
)

type rateBucket struct {
	start time.Time
	count int
}

// rateLimiter is a fixed-window counter per key. A zero limit disables it.
type rateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	now       func() time.Time
	buckets   map[string]*rateBucket
	lastSweep time.Time
}

func newRateLimiter(limit int, window time.Duration, now func() time.Time) *rateLimiter {
	return &rateLimiter{
		limit:   limit,
		window:  window,
		now:     now,
		buckets: make(map[string]*rateBucket),
	}
}

func (l *rateLimiter) disabled() bool {
	return l.limit <= 0
}

// allow reports whether key may proceed and, when blocked, how long until the
// current window resets.
func (l *rateLimiter) allow(key string) (time.Duration, bool) {
	if l.disabled() {
		return 0, true
	}
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.sweepLocked(now)
	bucket := l.buckets[key]
	if bucket == nil || now.Sub(bucket.start) >= l.window {
		l.buckets[key] = &rateBucket{start: now, count: 1}
		return 0, true
	}
	if bucket.count >= l.limit {
		return bucket.start.Add(l.window).Sub(now), false
	}
	bucket.count++
	return 0, true
}

func (l *rateLimiter) sweepLocked(now time.Time) {
	if now.Sub(l.lastSweep) < l.window {
		return
	}
	l.lastSweep = now
	for key, bucket := range l.buckets {
		if now.Sub(bucket.start) >= l.window {
			delete(l.buckets, key)
		}
	}
}
