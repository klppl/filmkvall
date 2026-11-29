package server

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"filmkvall/internal/auth"
	"filmkvall/internal/config"
	"filmkvall/internal/db"
	"filmkvall/internal/mail"
)

const magicTestOrigin = "https://film.example.test"

var magicTestLink = regexp.MustCompile(magicTestOrigin + magicLinkPath + `[A-Za-z0-9_-]{43}`)

type resendTestMessage struct {
	From, Subject, Text, HTML string
	To                        []string
}

func newMagicTestApp(t *testing.T, status int) (*httptest.Server, *Server, <-chan resendTestMessage) {
	t.Helper()
	const from = "Filmkväll <filmkvall@example.test>"
	messages := make(chan resendTestMessage, 16)
	resend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/emails" ||
			r.Header.Get("Authorization") != "Bearer fake-key" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected Resend request")
		}
		var msg resendTestMessage
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			t.Errorf("decode Resend payload: %v", err)
		}
		if msg.From != from || len(msg.To) != 1 || msg.Subject == "" || msg.Text == "" || msg.HTML == "" {
			t.Error("incomplete Resend payload")
		}
		messages <- msg
		w.WriteHeader(status)
		if status != http.StatusOK {
			// Exercise provider responses which echo a credential and key.
			fmt.Fprint(w, msg.Text, " fake-key")
		}
	}))
	t.Cleanup(resend.Close)
	ts, s := newTestAppCfg(t, func(c *config.Config) {
		c.AuthMode, c.PublicURL = config.AuthMagicLink, magicTestOrigin
		c.ResendAPIKey, c.MailFrom, c.ResendBaseURL = "fake-key", from, resend.URL
		c.AdminUsername, c.AdminPassword = testAdminUser, testAdminPass
	})
	return ts, s, messages
}

func readMagicMail(t *testing.T, messages <-chan resendTestMessage) resendTestMessage {
	t.Helper()
	select {
	case msg := <-messages:
		return msg
	case <-time.After(3 * time.Second):
		t.Fatal("no mail arrived")
		return resendTestMessage{}
	}
}

func mailPath(t *testing.T, msg resendTestMessage, email, subject string) string {
	t.Helper()
	link := magicTestLink.FindString(msg.Text)
	if len(msg.To) != 1 || msg.To[0] != email || msg.Subject != subject || link == "" ||
		!strings.Contains(msg.Text, linkLifetime) || !strings.Contains(msg.HTML, link) ||
		!strings.Contains(msg.HTML, linkLifetime) {
		t.Fatal("unexpected message or missing link")
	}
	return strings.TrimPrefix(link, magicTestOrigin)
}

func magicSignup(username, email string) url.Values {
	return url.Values{"username": {username}, "name": {username}, "email": {email}}
}

func signupMagicAccount(t *testing.T, ts *httptest.Server, messages <-chan resendTestMessage, who string) *http.Client {
	t.Helper()
	username, name := testUser(who)
	email := username + "@example.test"
	c := client(t)
	form := magicSignup(username, email)
	form.Set("name", name)
	r, body := postBody(t, c, ts.URL+"/registrera", form)
	if r.StatusCode != http.StatusOK || !strings.Contains(body, "Kolla din inkorg") || magicTestLink.MatchString(body) {
		t.Fatalf("signup: %d", r.StatusCode)
	}
	path := mailPath(t, readMagicMail(t, messages), email, "Logga in på Filmkväll")
	if r := post(t, c, ts.URL+path, nil); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("consume signup link: %d", r.StatusCode)
	}
	return c
}

func TestMagicLinkStartup(t *testing.T) {
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, env := range []string{"RESEND_API_KEY", "MAIL_FROM", "PUBLIC_URL"} {
		t.Run(env, func(t *testing.T) {
			t.Setenv("AUTH_MODE", config.AuthMagicLink)
			t.Setenv("SIGNUP", config.SignupOpen)
			t.Setenv("RESEND_API_KEY", "fake-key")
			t.Setenv("MAIL_FROM", "sender@example.test")
			t.Setenv("PUBLIC_URL", magicTestOrigin)
			t.Setenv(env, "")
			_, err := New(config.Load(), d)
			if err == nil || !strings.Contains(err.Error(), env+" is required") {
				t.Fatalf("missing config: %v", err)
			}
		})
	}
}

