package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"filmkvall/internal/auth"
	"filmkvall/internal/config"
	"filmkvall/internal/game"
)

func init() {
	methods[config.AuthPassword] = func(s *Server) Method { return &passwordMethod{s: s} }
}

// passwordMethod: username + password, no email (AUTH_MODE=password).
type passwordMethod struct{ s *Server }

type passwordCred struct {
	password  string
	temporary bool // made by the admin, shown once
}

func (m *passwordMethod) Name() string { return config.AuthPassword }

func (m *passwordMethod) Routes(pub, user func(string, http.HandlerFunc)) {
	user("POST /installningar/losenord", m.handleChange)
}

func (m *passwordMethod) HandleLogin(w http.ResponseWriter, r *http.Request) {
	s := m.s
	username := r.PostFormValue("username")
	form := map[string]any{"Username": username}
	if s.loginLimited(r) {
		s.renderLogin(w, r, http.StatusTooManyRequests, "För många försök. Vänta en minut och försök igen.", form)
		return
	}
	u, err := s.Auth.Login(r.Context(), username, r.PostFormValue("password"))
	switch {
	case errors.Is(err, auth.ErrBadPassword):
		s.loginFailed(r)
		s.renderLogin(w, r, http.StatusUnauthorized, "Fel användarnamn eller lösenord.", form)
		return
	case errors.Is(err, auth.ErrNoPassword):
		s.loginFailed(r)
		s.renderLogin(w, r, http.StatusUnauthorized, "Kontot har inget lösenord. Be administratören att återställa det.", form)
		return
	case err != nil:
		serverError(w, err)
		return
	}
	s.loginOK(r)
	if err := s.startSession(w, r, u.ID); err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, safeNext(r.PostFormValue("next")), http.StatusSeeOther)
}

func passwordMsg(err error) string {
	switch {
	case errors.Is(err, auth.ErrPasswordShort):
		return fmt.Sprintf("Lösenordet måste vara minst %d tecken.", auth.MinPasswordLen)
	case errors.Is(err, auth.ErrPasswordLong):
		return fmt.Sprintf("Lösenordet får vara högst %d tecken.", auth.MaxPasswordLen)
	}
	return ""
}

func (m *passwordMethod) ParseSignup(r *http.Request) (Credential, string) {
	pw := r.PostFormValue("password")
	if msg := passwordMsg(auth.CheckPasswordRules(pw)); msg != "" {
		return nil, msg
	}
	if pw != r.PostFormValue("confirm") {
		return nil, "Lösenorden matchar inte."
	}
	return passwordCred{password: pw}, ""
}

func (m *passwordMethod) ParseAdminCreate(r *http.Request) (Credential, string) {
	pw, err := auth.TempPassword()
	if err != nil {
		return nil, "Något gick fel."
	}
	return passwordCred{password: pw, temporary: true}, ""
}

func (m *passwordMethod) SaveCredential(ctx context.Context, tx *sql.Tx, u auth.User, cred Credential) error {
	c, ok := cred.(passwordCred)
	if !ok {
		return errors.New("password: wrong credential type")
	}
	return m.s.Auth.SetPassword(ctx, tx, u.ID, c.password)
}

func (m *passwordMethod) SignedUp(w http.ResponseWriter, r *http.Request, u auth.User, cred Credential, next string) {
	if err := m.s.startSession(w, r, u.ID); err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (m *passwordMethod) AdminCreated(ctx context.Context, u auth.User, cred Credential) (AdminNotice, error) {
	c, _ := cred.(passwordCred)
	return AdminNotice{
		Title:  "Kontot " + u.Username + " är skapat",
		Text:   "Ge personen användarnamnet och det här tillfälliga lösenordet. Det visas bara nu. Lösenordet kan bytas under Inställningar.",
		Secret: c.password,
	}, nil
}

func (m *passwordMethod) AdminReset(ctx context.Context, u auth.User) (AdminNotice, error) {
	pw, err := auth.TempPassword()
	if err != nil {
		return AdminNotice{}, err
	}
	if err := m.s.Auth.ResetPassword(ctx, u.ID, pw); err != nil {
		return AdminNotice{}, err
	}
	return AdminNotice{
		Title:  "Nytt lösenord för " + u.Username,
		Text:   "Alla inloggningar för kontot är avslutade. Ge personen det här tillfälliga lösenordet. Det visas bara nu.",
		Secret: pw,
	}, nil
}

func (m *passwordMethod) AdminStatus(u game.AdminUser) string {
	if u.HasPassword {
		return "Lösenord satt"
	}
	return "Inget lösenord"
}

// handleChange is "Byt lösenord" on /installningar. It needs the current
// password and ends the user's other sessions.
func (m *passwordMethod) handleChange(w http.ResponseWriter, r *http.Request) {
	s := m.s
	u, _ := UserFrom(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if s.loginLimited(r) {
		s.renderSettings(w, r, http.StatusTooManyRequests, map[string]any{"PasswordError": "För många försök. Vänta en minut och försök igen."})
		return
	}
	next := r.PostFormValue("password")
	msg := passwordMsg(auth.CheckPasswordRules(next))
	if msg == "" && next != r.PostFormValue("confirm") {
		msg = "Lösenorden matchar inte."
	}
	if msg != "" {
		s.renderSettings(w, r, http.StatusBadRequest, map[string]any{"PasswordError": msg})
		return
	}
	c, _ := r.Cookie(CookieName)
	err := s.Auth.ChangePassword(r.Context(), u.ID, r.PostFormValue("current"), next, c.Value)
	switch {
	case errors.Is(err, auth.ErrBadPassword), errors.Is(err, auth.ErrNoPassword):
		s.loginFailed(r)
		s.renderSettings(w, r, http.StatusBadRequest, map[string]any{"PasswordError": "Nuvarande lösenord stämmer inte."})
	case err != nil:
		serverError(w, err)
	default:
		s.renderSettings(w, r, http.StatusOK, map[string]any{"PasswordOK": "Lösenordet är bytt. Du är utloggad på andra enheter."})
	}
}
