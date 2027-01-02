package ws

import (
	"sync"
	"time"
)

// rateLimiter is a small, mutex-guarded token bucket for per-connection throttling.
type rateLimiter struct {
	mu       sync.Mutex
	rate     float64 // tokens refilled per second
	burst    float64 // maximum tokens stored
	tokens   float64
	lastTime time.Time
	now      func() time.Time
}

func newRateLimiter(ratePerSec float64, burst float64) *rateLimiter {
	now := time.Now
	return &rateLimiter{
		rate:     ratePerSec,
		burst:    burst,
		tokens:   burst,
		lastTime: now(),
		now:      now,
	}
}

// Allow consumes one token and returns true if the action is within the rate limit.
func (l *rateLimiter) Allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	elapsed := now.Sub(l.lastTime).Seconds()
	l.lastTime = now

	if elapsed > 0 {
		l.tokens += elapsed * l.rate
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
	}

	if l.tokens < 1 {
		return false
	}
	l.tokens--
	return true
}
