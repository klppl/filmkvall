package server

import (
	"context"
	"crypto/sha256"
	"errors"
	"unicode"
	"unicode/utf8"

	"crypto/subtle"
	"filmkvall/internal/auth"
	"filmkvall/internal/config"
	"filmkvall/internal/game"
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
	mux.HandleFunc("POST /admin/konton", s.requireAdmin(s.handleAdminCreateUser))
	mux.HandleFunc("POST /admin/konton/{id}/aterstall", s.requireAdmin(s.handleAdminReset))
	mux.HandleFunc("POST /admin/koder", s.requireAdmin(s.handleAdminCreateCode))
	mux.HandleFunc("POST /admin/koder/{id}/aterkalla", s.requireAdmin(s.handleAdminRevokeCode))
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

// adminUserRow is one account in /admin with the login method's status.
type adminUserRow struct {
	game.AdminUser
	Status string
}

type adminCodeRow struct {
	auth.SignupCode
	State string
}

// renderAdmin renders the dashboard. Admin actions render it directly (no
// redirect) so a one-time secret in notice is never stored anywhere.
func (s *Server) renderAdmin(w http.ResponseWriter, status int, notice *AdminNotice, msg string, form map[string]string) {
	ctx := context.Background()
	d, err := s.Game.AdminDashboard(ctx)
	if err != nil {
		serverError(w, err)
		return
	}
	users := make([]adminUserRow, 0, len(d.Users))
	for _, u := range d.Users {
		users = append(users, adminUserRow{AdminUser: u, Status: s.method.AdminStatus(u)})
	}
	codes, err := s.Auth.SignupCodes(ctx)
	if err != nil {
		serverError(w, err)
		return
	}
	now := s.Auth.Now()
	rows := make([]adminCodeRow, 0, len(codes))
	for _, c := range codes {
		rows = append(rows, adminCodeRow{SignupCode: c, State: c.Status(now)})
	}
	if form == nil {
		form = map[string]string{}
	}
	s.render(w, status, "admin", map[string]any{
		"Title": "Admin", "BodyClass": "page-admin", "Dashboard": d, "Users": users, "Codes": rows,
		"Notice": notice, "Error": msg, "Form": form, "Signup": s.Cfg.Signup, "Method": s.method.Name(),
	})
}

func (s *Server) handleAdmin(w http.ResponseWriter, r *http.Request) {
	s.renderAdmin(w, http.StatusOK, nil, "", nil)
}

func adminForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ogiltigt formulär.", http.StatusBadRequest)
		return false
	}
	return true
}

// handleAdminCreateUser is "Skapa konto": always available to the admin,
// whatever SIGNUP says.
func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	if !adminForm(w, r) {
		return
	}
	form := map[string]string{"username": r.PostForm.Get("username"), "name": r.PostForm.Get("name"), "email": r.PostForm.Get("email")}
	username, err := auth.NormalizeUsername(form["username"])
	if err != nil {
		s.renderAdmin(w, http.StatusBadRequest, nil, "Användarnamnet ska vara 3–32 tecken: a–z, 0–9, punkt, understreck eller bindestreck.", form)
		return
	}
	name := form["name"]
	if strings.TrimSpace(name) == "" {
		name = username
	}
	if name, err = auth.CleanDisplayName(name); err != nil {
		s.renderAdmin(w, http.StatusBadRequest, nil, displayNameMsg(err), form)
		return
	}
	cred, msg := s.method.ParseAdminCreate(r)
	if msg != "" {
		s.renderAdmin(w, http.StatusBadRequest, nil, msg, form)
		return
	}
	u, err := s.createAccount(r.Context(), username, name, cred, nil)
	if errors.Is(err, auth.ErrUsernameTaken) {
		s.renderAdmin(w, http.StatusConflict, nil, "Användarnamnet är upptaget.", form)
		return
	}
	if errors.Is(err, auth.ErrEmailTaken) {
		s.renderAdmin(w, http.StatusConflict, nil, "Mejladressen används redan av ett annat konto.", form)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	n, err := s.method.AdminCreated(r.Context(), u, cred)
	if err != nil {
		serverError(w, err)
		return
	}
	s.renderAdmin(w, http.StatusOK, &n, "", nil)
}

// handleAdminReset is "Återställ": the login method resets the credential
// and ends the user's sessions.
func (s *Server) handleAdminReset(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, err := s.Auth.UserByID(r.Context(), id)
	if errors.Is(err, auth.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	var n AdminNotice
	if m, ok := s.method.(*magicLinkMethod); ok {
		if !adminForm(w, r) {
			return
		}
		n, err = m.adminReset(r.Context(), u, strings.TrimSpace(r.PostForm.Get("email")))
	} else {
		n, err = s.method.AdminReset(r.Context(), u)
	}
	switch {
	case errors.Is(err, auth.ErrInvalidEmail):
		s.renderAdmin(w, http.StatusBadRequest, nil, "Ange en giltig mejladress.", nil)
		return
	case errors.Is(err, auth.ErrEmailTaken):
		s.renderAdmin(w, http.StatusConflict, nil, "Mejladressen används redan av ett annat konto.", nil)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.renderAdmin(w, http.StatusOK, &n, "", nil)
}

// codeExpiry are the choices for a sign-up code's lifetime.
var codeExpiry = map[string]time.Duration{"1": 24 * time.Hour, "7": 7 * 24 * time.Hour, "30": 30 * 24 * time.Hour}

func (s *Server) handleAdminCreateCode(w http.ResponseWriter, r *http.Request) {
	if !adminForm(w, r) {
		return
	}
	note := strings.Join(strings.Fields(r.PostForm.Get("note")), " ")
	if utf8.RuneCountInString(note) > 80 || strings.ContainsFunc(note, unicode.IsControl) {
		s.renderAdmin(w, http.StatusBadRequest, nil, "Anteckningen får vara högst 80 tecken.", map[string]string{"note": note})
		return
	}
	var exp time.Time
	if d, ok := codeExpiry[r.PostForm.Get("expires")]; ok {
		exp = s.Auth.Now().Add(d)
	}
	code, err := s.Auth.CreateSignupCode(r.Context(), note, exp)
	if err != nil {
		serverError(w, err)
		return
	}
	text := "Koden kan användas en gång på /registrera. Den visas bara nu."
	if s.Cfg.Signup != config.SignupInvite {
		text += " Obs: koder används bara när SIGNUP=invite."
	}
	s.renderAdmin(w, http.StatusOK, &AdminNotice{Title: "Ny registreringskod", Text: text, Secret: code}, "", nil)
}

func (s *Server) handleAdminRevokeCode(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.Auth.RevokeSignupCode(r.Context(), id); err != nil && !errors.Is(err, auth.ErrBadCode) {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, "/admin#koder", http.StatusSeeOther)
}

func svDecimal(n float64) string {
	return strings.Replace(strconv.FormatFloat(n, 'f', 1, 64), ".", ",", 1)
}
