package server

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// limiter counts events per client IP in a fixed window (in memory, like the
// admin login). Used for player login failures, registrations and invite
// attempts.
type limiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	hits    map[string]limitEntry
	sweepAt time.Time
}

type limitEntry struct {
	n     int
	until time.Time
}

func newLimiter(limit int, window time.Duration, now func() time.Time) *limiter {
	return &limiter{limit: limit, window: window, now: now, hits: map[string]limitEntry{}}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (l *limiter) entry(ip string, now time.Time) limitEntry {
	if !now.Before(l.sweepAt) {
		for k, e := range l.hits {
			if !now.Before(e.until) {
				delete(l.hits, k)
			}
		}
		l.sweepAt = now.Add(l.window)
	}
	e := l.hits[ip]
	if !now.Before(e.until) {
		e = limitEntry{until: now.Add(l.window)}
	}
	return e
}

// blocked reports whether the IP has used up its window.
func (l *limiter) blocked(r *http.Request) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.entry(clientIP(r), l.now()).n >= l.limit
}

// hit counts one event for the IP.
func (l *limiter) hit(r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ip := clientIP(r)
	e := l.entry(ip, l.now())
	e.n++
	l.hits[ip] = e
}

// reset forgets the IP (after a successful login).
func (l *limiter) reset(r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, clientIP(r))
}

// take counts an attempt only if there is room in the window. The check
// and increment are atomic so parallel requests share the same budget.
func (l *limiter) take(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entry(key, l.now())
	if e.n >= l.limit {
		return false
	}
	e.n++
	l.hits[key] = e
	return true
}

// Limits per IP. Login counts failures; registration counts every attempt;
// invites count unknown/used tokens and every accept.
const (
	loginLimit   = 10
	loginWindow  = time.Minute
	signupLimit  = 10
	signupWindow = time.Hour
	inviteLimit  = 20
	inviteWindow = 10 * time.Minute
)

func (s *Server) loginLimited(r *http.Request) bool { return s.loginLim.blocked(r) }
func (s *Server) loginFailed(r *http.Request)       { s.loginLim.hit(r) }
func (s *Server) loginOK(r *http.Request)           { s.loginLim.reset(r) }
