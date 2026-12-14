package auth

import (
	"slices"
	"sync"
	"time"
)

type limiter struct {
	mu        sync.Mutex
	max       int
	window    time.Duration
	now       func() time.Time
	attempts  map[string][]time.Time
	lastSweep time.Time
}

func newLimiter(maxAttempts int, window time.Duration, now func() time.Time) *limiter {
	return &limiter{max: maxAttempts, window: window, now: now, attempts: map[string][]time.Time{}}
}

func (l *limiter) reserve(keys ...string) (time.Time, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	for _, k := range keys {
		l.attempts[k] = l.recent(now, l.attempts[k])
		if len(l.attempts[k]) >= l.max {
			return now, false
		}
	}
	for _, k := range keys {
		l.attempts[k] = append(l.attempts[k], now)
	}
	return now, true
}

func (l *limiter) release(at time.Time, keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		list := l.attempts[k]
		if i := slices.IndexFunc(list, at.Equal); i >= 0 {
			list = slices.Delete(list, i, i+1)
		}
		if len(list) == 0 {
			delete(l.attempts, k)
		} else {
			l.attempts[k] = list
		}
	}
}

func (l *limiter) recent(now time.Time, list []time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	i := 0
	for i < len(list) && !list[i].After(cutoff) {
		i++
	}
	return list[i:]
}

func (l *limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < l.window {
		return
	}
	l.lastSweep = now
	for k, list := range l.attempts {
		if kept := l.recent(now, list); len(kept) == 0 {
			delete(l.attempts, k)
		} else {
			l.attempts[k] = kept
		}
	}
}
