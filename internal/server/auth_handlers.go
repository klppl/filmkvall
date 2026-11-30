package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"filmkvall/internal/auth"
	"filmkvall/internal/config"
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

// safeNext keeps a post-login redirect on this site: a local absolute path,
// never "//host" or a URL with a scheme.
func safeNext(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
		return "/"
	}
	u, err := url.Parse(next)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "/"
	}
	return next
}

// signupOpen reports whether /registrera accepts anyone without a code.
func (s *Server) signupOpen() bool { return s.Cfg.Signup == config.SignupOpen }

// signupPossible reports whether /registrera can be used at all (with a code
// or a board invite in invite mode).
func (s *Server) signupPossible() bool { return s.Cfg.Signup != config.SignupClosed }

// renderLogin renders /login. form carries the refilled fields.
func (s *Server) renderLogin(w http.ResponseWriter, r *http.Request, status int, msg string, form map[string]any) {
	next := r.FormValue("next")
	signup := ""
	if s.signupPossible() {
		signup = "/registrera"
		if tok, ok := strings.CutPrefix(safeNext(next), "/inbjudan/"); ok {
			signup += "?inbjudan=" + url.QueryEscape(tok)
		}
	}
	s.render(w, status, "login", map[string]any{
		"Title": "Logga in", "BodyClass": "is-auth", "Error": msg, "Form": form,
		"Next": safeNext(next), "SignupURL": signup, "Method": s.method.Name(),
	})
}

func (s *Server) handleLoginForm(w http.ResponseWriter, r *http.Request) {
	if _, ok := UserFrom(r.Context()); ok {
		http.Redirect(w, r, safeNext(r.FormValue("next")), http.StatusSeeOther)
		return
	}
	s.renderLogin(w, r, http.StatusOK, "", map[string]any{})
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ogiltigt formulär.", http.StatusBadRequest)
		return
	}
	s.method.HandleLogin(w, r)
}

// startSession logs the browser in as uid, ending any session it already had.
// Login methods call it once the credential checks out.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, uid int64) error {
	return s.startSessionTTL(w, r, uid, auth.SessionTTL)
}

// startSessionTTL is startSession with a chosen lifetime (e.g. "kom ihåg
// den här enheten"). setSessionCookie ends any session the browser had.
func (s *Server) startSessionTTL(w http.ResponseWriter, r *http.Request, uid int64, ttl time.Duration) error {
	tok, exp, err := s.Auth.CreateSessionTTL(r.Context(), uid, ttl)
	if err != nil {
		return err
	}
	s.setSessionCookie(w, r, tok, exp)
	return nil
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, tok string, exp time.Time) {
	if c, err := r.Cookie(CookieName); err == nil {
		_ = s.Auth.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: tok, Path: "/", Expires: exp,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.Cfg.CookieSecure || r.TLS != nil,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		_ = s.Auth.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.Cfg.CookieSecure || r.TLS != nil})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// ---- registration ----

// signupForm is /registrera's state. Invite is a board invite token from
// /inbjudan; with SIGNUP=invite it replaces the sign-up code.
type signupForm struct {
	Username, Name, Code, Invite, Email string
	Board                               *game.InviteInfo
}

func (s *Server) renderSignup(w http.ResponseWriter, r *http.Request, status int, msg string, f signupForm) {
	s.render(w, status, "registrera", map[string]any{
		"Title": "Skapa konto", "BodyClass": "is-auth", "Error": msg, "Form": f,
		"NeedCode": s.Cfg.Signup == config.SignupInvite && f.Board == nil,
		"MinLen":   auth.MinPasswordLen, "MaxName": auth.MaxDisplayName,
		"Method": s.method.Name(),
	})
}

