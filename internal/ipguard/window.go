package ipguard

import "time"

// Window tracks the last time each source was seen and answers how many unique
// sources were active within a sliding span. It is intentionally tiny: the
// global guard polls a few times per minute and keeps only recent keys.
type Window struct {
	seen map[string]time.Time
}

func NewWindow() *Window {
	return &Window{seen: make(map[string]time.Time)}
}

// Add records keys at the given time. Empty keys are ignored.
func (w *Window) Add(keys []string, at time.Time) {
	if w == nil {
		return
	}
	if w.seen == nil {
		w.seen = make(map[string]time.Time)
	}
	for _, k := range keys {
		if k == "" {
			continue
		}
		w.seen[k] = at
	}
}

// Count returns unique keys whose last sighting is newer than now-span.
func (w *Window) Count(now time.Time, span time.Duration) int {
	if w == nil || span <= 0 {
		return 0
	}
	cutoff := now.Add(-span)
	n := 0
	for _, t := range w.seen {
		if t.After(cutoff) {
			n++
		}
	}
	return n
}

// Prune drops keys older than retain to bound memory.
func (w *Window) Prune(now time.Time, retain time.Duration) {
	if w == nil || len(w.seen) == 0 || retain <= 0 {
		return
	}
	cutoff := now.Add(-retain)
	for k, t := range w.seen {
		if t.Before(cutoff) {
			delete(w.seen, k)
		}
	}
}
