package web

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// subRateLimiter is a small per-IP throttle for subscription endpoints. A
// leaked subscription URL should not allow unbounded scraping; honest clients
// poll every few hours and stay far below the limit.
type subRateLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	window time.Duration
	limit  int
}

func newSubRateLimiter() *subRateLimiter {
	return &subRateLimiter{hits: make(map[string][]time.Time), window: time.Minute, limit: 120}
}

func (l *subRateLimiter) allow(key string) bool {
	if l == nil {
		return true
	}
	key = strings.TrimSpace(key)
	if key == "" {
		key = "unknown"
	}
	now := time.Now()
	cutoff := now.Add(-l.window)
	l.mu.Lock()
	defer l.mu.Unlock()
	list := l.hits[key]
	kept := list[:0]
	for _, t := range list {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	// Bound memory under distributed spray: drop stale keys when the map grows.
	if len(l.hits) > 4096 {
		for k, v := range l.hits {
			if len(v) == 0 || !v[len(v)-1].After(cutoff) {
				delete(l.hits, k)
			}
		}
	}
	return true
}

func (s *Server) subscriptionAllowed(r *http.Request) bool {
	return s.subLimiter.allow(s.clientIP(r))
}
