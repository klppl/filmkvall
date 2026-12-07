// Package server wires HTTP routes, middleware and templates.
package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"filmkvall/internal/auth"
	"filmkvall/internal/config"
	"filmkvall/internal/game"
	"filmkvall/internal/mdblist"
	"filmkvall/internal/movies"
	"filmkvall/internal/tmdb"
	"filmkvall/web"
)

// CookieName is the session cookie.
const CookieName = "fk_session"

// Server holds dependencies for handlers.
type Server struct {
	Cfg    config.Config
	DB     *sql.DB
	Auth   *auth.Store
	Movies *movies.Service
	Game   *game.Service
	admin  *adminLogin
	method Method
	pages  map[string]*template.Template
	assetV string // cache-busting version of embedded static files

	loginLim, signupLim, inviteLim *limiter
}

// New builds a Server and parses templates.
func New(cfg config.Config, db *sql.DB) (*Server, error) {
	tc := tmdb.New(cfg.TMDBAPIKey)
	if cfg.TMDBBaseURL != "" {
		tc.BaseURL = cfg.TMDBBaseURL
	}
	if cfg.TMDBImageURL != "" {
		tc.ImageURL = cfg.TMDBImageURL
	}
	mc := mdblist.New(cfg.MDBListKey)
	if cfg.MDBListBaseURL != "" {
		mc.BaseURL = cfg.MDBListBaseURL
	}
	if cfg.AuthMode == "" {
		cfg.AuthMode = config.AuthPassword
	}
	if cfg.Signup == "" {
		cfg.Signup = config.SignupInvite
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	admin := newAdminLogin(cfg.AdminUsername, cfg.AdminPassword)
	cfg.AdminUsername, cfg.AdminPassword = "", ""
	as := auth.NewStore(db)
	s := &Server{Cfg: cfg, DB: db, Auth: as, Movies: movies.New(db, tc, mc, cfg.DataDir),
		Game: game.New(db), admin: admin, pages: map[string]*template.Template{},
		loginLim:  newLimiter(loginLimit, loginWindow, as.Now),
		signupLim: newLimiter(signupLimit, signupWindow, as.Now),
		inviteLim: newLimiter(inviteLimit, inviteWindow, as.Now),
	}
	m, err := newMethod(s, cfg.AuthMode)
	if err != nil {
		return nil, err
	}
	s.method = m
	funcs := template.FuncMap{
		"initial": func(name string) string {
			r, _ := utf8.DecodeRuneInString(name)
			return strings.ToUpper(string(r))
		},
		"date": svDate, "decimal": svDecimal,
	}
	s.assetV = staticVersion()
	methodTmpl := "templates/method-" + cfg.AuthMode + ".html"
	pages := []string{"login", "registrera", "inbjudan", "brader", "samla", "avstamning", "bradet", "bubblare", "sedda", "installningar", "om", "landing"}
	if pp, ok := m.(pageProvider); ok {
		pages = append(pages, pp.Pages()...)
	}
	for _, p := range pages {
		t, err := template.New("layout").Funcs(funcs).ParseFS(web.Templates, "templates/layout.html",
			"templates/invite-panel.html", methodTmpl, "templates/"+p+".html")
		if err != nil {
			return nil, err
		}
		s.pages[p] = t
	}
	for _, p := range []string{"admin", "admin-login"} {
		t, err := template.New("layout").Funcs(funcs).ParseFS(web.Templates, "templates/layout.html",
			"templates/admin-layout.html", methodTmpl, "templates/"+p+".html")
		if err != nil {
			return nil, err
		}
		s.pages[p] = t
	}
	return s, nil
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(web.Static, "static")
	staticH := http.StripPrefix("/static/", http.FileServerFS(static))
	mux.Handle("GET /static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		staticH.ServeHTTP(w, r)
	}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })

	mux.HandleFunc("GET /om", s.handleAbout)
	mux.HandleFunc("GET /landing/img/{name}", s.handleLandingPoster)
	mux.HandleFunc("GET /login", s.handleLoginForm)
	mux.HandleFunc("POST /login", s.handleLoginPost)
	mux.HandleFunc("POST /logout", s.handleLogout)
	mux.HandleFunc("GET /registrera", s.handleSignupForm)
	mux.HandleFunc("POST /registrera", s.handleSignup)
	mux.HandleFunc("GET /inbjudan/{token}", s.handleInvitePage)
	mux.HandleFunc("POST /inbjudan/{token}", s.handleInviteAccept)

	auth := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.requireUser(h)) }
	s.method.Routes(func(p string, h http.HandlerFunc) { mux.HandleFunc(p, h) }, auth)
	mux.HandleFunc("GET /{$}", s.handleRoot)
	auth("GET /brader", s.handleBoards)
	auth("POST /brader", s.handleBoardCreate)
	auth("DELETE /api/b/{board}", s.handleBoardDelete)
	auth("GET /sedda", s.page("sedda"))
	auth("GET /installningar", s.handleSettingsPage)
	// Old single-board URLs lead to the same page on the current board.
	for _, p := range boardPages {
		auth("GET /"+p, s.handleOldPage(p))
	}
	auth("GET /img/{size}/{name}", s.handleImage)

	auth("GET /api/me", s.handleAPIMe)
	auth("PUT /api/me/name", s.handleAPIMeName)
	auth("GET /api/search", s.handleSearch)
	auth("GET /api/boards", s.handleAPIBoards)

	// Everything under /b/{board}/ and /api/b/{board}/ requires membership.
	b := func(pattern string, h http.HandlerFunc) {
		method, path, _ := strings.Cut(pattern, " ")
		auth(method+" "+path, s.withBoard(h))
	}
	b("GET /b/{board}", s.handleBoardHome)
	b("GET /b/{board}/inbjudan.svg", s.handleInviteQR)
	b("POST /b/{board}/inbjudan", s.handleInviteManage)
	b("GET /b/{board}/{$}", s.handleBoardHome)
	for _, p := range boardPages {
		b("GET /b/{board}/"+p, s.page(p))
	}

	b("GET /api/b/{board}/state", s.handleState)
	b("GET /api/b/{board}/list", s.handleList)
	b("POST /api/b/{board}/list", s.handleListAdd)
	b("DELETE /api/b/{board}/list/{id}", s.handleListRemove)
	b("PUT /api/b/{board}/list/order", s.handleListOrder)
	b("POST /api/b/{board}/list/lock", s.handleListLock)

	b("GET /api/b/{board}/recon", s.handleRecon)
	b("PUT /api/b/{board}/recon/proposals/{slot}", s.handlePropose)
	b("DELETE /api/b/{board}/recon/proposals/{slot}", s.handleUnpropose)
	b("POST /api/b/{board}/recon/submit", s.handleSubmit)
	s.boardRoutes(auth, b)

	root := http.NewServeMux()
	admin := s.adminRoutes()
	for _, path := range []string{"/admin", "/admin/", "/api/admin", "/api/admin/"} {
		root.Handle(path, admin)
	}
	root.Handle("/", s.withUser(sameOrigin(mux, nil)))
	return s.withBase(root)
}