// signupInvite looks up a board invite carried into /registrera. ok is false
// for a missing or invalid one (no rate-limit hit: the invite page did that).
func (s *Server) signupInvite(ctx context.Context, tok string) (*game.InviteInfo, bool) {
	if tok == "" {
		return nil, false
	}
	info, err := s.Game.LookupInvite(ctx, tok)
	if err != nil {
		return nil, false
	}
	return &info, true
}

func (s *Server) renderSignupClosed(w http.ResponseWriter) {
	s.render(w, http.StatusForbidden, "registrera", map[string]any{"Title": "Skapa konto", "BodyClass": "is-auth", "Closed": true})
}

func (s *Server) handleSignupForm(w http.ResponseWriter, r *http.Request) {
	if !s.signupPossible() {
		s.renderSignupClosed(w)
		return
	}
	f := signupForm{Invite: r.URL.Query().Get("inbjudan"), Code: r.URL.Query().Get("kod")}
	if info, ok := s.signupInvite(r.Context(), f.Invite); ok {
		f.Board = info
	} else {
		f.Invite = ""
	}
	s.renderSignup(w, r, http.StatusOK, "", f)
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	if !s.signupPossible() {
		s.renderSignupClosed(w)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ogiltigt formulär.", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	f := signupForm{Username: r.PostFormValue("username"), Name: r.PostFormValue("name"),
		Code: r.PostFormValue("code"), Invite: r.PostFormValue("invite"), Email: r.PostFormValue("email")}
	info, inviteOK := s.signupInvite(ctx, f.Invite)
	if inviteOK {
		f.Board = info
	}
	if s.signupLim.blocked(r) {
		s.renderSignup(w, r, http.StatusTooManyRequests, "För många försök. Vänta en stund och försök igen.", f)
		return
	}
	s.signupLim.hit(r)

	// With SIGNUP=invite a board invite stands in for the sign-up code, so
	// it must still be valid; with SIGNUP=open a stale invite is just ignored.
	if f.Invite != "" && !inviteOK && !s.signupOpen() {
		f.Invite = ""
		s.renderSignup(w, r, http.StatusBadRequest, "Inbjudan gäller inte längre. Be om en ny länk eller använd en registreringskod.", f)
		return
	}
	username, err := auth.NormalizeUsername(f.Username)
	if err != nil {
		s.renderSignup(w, r, http.StatusBadRequest, "Användarnamnet ska vara 3–32 tecken: a–z, 0–9, punkt, understreck eller bindestreck, och börja med en bokstav eller siffra.", f)
		return
	}
	name, err := auth.CleanDisplayName(f.Name)
	if err != nil {
		s.renderSignup(w, r, http.StatusBadRequest, displayNameMsg(err), f)
		return
	}
	needCode := s.Cfg.Signup == config.SignupInvite && !inviteOK
	if needCode && strings.TrimSpace(f.Code) == "" {
		s.renderSignup(w, r, http.StatusBadRequest, "Fyll i registreringskoden du har fått.", f)
		return
	}
	cred, msg := s.method.ParseSignup(r)
	if msg != "" {
		s.renderSignup(w, r, http.StatusBadRequest, msg, f)
		return
	}

	next := "/"
	u, err := s.createAccount(ctx, username, name, cred, func(tx *sql.Tx, u auth.User) error {
		if needCode {
			return s.Auth.UseSignupCode(ctx, tx, f.Code, u.ID)
		}
		if inviteOK {
			board, err := s.Game.AcceptInviteTx(ctx, tx, f.Invite, u.ID)
			if err == nil {
				next = boardURL(board, "samla")
			} else if s.signupOpen() {
				next = "/inbjudan/" + f.Invite // shows why it did not work
				return nil
			}
			return err
		}
		return nil
	})
	switch {
	case errors.Is(err, auth.ErrUsernameTaken):
		s.renderSignup(w, r, http.StatusConflict, "Användarnamnet är upptaget. Välj ett annat.", f)
	case errors.Is(err, auth.ErrEmailTaken):
		s.renderSignup(w, r, http.StatusConflict, "Kontot kunde inte skapas med den mejladressen. Prova att logga in eller välj en annan adress.", f)
	case errors.Is(err, auth.ErrBadCode):
		s.renderSignup(w, r, http.StatusBadRequest, "Registreringskoden gäller inte. Den kan vara använd, återkallad eller för gammal.", f)
	case errors.Is(err, game.ErrInviteInvalid):
		f.Invite, f.Board = "", nil
		s.renderSignup(w, r, http.StatusBadRequest, "Inbjudan gäller inte längre. Be om en ny länk eller använd en registreringskod.", f)
	case err != nil:
		serverError(w, err)
	default:
		s.method.SignedUp(w, r, u, cred, next)
	}
}

