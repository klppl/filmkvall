package server

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"filmkvall/internal/auth"
	"filmkvall/internal/config"
	"filmkvall/internal/game"
)

func init() {
	methods[config.AuthLink] = func(s *Server) Method { return &linkMethod{s: s} }
}

// linkMethod: every account has one secret personal URL, PUBLIC_URL/in/{token}
// (AUTH_MODE=link). No password, no email. Opening the link shows a page
// with a button; only the POST logs in, so link previews and prefetchers
// never create sessions. The link is shown once when it is made and only its
// SHA-256 is stored.
type linkMethod struct{ s *Server }

// linkCred carries the plain token from SaveCredential to the one-time
// display (SignedUp / AdminCreated).
type linkCred struct{ token string }

// Session lifetimes: "Kom ihåg den här enheten" keeps the browser logged in
// for long, since the link itself is the credential and is a bother to dig
// out; otherwise the session is short.
const (
	linkRememberTTL = 180 * 24 * time.Hour
	linkShortTTL    = 12 * time.Hour
)

func (m *linkMethod) Name() string { return config.AuthLink }

// Pages are the link landing page and the one-time "save your link" page.
func (m *linkMethod) Pages() []string { return []string{"lank-in", "lank-sparad"} }

func (m *linkMethod) Routes(pub, user func(string, http.HandlerFunc)) {
	pub("GET /in/{token}", m.handleLanding)
	pub("POST /in/{token}", m.handleLinkLogin)
	user("POST /installningar/lank", m.handleRenew)
	user("POST /inloggningslank/sparad", m.handleSaved)
}

func (m *linkMethod) linkURL(ctx context.Context, tok string) string {
	return m.s.baseFrom(ctx) + "/in/" + tok
}

// renderLanding is /in/{token}: "Logga in som {visningsnamn}" for a valid
// token, one generic page for anything else.
func (m *linkMethod) renderLanding(w http.ResponseWriter, r *http.Request, status int, u *auth.User, msg string) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	data := map[string]any{"Title": "Logga in", "BodyClass": "is-auth", "Error": msg,
		"Next": safeNext(r.FormValue("next"))}
	if u != nil {
		data["Target"] = u
		data["Action"] = r.URL.Path
	}
	m.s.render(w, status, "lank-in", data)
}

func (m *linkMethod) handleLanding(w http.ResponseWriter, r *http.Request) {
	s := m.s
	if s.loginLimited(r) {
		m.renderLanding(w, r, http.StatusTooManyRequests, nil, "För många försök. Vänta en minut och försök igen.")
		return
	}
	u, err := s.Auth.UserByLoginLink(r.Context(), r.PathValue("token"))
	if errors.Is(err, auth.ErrNotFound) {
		s.loginFailed(r)
		m.renderLanding(w, r, http.StatusNotFound, nil, "")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	m.renderLanding(w, r, http.StatusOK, &u, "")
}

func (m *linkMethod) handleLinkLogin(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ogiltigt formulär.", http.StatusBadRequest)
		return
	}
	m.loginWithToken(w, r, r.PathValue("token"), func(status int, msg string) {
		m.renderLanding(w, r, status, nil, msg)
	})
}

// loginWithToken is the one place a login token turns into a session.
func (m *linkMethod) loginWithToken(w http.ResponseWriter, r *http.Request, tok string, fail func(status int, msg string)) {
	s := m.s
	if s.loginLimited(r) {
		fail(http.StatusTooManyRequests, "För många försök. Vänta en minut och försök igen.")
		return
	}
	u, err := s.Auth.UserByLoginLink(r.Context(), tok)
	if errors.Is(err, auth.ErrNotFound) {
		s.loginFailed(r)
		fail(http.StatusNotFound, "")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.loginOK(r)
	ttl := linkShortTTL
	if r.PostFormValue("remember") == "1" {
		ttl = linkRememberTTL
	}
	if err := s.startSessionTTL(w, r, u.ID, ttl); err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, safeNext(r.PostFormValue("next")), http.StatusSeeOther)
}

// tokenFromPaste accepts a whole login link (with or without ?next=) or a
// bare token.
func tokenFromPaste(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "/in/"); i >= 0 {
		s = s[i+len("/in/"):]
	}
	if i := strings.IndexAny(s, "?#/"); i >= 0 {
		s = s[:i]
	}
	return s
}

// HandleLogin is POST /login: "Klistra in din länk".
func (m *linkMethod) HandleLogin(w http.ResponseWriter, r *http.Request) {
	m.loginWithToken(w, r, tokenFromPaste(r.PostFormValue("link")), func(status int, msg string) {
		if msg == "" {
			msg = "Länken fungerar inte. Kontrollera att du fick med hela länken, eller be administratören om en ny."
		}
		m.s.renderLogin(w, r, status, msg, map[string]any{})
	})
}