func TestMagicLinkLogin(t *testing.T) {
	ts, s, messages := newMagicTestApp(t, http.StatusOK)
	owner := signupMagicAccount(t, ts, messages, "owner")
	_ = signupMagicAccount(t, ts, messages, "guest")
	boardID := createBoard(t, owner, ts.URL, "Fredag")
	next := "/inbjudan/" + inviteToken(t, owner, ts.URL, boardID)
	c := client(t)
	const guestEmail = "guest@example.test"

	request := func(email, next string) (int, string) {
		r, body := postBody(t, c, ts.URL+"/login", url.Values{"email": {email}, "next": {next}})
		return r.StatusCode, body
	}
	status, known := request(" Guest@EXAMPLE.TEST ", next)
	path := mailPath(t, readMagicMail(t, messages), guestEmail, "Logga in på Filmkväll")
	unknownStatus, unknown := request("nobody@example.test", next)
	if status != http.StatusOK || status != unknownStatus || known != unknown || !strings.Contains(known, magicLoginSent) {
		t.Fatal("login response depends on account existence")
	}
	token := strings.TrimPrefix(path, magicLinkPath)
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		t.Fatal("expected 32 random bytes in link")
	}
	sum := sha256.Sum256([]byte(token))
	var stored string
	if err := s.DB.QueryRow(`SELECT token_hash FROM magic_links`).Scan(&stored); err != nil || stored != hex.EncodeToString(sum[:]) {
		t.Fatal("token hash missing")
	}

	r, page := get(t, c, ts.URL+path)
	if r.StatusCode != http.StatusOK || r.Header.Get("Set-Cookie") != "" ||
		!strings.Contains(page, `<form method="post"`) || !strings.Contains(page, "Logga in") {
		t.Fatalf("landing page: %d", r.StatusCode)
	}
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != http.StatusUnauthorized {
		t.Fatal("GET signed in the client")
	}
	request(guestEmail, "/")
	other := mailPath(t, readMagicMail(t, messages), guestEmail, "Logga in på Filmkväll")

	bad, err := http.NewRequest(http.MethodPost, ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	bad.Header.Set("Origin", "https://unrelated.example.test")
	r, err = c.Do(bad)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin POST: %d", r.StatusCode)
	}
	r = post(t, c, ts.URL+path, nil)
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != next {
		t.Fatalf("consumption lost board invite: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r = post(t, c, ts.URL+next, nil)
	if want := fmt.Sprintf("/b/%d/samla", boardID); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != want {
		t.Fatalf("accept invite following magic link: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	for _, invalid := range []string{path, other, magicLinkPath + "wrong"} {
		r, body := postBody(t, client(t), ts.URL+invalid, nil)
		if r.StatusCode != http.StatusBadRequest || !strings.Contains(body, "Länken gäller inte") {
			t.Fatalf("used, revoked or invalid link: %d", r.StatusCode)
		}
	}
}

type magicTestSender func(context.Context, mail.Message) error

func (f magicTestSender) Send(ctx context.Context, msg mail.Message) error { return f(ctx, msg) }

func TestMagicLinkLoginDoesNotWaitForMail(t *testing.T) {
	ts, s, messages := newMagicTestApp(t, http.StatusOK)
	_ = signupMagicAccount(t, ts, messages, "slowmail")
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	s.method.(*magicLinkMethod).mail = magicTestSender(func(ctx context.Context, _ mail.Message) error {
		close(started)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})

	body := url.Values{"email": {"slowmail@example.test"}}.Encode()
	r := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h := s.Handler()
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(w, r)
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("login did not start mail delivery")
	}
	select {
	case <-done:
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), magicLoginSent) {
			t.Fatalf("login with pending mail: %d", w.Code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("login waited for the mail provider")
	}
}

func TestMagicLinkExpiry(t *testing.T) {
	ts, s, messages := newMagicTestApp(t, http.StatusOK)
	c := client(t)
	r := post(t, c, ts.URL+"/registrera", magicSignup("expiry", "expiry@example.test"))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("signup: %d", r.StatusCode)
	}
	path := mailPath(t, readMagicMail(t, messages), "expiry@example.test", "Logga in på Filmkväll")
	var until string
	if err := s.DB.QueryRow(`SELECT expires_at FROM magic_links`).Scan(&until); err != nil {
		t.Fatal(err)
	}
	expires, err := time.Parse(time.DateTime, until)
	if err != nil || time.Until(expires) < 14*time.Minute || time.Until(expires) > auth.MagicLinkTTL {
		t.Fatalf("expiry: %s (%v)", until, err)
	}
	s.Auth.Now = func() time.Time { return expires }
	for _, call := range []func() (*http.Response, string){
		func() (*http.Response, string) { return get(t, c, ts.URL+path) },
		func() (*http.Response, string) { return postBody(t, c, ts.URL+path, nil) },
	} {
		r, body := call()
		if r.StatusCode != http.StatusBadRequest || !strings.Contains(body, "Länken gäller inte") {
			t.Fatalf("expired link: %d", r.StatusCode)
		}
	}
}

