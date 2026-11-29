package server

import (
	"context"
	"database/sql"
	"errors"
	"html"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"filmkvall/internal/auth"
	"filmkvall/internal/config"
	"filmkvall/internal/game"
	"filmkvall/internal/mail"
)

const (
	magicLinkPath  = "/login/mejl/"
	magicLoginSent = "Om adressen finns får du ett mejl med en inloggningslänk."
	linkLifetime   = "Länken gäller i 15 minuter och kan bara användas en gång. Har du inte bett om den kan du ignorera mejlet."
	mailFailed     = "Mejlet kunde inte skickas. Försök igen om en stund."
	mailLimited    = "För många mejl har begärts. Vänta en stund och försök igen."
)

type magicLinkMethod struct {
	s          *Server
	mail       mail.Sender
	emailLim   *limiter
	changeLim  *limiter
	landingLim *limiter
	sending    chan struct{}
}

func init() {
	methods[config.AuthMagicLink] = func(s *Server) Method {
		resend := mail.NewResend(s.Cfg.ResendAPIKey, s.Cfg.MailFrom, s.Cfg.ResendBaseURL)
		s.Cfg.ResendAPIKey = ""
		now := func() time.Time { return s.Auth.Now() }
		return &magicLinkMethod{
			s: s, mail: resend,
			emailLim:   newLimiter(3, 15*time.Minute, now),
			changeLim:  newLimiter(loginLimit, loginWindow, now),
			landingLim: newLimiter(loginLimit, loginWindow, now),
			sending:    make(chan struct{}, 16),
		}
	}
}

func (m *magicLinkMethod) Name() string { return config.AuthMagicLink }

func (m *magicLinkMethod) Pages() []string { return []string{"magiclink"} }

func (m *magicLinkMethod) Routes(pub, user func(string, http.HandlerFunc)) {
	origin := http.NewCrossOriginProtection()
	pub("GET "+magicLinkPath+"{token}", m.landing)
	pub("POST "+magicLinkPath+"{token}", origin.Handler(http.HandlerFunc(m.consume)).ServeHTTP)
	user("POST /installningar/mejl", origin.Handler(http.HandlerFunc(m.changeEmail)).ServeHTTP)
}

func (m *magicLinkMethod) HandleLogin(w http.ResponseWriter, r *http.Request) {
	if !m.s.loginLim.take(clientIP(r)) {
		m.s.renderLogin(w, r, http.StatusTooManyRequests, "För många försök. Vänta en stund och försök igen.", nil)
		return
	}
	email, err := auth.NormalizeEmail(r.PostForm.Get("email"))
	if err == nil && m.emailLim.take(email) {
		next := safeNext(r.PostForm.Get("next"))
		// Look up the address and contact Resend off the response path, so
		// provider latency and failures cannot reveal account existence.
		select {
		case m.sending <- struct{}{}:
			go m.loginMail(email, next)
		default:
			log.Print("magic-link mail capacity reached")
		}
	}
	m.s.renderLogin(w, r, http.StatusOK, "", map[string]any{"Sent": magicLoginSent})
}

func (m *magicLinkMethod) loginMail(email, next string) {
	defer func() { <-m.sending }()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	token, err := m.s.Auth.IssueMagicLink(ctx, 0, email, next)
	if errors.Is(err, auth.ErrNotFound) {
		return
	}
	if err != nil {
		log.Print("could not issue a magic link")
		return
	}
	m.deliver(ctx, email, token, false, false)
}

func parseEmail(r *http.Request) (Credential, string) {
	email, err := auth.NormalizeEmail(r.PostForm.Get("email"))
	if err != nil {
		return nil, "Ange en giltig mejladress."
	}
	return email, ""
}

func (m *magicLinkMethod) ParseSignup(r *http.Request) (Credential, string) {
	return parseEmail(r)
}

func (m *magicLinkMethod) ParseAdminCreate(r *http.Request) (Credential, string) {
	return parseEmail(r)
}

func (m *magicLinkMethod) SaveCredential(ctx context.Context, tx *sql.Tx, u auth.User, cred Credential) error {
	return m.s.Auth.SetEmail(ctx, tx, u.ID, cred.(string))
}

