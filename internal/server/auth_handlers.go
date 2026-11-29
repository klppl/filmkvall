package server

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"filmkvall/internal/auth"
	"filmkvall/internal/game"
)

// handleAbout is public: it carries the attribution and license notices.
func (s *Server) handleAbout(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{"Active": "om", "Title": "Om Filmkväll", "BodyClass": "page-om"}
	if u, ok := UserFrom(r.Context()); ok {
		data["User"] = u
	}
	s.render(w, http.StatusOK, "om", data)
}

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

var pageTitles = map[string]string{"samla": "Min lista", "avstamning": "Avstämning", "bradet": "Skrapbrädet",
	"bubblare": "Bubblare", "sedda": "Sedda filmer", "brader": "Bräden", "installningar": "Inställningar"}

// page renders an app shell; data is loaded by the page script from the API.
// Board pages run behind withBoard, so the board is in the context.
func (s *Server) page(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, _ := UserFrom(r.Context())
		data := map[string]any{"User": u, "Active": name, "Title": pageTitles[name],
			"Script": name, "BodyClass": "page-" + name}
		if bd, ok := r.Context().Value(boardKey{}).(game.Board); ok {
			data["Board"] = bd
			data["Phase"] = string(bd.Phase)
		}
		s.render(w, http.StatusOK, name, data)
	}
}

func (s *Server) handleAPIMe(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	writeMe(w, u)
}

func (s *Server) handleAPIMeName(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decode(r, &body); err != nil {
		apiError(w, http.StatusBadRequest, "Ogiltig förfrågan.")
		return
	}
	if strings.ContainsFunc(body.Name, unicode.IsControl) {
		apiError(w, http.StatusBadRequest, "Visningsnamnet får inte innehålla kontrolltecken.")
		return
	}
	name := strings.TrimSpace(body.Name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 30 {
		apiError(w, http.StatusBadRequest, "Visningsnamnet måste vara mellan 1 och 30 tecken.")
		return
	}

	u, _ := UserFrom(r.Context())
	updated, err := s.Auth.RenameUser(r.Context(), u.ID, name)
	switch {
	case errors.Is(err, auth.ErrNameTaken):
		apiError(w, http.StatusConflict, "Den andra användaren har redan det namnet.")
	case err != nil:
		log.Printf("rename user: %v", err)
		apiError(w, http.StatusInternalServerError, "Något gick fel.")
	default:
		writeMe(w, updated)
	}
}

func writeMe(w http.ResponseWriter, u auth.User) {
	writeJSON(w, http.StatusOK, map[string]any{"id": u.ID, "name": u.Name, "slot": u.Slot})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("error: %v", err)
	http.Error(w, "Något gick fel.", http.StatusInternalServerError)
}
