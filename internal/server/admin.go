package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const adminCookieName = "filmkvall_admin"

const (
	adminLoginWindow = time.Minute
	adminLoginLimit  = 5
)

type adminAttempts struct {
	failures int
	until    time.Time
}

type adminLogin struct {
	username, password [sha256.Size]byte
	mu                 sync.Mutex
	attempts           map[string]adminAttempts
	sweepAt            time.Time
}

func newAdminLogin(username, password string) *adminLogin {
	if username == "" || password == "" {
		return nil
	}
	return &adminLogin{
		username: sha256.Sum256([]byte(username)),
		password: sha256.Sum256([]byte(password)),
		attempts: make(map[string]adminAttempts),
	}
}

func (a *adminLogin) check(username, password, remote string, now time.Time) int {
	u := sha256.Sum256([]byte(username))
	p := sha256.Sum256([]byte(password))
	valid := subtle.ConstantTimeCompare(u[:], a.username[:]) & subtle.ConstantTimeCompare(p[:], a.password[:])

	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !now.Before(a.sweepAt) {
		for ip, attempt := range a.attempts {
			if !now.Before(attempt.until) {
				delete(a.attempts, ip)
			}
		}
		a.sweepAt = now.Add(adminLoginWindow)
	}
	attempt := a.attempts[host]
	if !now.Before(attempt.until) {
		attempt = adminAttempts{until: now.Add(adminLoginWindow)}
	}
	if attempt.failures >= adminLoginLimit {
		return http.StatusTooManyRequests
	}
	if valid == 1 {
		delete(a.attempts, host)
		return http.StatusOK
	}
	attempt.failures++
	a.attempts[host] = attempt
	return http.StatusUnauthorized
}

func (s *Server) adminRoutes() http.Handler {
	if s.admin == nil {
		return http.NotFoundHandler()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /admin/login", s.handleAdminLoginForm)
	mux.HandleFunc("POST /admin/login", s.handleAdminLogin)
	mux.HandleFunc("GET /admin", s.requireAdmin(s.handleAdmin))
	mux.HandleFunc("POST /admin/logout", s.requireAdmin(s.handleAdminLogout))
	return sameOrigin(mux, func(r *http.Request) string {
		if s.adminHTTPS(r) {
			return "https"
		}
		return "http"
	})
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if c, err := r.Cookie(adminCookieName); err == nil {
			ok, err := s.Auth.AdminSessionValid(r.Context(), c.Value)
			if err != nil {
				serverError(w, err)
				return
			}
			if ok {
				next(w, r)
				return
			}
		}
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
	}
}

func (s *Server) renderAdminLogin(w http.ResponseWriter, status int, msg string) {
	s.render(w, status, "admin-login", map[string]any{
		"Title": "Admininloggning", "BodyClass": "is-auth", "Error": msg,
	})
}

func (s *Server) handleAdminLoginForm(w http.ResponseWriter, r *http.Request) {
	s.renderAdminLogin(w, http.StatusOK, "")
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		s.renderAdminLogin(w, http.StatusBadRequest, "Ogiltigt formulär.")
		return
	}
	switch s.admin.check(r.PostForm.Get("username"), r.PostForm.Get("password"), r.RemoteAddr, s.Auth.Now()) {
	case http.StatusUnauthorized:
		s.renderAdminLogin(w, http.StatusUnauthorized, "Fel användarnamn eller lösenord.")
		return
	case http.StatusTooManyRequests:
		s.renderAdminLogin(w, http.StatusTooManyRequests, "För många försök. Vänta en minut och försök igen.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if c, err := r.Cookie(adminCookieName); err == nil {
		if err := s.Auth.DeleteAdminSession(r.Context(), c.Value); err != nil {
			serverError(w, err)
			return
		}
	}
	tok, exp, err := s.Auth.CreateAdminSession(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	cookie := s.adminCookie(r)
	cookie.Value, cookie.Expires = tok, exp
	http.SetCookie(w, &cookie)
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	c, _ := r.Cookie(adminCookieName) // requireAdmin already checked it.
	if err := s.Auth.DeleteAdminSession(r.Context(), c.Value); err != nil {
		serverError(w, err)
		return
	}
	cookie := s.adminCookie(r)
	cookie.MaxAge = -1
	http.SetCookie(w, &cookie)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

func (s *Server) adminCookie(r *http.Request) http.Cookie {
	return http.Cookie{Name: adminCookieName, Path: "/admin", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: s.adminHTTPS(r)}
}

func (s *Server) adminHTTPS(r *http.Request) bool { return s.Cfg.CookieSecure || r.TLS != nil }

func (s *Server) handleAdmin(w http.ResponseWriter, r *http.Request) {
	d, err := s.Game.AdminDashboard(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	s.render(w, http.StatusOK, "admin", map[string]any{
		"Title": "Admin", "BodyClass": "page-admin", "Dashboard": d,
	})
}

func svDecimal(n float64) string {
	return strings.Replace(strconv.FormatFloat(n, 'f', 1, 64), ".", ",", 1)
}