// createAccount creates a user with the method's credential in one
// transaction; extra runs in the same transaction (sign-up code, invite).
func (s *Server) createAccount(ctx context.Context, username, name string, cred Credential, extra func(*sql.Tx, auth.User) error) (auth.User, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return auth.User{}, err
	}
	defer tx.Rollback()
	u, err := s.Auth.CreateUser(ctx, tx, username, name)
	if err != nil {
		return u, err
	}
	if err := s.method.SaveCredential(ctx, tx, u, cred); err != nil {
		return u, err
	}
	if extra != nil {
		if err := extra(tx, u); err != nil {
			return u, err
		}
	}
	return u, tx.Commit()
}

func displayNameMsg(err error) string {
	if errors.Is(err, auth.ErrDisplayNameControl) {
		return "Visningsnamnet får inte innehålla kontrolltecken."
	}
	return fmt.Sprintf("Visningsnamnet måste vara mellan 1 och %d tecken.", auth.MaxDisplayName)
}

// ---- pages ----

var pageTitles = map[string]string{"samla": "Min lista", "avstamning": "Avstämning", "bradet": "Skrapbrädet",
	"bubblare": "Reserver", "sedda": "Sedda filmer", "brader": "Bräden", "installningar": "Inställningar"}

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
			if name == "samla" {
				if iv, err := s.inviteView(r, bd, boardURL(bd.ID, "samla")); err != nil {
					serverError(w, err)
					return
				} else if iv != nil {
					data["Invite"] = iv
				}
			}
		}
		s.render(w, http.StatusOK, name, data)
	}
}

func (s *Server) renderSettings(w http.ResponseWriter, r *http.Request, status int, extra map[string]any) {
	u, _ := UserFrom(r.Context())
	data := map[string]any{"User": u, "Active": "installningar", "Title": pageTitles["installningar"],
		"Script": "installningar", "BodyClass": "page-installningar", "MinLen": auth.MinPasswordLen}
	for k, v := range extra {
		data[k] = v
	}
	s.render(w, status, "installningar", data)
}

func (s *Server) handleSettingsPage(w http.ResponseWriter, r *http.Request) {
	if m, ok := s.method.(*magicLinkMethod); ok {
		m.settings(w, r, http.StatusOK, "", "")
		return
	}
	s.renderSettings(w, r, http.StatusOK, nil)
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
	name, err := auth.CleanDisplayName(body.Name)
	if err != nil {
		apiError(w, http.StatusBadRequest, displayNameMsg(err))
		return
	}
	u, _ := UserFrom(r.Context())
	updated, err := s.Auth.RenameUser(r.Context(), u.ID, name)
	if err != nil {
		log.Printf("rename user: %v", err)
		apiError(w, http.StatusInternalServerError, "Något gick fel.")
		return
	}
	writeMe(w, updated)
}

// writeMe is the caller's own account. The username is the caller's own.
func writeMe(w http.ResponseWriter, u auth.User) {
	writeJSON(w, http.StatusOK, map[string]any{"id": u.ID, "name": u.Name, "username": u.Username})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("error: %v", err)
	http.Error(w, "Något gick fel.", http.StatusInternalServerError)
}