func (m *magicLinkMethod) SignedUp(w http.ResponseWriter, r *http.Request, u auth.User, cred Credential, next string) {
	ctx := r.Context()
	email := cred.(string)
	if !m.emailLim.take(email) {
		m.message(w, http.StatusTooManyRequests, "Kontot har skapats", mailLimited)
		return
	}
	token, err := m.s.Auth.IssueMagicLink(ctx, u.ID, email, safeNext(next))
	if err != nil {
		serverError(w, err)
		return
	}
	if !m.deliver(ctx, email, token, false, false) {
		m.message(w, http.StatusBadGateway, "Kontot har skapats", mailFailed)
		return
	}
	m.message(w, http.StatusOK, "Kolla din inkorg", "Vi har skickat en inloggningslänk till din mejladress.")
}

func (m *magicLinkMethod) AdminCreated(ctx context.Context, u auth.User, cred Credential) (AdminNotice, error) {
	email := cred.(string)
	token, err := m.s.Auth.IssueMagicLink(ctx, u.ID, email, "/")
	if err != nil {
		return AdminNotice{}, err
	}
	return m.adminNotice(ctx, "Kontot har skapats", email, token), nil
}

func (m *magicLinkMethod) AdminReset(ctx context.Context, u auth.User) (AdminNotice, error) {
	return m.adminReset(ctx, u, "")
}

func (m *magicLinkMethod) adminReset(ctx context.Context, u auth.User, newEmail string) (AdminNotice, error) {
	email, token, err := m.s.Auth.ResetMagicLinks(ctx, u.ID, newEmail)
	if err != nil {
		return AdminNotice{}, err
	}
	if email == "" {
		return AdminNotice{
			Title: "Kontot har återställts",
			Text:  "Alla sessioner har avslutats. Ange en mejladress vid återställning så att användaren kan logga in.",
		}, nil
	}
	return m.adminNotice(ctx, "Kontot har återställts", email, token), nil
}

func (m *magicLinkMethod) adminNotice(ctx context.Context, title, email, token string) AdminNotice {
	var status string
	switch {
	case !m.emailLim.take(email):
		status = mailLimited
	case !m.deliver(ctx, email, token, false, true):
		status = "Mejlet kunde inte skickas."
	default:
		status = "En inloggningslänk har skickats."
	}
	return AdminNotice{
		Title:  title,
		Text:   status + " Du kan dela länken nedan. Den visas bara här och gäller i 15 minuter.",
		Secret: m.link(token),
	}
}

func (m *magicLinkMethod) AdminStatus(u game.AdminUser) string {
	local, domain, ok := strings.Cut(u.Email, "@")
	if !ok || local == "" {
		return "Saknar mejladress"
	}
	initial, _ := utf8.DecodeRuneInString(local)
	return "Mejl: " + string(initial) + "…@" + domain
}

func (m *magicLinkMethod) link(token string) string {
	return strings.TrimRight(m.s.Cfg.PublicURL, "/") + magicLinkPath + token
}

func (m *magicLinkMethod) deliver(ctx context.Context, email, token string, change, keepOnFailure bool) bool {
	subject, label := "Logga in på Filmkväll", "Logga in"
	if change {
		subject, label = "Bekräfta din nya mejladress på Filmkväll", "Bekräfta mejladress"
	}
	link := m.link(token)
	err := m.mail.Send(ctx, mail.Message{
		To: email, Subject: subject,
		Text: subject + "\n\n" + link + "\n\n" + linkLifetime,
		HTML: "<h1>" + subject + "</h1><p><a href=\"" + html.EscapeString(link) +
			"\">" + label + "</a></p><p>" + linkLifetime + "</p>",
	})
	if err == nil {
		return true
	}
	log.Print("magic-link mail could not be sent")
	if !keepOnFailure {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if err := m.s.Auth.ForgetMagicLink(cleanup, token); err != nil {
			log.Print("could not remove unsent magic link")
		}
	}
	return false
}

func (m *magicLinkMethod) message(w http.ResponseWriter, status int, title, msg string) {
	m.s.render(w, status, "magiclink", map[string]any{
		"Title": title, "BodyClass": "is-auth", "Message": msg,
	})
}

func (m *magicLinkMethod) invalidLink(w http.ResponseWriter) {
	m.message(w, http.StatusBadRequest, "Länken gäller inte", "Länken kan redan vara använd, ha gått ut eller vara felaktig. Begär en ny länk.")
}