func TestMagicLinkSignupViaInvite(t *testing.T) {
	ts, s, messages := newMagicTestApp(t, http.StatusOK)
	owner := signupMagicAccount(t, ts, messages, "host")
	boardID := createBoard(t, owner, ts.URL, "Fredag")
	invite := inviteToken(t, owner, ts.URL, boardID)
	c := client(t)
	for _, invalid := range []struct {
		email string
		code  int
	}{
		{"broken", http.StatusBadRequest},
		{"HOST@EXAMPLE.TEST", http.StatusConflict},
	} {
		form := magicSignup("newcomer", invalid.email)
		form.Set("invite", invite)
		if r := post(t, c, ts.URL+"/registrera", form); r.StatusCode != invalid.code {
			t.Fatalf("invalid or duplicate address: %d", r.StatusCode)
		}
	}
	form := magicSignup("newcomer", " Newcomer@EXAMPLE.TEST ")
	form.Set("invite", invite)
	r, body := postBody(t, c, ts.URL+"/registrera", form)
	if r.StatusCode != http.StatusOK || !strings.Contains(body, "Kolla din inkorg") {
		t.Fatalf("signup via invite: %d", r.StatusCode)
	}
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != http.StatusUnauthorized {
		t.Fatal("signup started a session before link confirmation")
	}
	u, err := s.Auth.UserByUsername(t.Context(), "newcomer")
	if err != nil {
		t.Fatal(err)
	}
	const email = "newcomer@example.test"
	if stored, err := s.Auth.Email(t.Context(), u.ID); err != nil || stored != email {
		t.Fatalf("signup did not normalize the stored email: %q (%v)", stored, err)
	}
	path := mailPath(t, readMagicMail(t, messages), email, "Logga in på Filmkväll")
	r = post(t, c, ts.URL+path, nil)
	if want := fmt.Sprintf("/b/%d/samla", boardID); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != want {
		t.Fatalf("signup link lost the board invite: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
}

func TestMagicLinkMailFailure(t *testing.T) {
	for _, providerStatus := range []int{http.StatusUnprocessableEntity, http.StatusInternalServerError} {
		t.Run(fmt.Sprint(providerStatus), func(t *testing.T) {
			ts, _, messages := newMagicTestApp(t, providerStatus)
			c := client(t)
			r, body := postBody(t, c, ts.URL+"/registrera", magicSignup("mailfail", "mailfail@example.test"))
			path := mailPath(t, readMagicMail(t, messages), "mailfail@example.test", "Logga in på Filmkväll")
			if r.StatusCode != http.StatusBadGateway || !strings.Contains(body, mailFailed) ||
				strings.Contains(body, path) || strings.Contains(body, "fake-key") || r.Header.Get("Set-Cookie") != "" {
				t.Fatalf("provider failure response: %d", r.StatusCode)
			}
			if r, _ := get(t, c, ts.URL+path); r.StatusCode != http.StatusBadRequest {
				t.Fatalf("undelivered link still usable: %d", r.StatusCode)
			}
			r, known := postBody(t, c, ts.URL+"/login", url.Values{"email": {"mailfail@example.test"}})
			_ = readMagicMail(t, messages)
			unknown, unknownBody := postBody(t, c, ts.URL+"/login", url.Values{"email": {"unknown@example.test"}})
			if r.StatusCode != http.StatusOK || unknown.StatusCode != r.StatusCode || known != unknownBody {
				t.Fatal("provider errors disclose account existence via login")
			}
		})
	}
}

func TestMagicLinkEmailRateLimit(t *testing.T) {
	ts, s, messages := newMagicTestApp(t, http.StatusOK)
	_ = signupMagicAccount(t, ts, messages, "limited")
	h := s.Handler()
	for i := range 4 {
		body := url.Values{"email": {" LIMITED@example.test "}}.Encode()
		r := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.RemoteAddr = fmt.Sprintf("192.0.2.%d:4096", i+1)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), magicLoginSent) {
			t.Fatalf("limited response: %d", w.Code)
		}
		if i < 2 {
			_ = readMagicMail(t, messages)
		}
	}
	select {
	case <-messages:
		t.Fatal("more than 3 mails sent to one address")
	case <-time.After(100 * time.Millisecond):
	}
	// Even different addresses cannot exceed the per-IP budget.
	for i := range loginLimit + 1 {
		body := url.Values{"email": {fmt.Sprintf("nobody%d@example.test", i)}}.Encode()
		r := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if i == loginLimit && w.Code != http.StatusTooManyRequests {
			t.Fatalf("per-IP limit: %d", w.Code)
		}
	}
}