type ctxKey struct{}

// UserFrom returns the logged-in user, if any. Every per-user query must use
// this id; never accept a user id from the client.
func UserFrom(ctx context.Context) (auth.User, bool) {
	u, ok := ctx.Value(ctxKey{}).(auth.User)
	return u, ok
}

func (s *Server) withUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(CookieName); err == nil {
			if u, err := s.Auth.SessionUser(r.Context(), c.Value); err == nil {
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := UserFrom(r.Context()); !ok {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "inte inloggad"})
				return
			}
			to := "/login"
			if r.Method == http.MethodGet && r.URL.Path != "/" {
				to += "?next=" + url.QueryEscape(r.URL.RequestURI())
			}
			http.Redirect(w, r, to, http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin rejects state-changing requests from another host. When scheme
// is set it also checks the public scheme and rejects opaque origins.
func sameOrigin(next http.Handler, scheme func(*http.Request) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" && (scheme != nil || o != "null") {
				u, err := url.Parse(o)
				if err != nil || u.Host != r.Host || (scheme != nil && u.Scheme != scheme(r)) {
					if strings.HasPrefix(r.URL.Path, "/api/") {
						apiError(w, http.StatusForbidden, "Fel ursprung.")
						return
					}
					http.Error(w, "fel ursprung", http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func (s *Server) render(w http.ResponseWriter, status int, page string, data map[string]any) {
	data["App"] = config.AppName
	data["V"] = s.assetV
	// The page's <meta name="referrer"> repeats the response header, so a
	// handler that tightens the policy (invite and login links) gets it in
	// both places; a meta tag would otherwise override the header.
	pol := w.Header().Get("Referrer-Policy")
	if pol == "" {
		pol = "same-origin"
		w.Header().Set("Referrer-Policy", pol)
	}
	data["ReferrerPolicy"] = pol
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := s.pages[page].ExecuteTemplate(w, "layout", data); err != nil {
		log.Printf("render %s: %v", page, err)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// staticVersion hashes the embedded static files so URLs change per build.
func staticVersion() string {
	h := sha256.New()
	fs.WalkDir(web.Static, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := web.Static.ReadFile(p)
			h.Write([]byte(p))
			h.Write(b)
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:10]
}