func (m *magicLinkMethod) landing(w http.ResponseWriter, r *http.Request) {
	// Hide the token path from referrers while preserving the form's Origin.
	w.Header().Set("Referrer-Policy", "strict-origin")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'; form-action 'self'")
	token := r.PathValue("token")
	change, err := m.s.Auth.InspectMagicLink(r.Context(), token)
	if errors.Is(err, auth.ErrBadMagicLink) {
		m.invalidLink(w)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	title := "Logga in"
	if change {
		title = "Bekräfta mejladress"
	}
	m.s.render(w, http.StatusOK, "magiclink", map[string]any{
		"Title": title, "BodyClass": "is-auth", "Action": magicLinkPath + token, "ReferrerOrigin": true,
	})
}

func (m *magicLinkMethod) consume(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if !m.landingLim.take(clientIP(r)) {
		m.message(w, http.StatusTooManyRequests, "För många försök", "Vänta en stund och försök igen.")
		return
	}
	ctx := r.Context()
	tok, exp, next, err := m.s.Auth.UseMagicLink(ctx, r.PathValue("token"))
	if errors.Is(err, auth.ErrBadMagicLink) || errors.Is(err, auth.ErrEmailTaken) {
		m.invalidLink(w)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	// UseMagicLink already created the session with consumption in one transaction.
	m.s.setSessionCookie(w, r, tok, exp)
	http.Redirect(w, r, safeNext(next), http.StatusSeeOther)
}

func (m *magicLinkMethod) settings(w http.ResponseWriter, r *http.Request, status int, msg, ok string) {
	u, _ := UserFrom(r.Context())
	email, err := m.s.Auth.Email(r.Context(), u.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	m.s.renderSettings(w, r, status, map[string]any{"Email": email, "EmailError": msg, "EmailOK": ok})
}

func (m *magicLinkMethod) changeEmail(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ogiltigt formulär.", http.StatusBadRequest)
		return
	}
	if !m.changeLim.take(clientIP(r)) {
		m.settings(w, r, http.StatusTooManyRequests, mailLimited, "")
		return
	}
	newEmail, err := auth.NormalizeEmail(r.PostForm.Get("email"))
	if err != nil {
		m.settings(w, r, http.StatusBadRequest, "Ange en giltig mejladress.", "")
		return
	}
	ctx := r.Context()
	u, _ := UserFrom(ctx)
	oldEmail, err := m.s.Auth.Email(ctx, u.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	if oldEmail == "" || newEmail == oldEmail {
		m.settings(w, r, http.StatusBadRequest, "Ange en annan mejladress. Saknar kontot mejladress behöver administratören lägga till en.", "")
		return
	}
	if !m.emailLim.take(newEmail) || !m.emailLim.take(oldEmail) {
		m.settings(w, r, http.StatusTooManyRequests, mailLimited, "")
		return
	}
	c, err := r.Cookie(CookieName)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	// Alert the existing mailbox before a link to change the account
	// can be issued. The alert contains no account credentials.
	if err := m.mail.Send(ctx, mail.Message{
		To: oldEmail, Subject: "Begäran om att byta mejladress på Filmkväll",
		Text: "Någon har begärt att byta mejladressen för ditt Filmkvällskonto. Kontakta administratören om det inte var du.",
		HTML: "<p>Någon har begärt att byta mejladressen för ditt Filmkvällskonto. Kontakta administratören om det inte var du.</p>",
	}); err != nil {
		m.settings(w, r, http.StatusBadGateway, mailFailed, "")
		return
	}
	token, err := m.s.Auth.IssueEmailChange(ctx, u.ID, c.Value, oldEmail, newEmail)
	if errors.Is(err, auth.ErrNotFound) {
		m.settings(w, r, http.StatusConflict, "Mejladressen kunde inte ändras. Försök igen med en annan adress.", "")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if !m.deliver(ctx, newEmail, token, true, false) {
		m.settings(w, r, http.StatusBadGateway, mailFailed, "")
		return
	}
	m.settings(w, r, http.StatusOK, "", "Vi har skickat en bekräftelselänk till din nya mejladress. Adressen ändras när du bekräftar den.")
}