func TestMagicLinkEmailChange(t *testing.T) {
	ts, _, messages := newMagicTestApp(t, http.StatusOK)
	c := signupMagicAccount(t, ts, messages, "change")
	const oldEmail, newEmail = "change@example.test", "new@example.test"
	other := client(t)
	r := post(t, other, ts.URL+"/login", url.Values{"email": {oldEmail}})
	if r.StatusCode != http.StatusOK {
		t.Fatalf("login link request: %d", r.StatusCode)
	}
	path := mailPath(t, readMagicMail(t, messages), oldEmail, "Logga in på Filmkväll")
	if r := post(t, other, ts.URL+path, nil); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("login on another browser: %d", r.StatusCode)
	}

	r, body := postBody(t, c, ts.URL+"/installningar/mejl", url.Values{"email": {" New@EXAMPLE.TEST "}})
	if r.StatusCode != http.StatusOK || !strings.Contains(body, "Adressen ändras när du bekräftar den.") ||
		!strings.Contains(body, oldEmail) || strings.Contains(body, newEmail) || magicTestLink.MatchString(body) {
		t.Fatalf("email change request: %d", r.StatusCode)
	}
	alert := readMagicMail(t, messages)
	if len(alert.To) != 1 || alert.To[0] != oldEmail || magicTestLink.MatchString(alert.Text) || magicTestLink.MatchString(alert.HTML) {
		t.Fatal("existing address must receive a notification without a credential")
	}
	path = mailPath(t, readMagicMail(t, messages), newEmail, "Bekräfta din nya mejladress på Filmkväll")
	r, body = get(t, c, ts.URL+path)
	if r.StatusCode != http.StatusOK || !strings.Contains(body, "Bekräfta mejladress") {
		t.Fatalf("email change landing: %d", r.StatusCode)
	}
	_, body = get(t, c, ts.URL+"/installningar")
	if !strings.Contains(body, oldEmail) || strings.Contains(body, newEmail) {
		t.Fatal("GET changed the account email")
	}
	r = post(t, c, ts.URL+path, nil)
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/installningar" {
		t.Fatalf("email confirmation: %d", r.StatusCode)
	}
	_, body = get(t, c, ts.URL+r.Header.Get("Location"))
	if !strings.Contains(body, newEmail) || strings.Contains(body, oldEmail) {
		t.Fatal("POST did not change account email")
	}
	if r, _ = get(t, other, ts.URL+"/api/me"); r.StatusCode != http.StatusUnauthorized {
		t.Fatal("email change kept another browser signed in")
	}
}

