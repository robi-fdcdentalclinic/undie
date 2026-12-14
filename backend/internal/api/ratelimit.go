package api

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type loginAttemptBucket struct {
	failures int
	resetAt  time.Time
}

// loginLimiter throttles repeated failed login attempts per client IP and login.
type loginLimiter struct {
	mu      sync.Mutex
	maxFail int
	window  time.Duration
	nowFn   func() time.Time
	buckets map[string]loginAttemptBucket
}

func newLoginLimiter(maxFail int, window time.Duration) *loginLimiter {
	if maxFail <= 0 {
		maxFail = 10
	}
	if window <= 0 {
		window = 5 * time.Minute
	}
	return &loginLimiter{
		maxFail: maxFail,
		window:  window,
		nowFn:   time.Now,
		buckets: make(map[string]loginAttemptBucket),
	}
}

func (l *loginLimiter) check(ip, login string) (time.Duration, bool) {
	if l == nil {
		return 0, true
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.nowFn()
	if wait, ok := l.checkKey(now, bucketKey(ip, login), l.maxFail); !ok {
		return wait, false
	}
	if wait, ok := l.checkKey(now, bucketKey(ip, "*"), l.maxFail*3); !ok {
		return wait, false
	}
	return 0, true
}

func (l *loginLimiter) checkKey(now time.Time, key string, limit int) (time.Duration, bool) {
	b, exists := l.buckets[key]
	if !exists {
		return 0, true
	}
	if !now.Before(b.resetAt) {
		delete(l.buckets, key)
		return 0, true
	}
	if b.failures >= limit {
		return b.resetAt.Sub(now), false
	}
	return 0, true
}

func (l *loginLimiter) recordFailure(ip, login string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.nowFn()
	if len(l.buckets) > 2000 {
		for k, b := range l.buckets {
			if !now.Before(b.resetAt) {
				delete(l.buckets, k)
			}
		}
	}
	l.incKey(now, bucketKey(ip, login))
	l.incKey(now, bucketKey(ip, "*"))
}

func (l *loginLimiter) incKey(now time.Time, key string) {
	b, exists := l.buckets[key]
	if !exists || !now.Before(b.resetAt) {
		l.buckets[key] = loginAttemptBucket{
			failures: 1,
			resetAt:  now.Add(l.window),
		}
		return
	}
	b.failures++
	l.buckets[key] = b
}

func (l *loginLimiter) reset(ip, login string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.buckets, bucketKey(ip, login))
}

func bucketKey(ip, login string) string {
	return strings.TrimSpace(ip) + "|" + strings.ToLower(strings.TrimSpace(login))
}

func clientIP(r *http.Request) string {
	if ip := firstForwardedValue(r.Header.Get("X-Forwarded-For")); ip != "" {
		return ip
	}
	if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
		return ip
	}
	if host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr)); err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
