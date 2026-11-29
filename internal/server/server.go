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
	pages  map[string]*template.Template
	assetV string // cache-busting version of embedded static files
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
	s := &Server{Cfg: cfg, DB: db, Auth: auth.NewStore(db), Movies: movies.New(db, tc, mc, cfg.DataDir),
		Game: game.New(db), pages: map[string]*template.Template{}}
	funcs := template.FuncMap{
		"initial": func(name string) string {
			r, _ := utf8.DecodeRuneInString(name)
			return strings.ToUpper(string(r))
		},
	}
	s.assetV = staticVersion()
	for _, p := range []string{"pick", "login", "samla", "avstamning", "bradet", "bubblare", "sedda", "installningar"} {
		t, err := template.New("layout").Funcs(funcs).ParseFS(web.Templates, "templates/layout.html", "templates/"+p+".html")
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

	mux.HandleFunc("GET /login", s.handlePick)
	mux.HandleFunc("GET /login/{slot}", s.handleLoginForm)
	mux.HandleFunc("POST /login/{slot}", s.handleLoginPost)
	mux.HandleFunc("POST /logout", s.handleLogout)

	auth := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.requireUser(h)) }
	auth("GET /{$}", s.handleHome)
	for _, p := range []string{"samla", "avstamning", "bradet", "bubblare", "sedda", "installningar"} {
		auth("GET /"+p, s.page(p))
	}
	auth("GET /img/{size}/{name}", s.handleImage)

	auth("GET /api/me", s.handleAPIMe)
	auth("PUT /api/me/name", s.handleAPIMeName)
	auth("GET /api/state", s.handleState)
	auth("GET /api/search", s.handleSearch)

	auth("GET /api/list", s.handleList)
	auth("POST /api/list", s.handleListAdd)
	auth("DELETE /api/list/{id}", s.handleListRemove)
	auth("PUT /api/list/order", s.handleListOrder)
	auth("POST /api/list/lock", s.handleListLock)

	auth("GET /api/recon", s.handleRecon)
	auth("PUT /api/recon/proposals/{slot}", s.handlePropose)
	auth("DELETE /api/recon/proposals/{slot}", s.handleUnpropose)
	auth("POST /api/recon/submit", s.handleSubmit)
	s.boardRoutes(auth)

	return s.withUser(sameOrigin(mux))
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
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin rejects state-changing requests whose Origin header names another
// host. SameSite=Lax cookies already cover most cases; this is a cheap extra.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" && o != "null" {
				if u, err := url.Parse(o); err != nil || u.Host != r.Host {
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
	if _, ok := data["Phase"]; !ok {
		if st, err := s.Game.State(context.Background()); err == nil {
			data["Phase"] = string(st.Phase)
		}
	}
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