func (m *linkMethod) ParseSignup(r *http.Request) (Credential, string) { return &linkCred{}, "" }

func (m *linkMethod) ParseAdminCreate(r *http.Request) (Credential, string) { return &linkCred{}, "" }

func (m *linkMethod) SaveCredential(ctx context.Context, tx *sql.Tx, u auth.User, cred Credential) error {
	c, ok := cred.(*linkCred)
	if !ok {
		return errors.New("link: wrong credential type")
	}
	tok, err := m.s.Auth.NewLoginLink(ctx, tx, u.ID)
	c.token = tok
	return err
}

// renderSave is the one-time "spara din länk" page. It is the response to
// the POST that made the link (sign-up or "Skapa ny inloggningslänk"), never
// a page that can be fetched again, and it is not cached.
func (m *linkMethod) renderSave(w http.ResponseWriter, r *http.Request, u auth.User, tok, next, title string) {
	link := m.linkURL(r.Context(), tok)
	qr, err := qrDataURL(link)
	if err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	m.s.render(w, http.StatusOK, "lank-sparad", map[string]any{
		"Title": "Spara din inloggningslänk", "BodyClass": "is-auth", "Heading": title,
		"Name": u.Name, "URL": link, "QR": qr, "Next": next, "InviteJS": true,
	})
}

// SignedUp logs the new account in on this device and shows its link once.
func (m *linkMethod) SignedUp(w http.ResponseWriter, r *http.Request, u auth.User, cred Credential, next string) {
	c, _ := cred.(*linkCred)
	if err := m.s.startSessionTTL(w, r, u.ID, linkRememberTTL); err != nil {
		serverError(w, err)
		return
	}
	m.renderSave(w, r, u, c.token, next, "Ditt konto är klart")
}

// handleSaved is "Fortsätt" on the save page, once "Jag har sparat länken"
// is ticked.
func (m *linkMethod) handleSaved(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if r.PostFormValue("saved") != "1" {
		http.Error(w, "Kryssa i att du har sparat länken. Gå tillbaka i webbläsaren, eller skapa en ny länk under Inställningar.", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, safeNext(r.PostFormValue("next")), http.StatusSeeOther)
}

// handleRenew is "Skapa ny inloggningslänk" on /installningar: the old link
// stops working at once and every other session of the user ends.
func (m *linkMethod) handleRenew(w http.ResponseWriter, r *http.Request) {
	s := m.s
	u, _ := UserFrom(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if r.PostFormValue("confirm") != "1" {
		s.renderSettings(w, r, http.StatusBadRequest, map[string]any{"LinkError": "Bekräfta att den gamla länken ska sluta fungera."})
		return
	}
	c, _ := r.Cookie(CookieName)
	tok, err := s.Auth.ResetLoginLink(r.Context(), u.ID, c.Value)
	if err != nil {
		serverError(w, err)
		return
	}
	m.renderSave(w, r, u, tok, "/installningar", "Din nya inloggningslänk")
}

func (m *linkMethod) notice(ctx context.Context, title, text, tok string) (AdminNotice, error) {
	link := m.linkURL(ctx, tok)
	qr, err := qrDataURL(link)
	return AdminNotice{Title: title, Text: text, Secret: link, QR: qr}, err
}

func (m *linkMethod) AdminCreated(ctx context.Context, u auth.User, cred Credential) (AdminNotice, error) {
	c, _ := cred.(*linkCred)
	return m.notice(ctx, "Kontot "+u.Username+" är skapat",
		"Ge personen den här inloggningslänken (eller låt hen skanna koden) och be hen spara den. Den visas bara nu.", c.token)
}

func (m *linkMethod) AdminReset(ctx context.Context, u auth.User) (AdminNotice, error) {
	tok, err := m.s.Auth.ResetLoginLink(ctx, u.ID, "")
	if err != nil {
		return AdminNotice{}, err
	}
	return m.notice(ctx, "Ny inloggningslänk för "+u.Username,
		"Den gamla länken fungerar inte längre och alla inloggningar för kontot är avslutade. Ge personen den nya länken. Den visas bara nu.", tok)
}

func (m *linkMethod) AdminStatus(u game.AdminUser) string {
	at, err := m.s.Auth.LoginLinkAt(context.Background(), u.ID)
	if err != nil || at == "" {
		return "Ingen länk – återställ"
	}
	return "Länk skapad " + svDate(at)
}
