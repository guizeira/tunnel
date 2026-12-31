package main

import (
	"sync"
	"time"
)

// wsLimiter guards against WebSocket-connect DoS: an attacker that opens a
// WS keeps the tunnel alive for the idle TTL (10 min), so unlimited opens
// would eventually exhaust registry memory.
//
// Two layers:
//   - per-IP rolling window: at most maxPerIP opens per window
//   - global cap on the registry: handleWS checks reg.count() < maxTunnels
//
// GC runs opportunistically every 5 minutes.
type wsLimiter struct {
	maxPerIP int
	window   time.Duration

	mu     sync.Mutex
	opens  map[string][]time.Time
	lastGC time.Time
}

func newWSLimiter(maxPerIP int, window time.Duration) *wsLimiter {
	return &wsLimiter{
		maxPerIP: maxPerIP,
		window:   window,
		opens:    make(map[string][]time.Time),
		lastGC:   time.Now(),
	}
}

func (l *wsLimiter) Allow(ip string) bool {
	now := time.Now()
	cutoff := now.Add(-l.window)

	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastGC) > 5*time.Minute {
		for k, ts := range l.opens {
			if len(ts) == 0 || ts[len(ts)-1].Before(cutoff) {
				delete(l.opens, k)
			}
		}
		l.lastGC = now
	}

	ts := l.opens[ip]
	kept := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.maxPerIP {
		l.opens[ip] = kept
		return false
	}
	kept = append(kept, now)
	l.opens[ip] = kept
	return true
}
