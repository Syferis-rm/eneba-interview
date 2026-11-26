package auth

import (
	"sync"
	"time"
)

// RateLimiter allows `limit` attempts per key (client IP) per window.
//
// A fixed window in memory is the simplest limiter that stops password
// guessing. Its limits: it resets when the server restarts, and each
// server instance counts separately. With one Render instance that's
// fine; several instances would need a shared store (Postgres or Redis).
type RateLimiter struct {
	limit  int
	window time.Duration
	now    func() time.Time // replaceable in tests

	mu      sync.Mutex
	entries map[string]*bucket
}

type bucket struct {
	count int
	start time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{limit: limit, window: window, now: time.Now, entries: map[string]*bucket{}}
}

// Allow records an attempt and reports whether it is within the limit.
// When it isn't, retryAfter says when the window resets.
func (l *RateLimiter) Allow(key string) (ok bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()

	// Drop expired buckets once the map gets big, so an attacker rotating
	// IPs can't grow memory without bound.
	if len(l.entries) > 10_000 {
		for k, b := range l.entries {
			if now.Sub(b.start) >= l.window {
				delete(l.entries, k)
			}
		}
	}

	b, found := l.entries[key]
	if !found || now.Sub(b.start) >= l.window {
		l.entries[key] = &bucket{count: 1, start: now}
		return true, 0
	}
	if b.count >= l.limit {
		return false, b.start.Add(l.window).Sub(now)
	}
	b.count++
	return true, 0
}
