package server

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"filmkvall/internal/auth"
	"filmkvall/internal/game"
)

func (s *Server) handlePick(w http.ResponseWriter, r *http.Request) {
	if _, ok := UserFrom(r.Context()); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	users, err := s.Auth.Users(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	s.render(w, http.StatusOK, "pick", map[string]any{"Users": users, "BodyClass": "is-auth"})
}

func (s *Server) slotUser(r *http.Request) (auth.User, error) {
	slot, err := strconv.Atoi(r.PathValue("slot"))
	if err != nil {
		return auth.User{}, auth.ErrNotFound
	}
	return s.Auth.UserBySlot(r.Context(), slot)
}

func modeFor(u auth.User, reset bool) string {
	switch {
	case !u.HasPassword:
		return "setup"
	case reset:
		return "reset"
	default:
		return "login"
	}
}

func (s *Server) renderLogin(w http.ResponseWriter, status int, u auth.User, mode, msg string) {
	s.render(w, status, "login", map[string]any{
		"Target": u, "Mode": mode, "Error": msg, "MinLen": auth.MinPasswordLen, "BodyClass": "is-auth",
	})
}

func (s *Server) handleLoginForm(w http.ResponseWriter, r *http.Request) {
	u, err := s.slotUser(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.renderLogin(w, http.StatusOK, u, modeFor(u, r.URL.Query().Get("reset") == "1"), "")
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	u, err := s.slotUser(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	pw := r.PostFormValue("password")
	action := r.PostFormValue("action")
	// The server decides setup vs login from the stored state; the client may
	// only additionally request a reset.
	mode := modeFor(u, action == "reset")
	ctx := r.Context()

	switch mode {
	case "setup", "reset":
		if pw != r.PostFormValue("confirm") {
			s.renderLogin(w, http.StatusBadRequest, u, mode, "Lösenorden matchar inte.")
			return
		}
		if mode == "setup" {
			err = s.Auth.SetInitialPassword(ctx, u.ID, pw)
		} else {
			err = s.Auth.ResetPassword(ctx, u.ID, pw)
		}
		switch {
		case errors.Is(err, auth.ErrPasswordShort):
			s.renderLogin(w, http.StatusBadRequest, u, mode, fmt.Sprintf("Lösenordet måste vara minst %d tecken.", auth.MinPasswordLen))
			return
		case errors.Is(err, auth.ErrAlreadySet):
			// Someone set it in the meantime; fall back to normal login.
			s.renderLogin(w, http.StatusConflict, u, "login", "Lösenordet är redan valt. Logga in.")
			return
		case err != nil:
			serverError(w, err)
			return
		}
	default:
		err = s.Auth.CheckPassword(ctx, u.ID, pw)
		if errors.Is(err, auth.ErrBadPassword) {
			s.renderLogin(w, http.StatusUnauthorized, u, "login", "Fel lösenord.")
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
	}

	// End any session this browser already had before starting a new one.
	if c, err := r.Cookie(CookieName); err == nil {
		_ = s.Auth.DeleteSession(ctx, c.Value)
	}
	tok, exp, err := s.Auth.CreateSession(ctx, u.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: tok, Path: "/", Expires: exp,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.Cfg.CookieSecure || r.TLS != nil,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		_ = s.Auth.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.Cfg.CookieSecure || r.TLS != nil})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// handleHome sends the user to the page for the current phase.
func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	st, err := s.Game.State(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	dest := map[game.Phase]string{game.PhaseCollect: "/samla", game.PhaseReconcile: "/avstamning", game.PhaseBoard: "/bradet"}[st.Phase]
	if dest == "" {
		dest = "/samla"
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

var pageTitles = map[string]string{"samla": "Min lista", "avstamning": "Avstämning", "bradet": "Skrapbrädet",
	"bubblare": "Bubblare", "sedda": "Sedda filmer"}

// page renders an app shell; data is loaded by the page script from the API.
func (s *Server) page(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, _ := UserFrom(r.Context())
		s.render(w, http.StatusOK, name, map[string]any{"User": u, "Active": name, "Title": pageTitles[name],
			"Script": name, "BodyClass": "page-" + name})
	}
}

func (s *Server) handleAPIMe(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"id": u.ID, "name": u.Name, "slot": u.Slot})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("error: %v", err)
	http.Error(w, "Något gick fel.", http.StatusInternalServerError)
}