func TestMagicLinkAdmin(t *testing.T) {
	ts, s, messages := newMagicTestApp(t, http.StatusOK)
	admin := client(t)
	loginAdmin(t, ts, admin)
	const email = "alex@example.test"
	r, body := postBody(t, admin, ts.URL+"/admin/konton", magicSignup("alex", email))
	welcome := mailPath(t, readMagicMail(t, messages), email, "Logga in på Filmkväll")
	if r.StatusCode != http.StatusOK || !strings.Contains(body, magicTestOrigin+welcome) ||
		!strings.Contains(body, "a…@example.test") || strings.Contains(body, email) {
		t.Fatalf("admin create: %d", r.StatusCode)
	}
	if _, body := get(t, admin, ts.URL+"/admin"); strings.Contains(body, welcome) {
		t.Fatal("admin dashboard persisted the welcome link")
	}
	c := client(t)
	if r := post(t, c, ts.URL+welcome, nil); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("welcome link: %d", r.StatusCode)
	}
	if r := post(t, client(t), ts.URL+"/login", url.Values{"email": {email}}); r.StatusCode != http.StatusOK {
		t.Fatalf("login link request: %d", r.StatusCode)
	}
	outstanding := mailPath(t, readMagicMail(t, messages), email, "Logga in på Filmkväll")
	account, err := s.Auth.UserByUsername(t.Context(), "alex")
	if err != nil {
		t.Fatal(err)
	}
	const newEmail = "replacement@example.test"
	reset := fmt.Sprintf("%s/admin/konton/%d/aterstall", ts.URL, account.ID)
	r, body = postBody(t, admin, reset, url.Values{"email": {newEmail}})
	replacement := mailPath(t, readMagicMail(t, messages), newEmail, "Logga in på Filmkväll")
	if r.StatusCode != http.StatusOK || !strings.Contains(body, magicTestOrigin+replacement) {
		t.Fatalf("admin reset: %d", r.StatusCode)
	}
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != http.StatusUnauthorized {
		t.Fatal("admin reset kept a player session active")
	}
	if r := post(t, c, ts.URL+outstanding, nil); r.StatusCode != http.StatusBadRequest {
		t.Fatal("admin reset kept an old link valid")
	}
	if r := post(t, c, ts.URL+replacement, nil); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("admin reset link: %d", r.StatusCode)
	}
}

func TestMagicLinkAdminLegacyAndMailFailure(t *testing.T) {
	ts, s, messages := newMagicTestApp(t, http.StatusInternalServerError)
	admin := client(t)
	loginAdmin(t, ts, admin)
	var legacy int64
	if err := s.DB.QueryRow(`INSERT INTO users(username, name) VALUES ('legacy', 'Legacy') RETURNING id`).Scan(&legacy); err != nil {
		t.Fatal(err)
	}
	_, body := get(t, admin, ts.URL+"/admin")
	if !strings.Contains(body, "Saknar mejladress") {
		t.Fatal("admin dashboard does not identify the legacy account")
	}

	r, body := postBody(t, admin, ts.URL+"/admin/konton", magicSignup("manual", "manual@example.test"))
	welcome := mailPath(t, readMagicMail(t, messages), "manual@example.test", "Logga in på Filmkväll")
	if r.StatusCode != http.StatusOK || !strings.Contains(body, "Mejlet kunde inte skickas.") ||
		!strings.Contains(body, welcome) || strings.Contains(body, "fake-key") {
		t.Fatalf("provider failure for admin create: %d", r.StatusCode)
	}
	if r := post(t, client(t), ts.URL+welcome, nil); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("manual welcome link: %d", r.StatusCode)
	}

	reset := fmt.Sprintf("%s/admin/konton/%d/aterstall", ts.URL, legacy)
	r, body = postBody(t, admin, reset, nil)
	if r.StatusCode != http.StatusOK || !strings.Contains(body, "Ange en mejladress vid återställning") || magicTestLink.MatchString(body) {
		t.Fatalf("legacy reset without email: %d", r.StatusCode)
	}
	r, body = postBody(t, admin, reset, url.Values{"email": {"legacy@example.test"}})
	link := mailPath(t, readMagicMail(t, messages), "legacy@example.test", "Logga in på Filmkväll")
	if r.StatusCode != http.StatusOK || !strings.Contains(body, "Mejlet kunde inte skickas.") ||
		!strings.Contains(body, link) || strings.Contains(body, "fake-key") {
		t.Fatalf("provider failure for legacy reset: %d", r.StatusCode)
	}
	if r := post(t, client(t), ts.URL+link, nil); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("manual reset link: %d", r.StatusCode)
	}
}
