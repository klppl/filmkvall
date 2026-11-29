package server

import (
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
)

var loginLinkRe = regexp.MustCompile(`/in/([A-Za-z0-9_-]{43})`)

func linkApp(t *testing.T) (*httptest.Server, *Server) {
	return newTestAppCfg(t, func(c *config.Config) { c.AuthMode = config.AuthLink })
}

// linkSignup registers an account in link mode and returns the logged-in
// client, the save page and the token shown on it.
func linkSignup(t *testing.T, ts *httptest.Server, username string, extra ...string) (*http.Client, string, string) {
	t.Helper()
	c := client(t)
	v := url.Values{"username": {username}, "name": {strings.ToUpper(username[:1]) + username[1:]}}
	for i := 0; i+1 < len(extra); i += 2 {
		v.Set(extra[i], extra[i+1])
	}
	r, body := postBody(t, c, ts.URL+"/registrera", v)
	m := loginLinkRe.FindStringSubmatch(body)
	if r.StatusCode != http.StatusOK || m == nil {
		t.Fatalf("link sign-up %s: %d", username, r.StatusCode)
	}
	return c, body, m[1]
}

func sessionCount(t *testing.T, s *Server) int {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n)
	return n
}

func TestLinkSignupShowsLinkOnce(t *testing.T) {
	ts, s := linkApp(t)
	c, page, tok := linkSignup(t, ts, "alex")
	for _, want := range []string{"Spara den här länken – den är ditt enda sätt att logga in.", "Vi kan inte visa den igen.",
		"data:image/svg&#43;xml;base64,", "Jag har sparat länken", `action="/inloggningslank/sparad"`, "http://" + strings.TrimPrefix(ts.URL, "http://") + "/in/" + tok} {
		if !strings.Contains(page, want) {
			t.Errorf("save page lacks %q", want)
		}
	}
	// Logged in on this device in any case.
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != 200 {
		t.Fatal("not logged in after sign-up")
	}
	// Only the hash is stored.
	var hash, at string
	s.DB.QueryRow(`SELECT login_link_hash, login_link_at FROM users WHERE username = 'alex'`).Scan(&hash, &at)
	if hash != auth.HashToken(tok) || at == "" {
		t.Fatal("link must be stored as its SHA-256")
	}
	var leaked int
	s.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE instr(login_link_hash || name || username, ?) > 0`, tok).Scan(&leaked)
	if leaked != 0 {
		t.Fatal("plain token stored")
	}
	// The page is the response to the sign-up POST: nothing serves it again.
	if r, body := postBody(t, client(t), ts.URL+"/registrera", url.Values{"username": {"alex"}, "name": {"Alex"}}); r.StatusCode != http.StatusConflict || strings.Contains(body, tok) {
		t.Fatalf("re-posting the sign-up: %d", r.StatusCode)
	}
	for _, p := range []string{"/", "/brader", "/installningar", "/api/me", "/registrera"} {
		if _, body := get(t, c, ts.URL+p); strings.Contains(body, tok) {
			t.Fatalf("%s shows the link again", p)
		}
	}
	// "Fortsätt" needs the box ticked.
	if r := post(t, c, ts.URL+"/inloggningslank/sparad", url.Values{"next": {"/brader"}}); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("continue without saving: %d", r.StatusCode)
	}
	if r := post(t, c, ts.URL+"/inloggningslank/sparad", url.Values{"saved": {"1"}, "next": {"/brader"}}); r.Header.Get("Location") != "/brader" {
		t.Fatalf("continue: %s", r.Header.Get("Location"))
	}
	if _, form := get(t, client(t), ts.URL+"/registrera"); strings.Contains(form, `name="password"`) {
		t.Fatal("no password field in link mode")
	}
}

func TestLinkLoginOnlyViaPost(t *testing.T) {
	ts, s := linkApp(t)
	_, _, tok := linkSignup(t, ts, "alex")
	before := sessionCount(t, s)

	c := client(t)
	r, page := get(t, c, ts.URL+"/in/"+tok)
	if r.StatusCode != 200 || !strings.Contains(page, "Logga in som Alex") || len(r.Cookies()) != 0 {
		t.Fatalf("landing: %d cookies=%d", r.StatusCode, len(r.Cookies()))
	}
	if r.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("landing must not leak its URL as referrer")
	}
	if sessionCount(t, s) != before {
		t.Fatal("GET (a link preview) created a session")
	}
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != 401 {
		t.Fatal("GET logged in")
	}
	r = post(t, c, ts.URL+"/in/"+tok, url.Values{"remember": {"1"}})
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/" {
		t.Fatalf("POST login: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	for _, ck := range r.Cookies() {
		if ck.Name == CookieName && ck.Expires.Before(time.Now().Add(170*24*time.Hour)) {
			t.Fatalf("remembered device should get a long session, expires %v", ck.Expires)
		}
	}
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != 200 {
		t.Fatal("POST did not log in")
	}

	// Unknown tokens: one generic answer, for GET and POST alike.
	other := strings.Repeat("A", 43)
	r1, b1 := get(t, client(t), ts.URL+"/in/"+other)
	r2, b2 := get(t, client(t), ts.URL+"/in/kort")
	if r1.StatusCode != 404 || r2.StatusCode != 404 || b1 != b2 || strings.Contains(b1, "Alex") {
		t.Fatalf("unknown tokens: %d %d", r1.StatusCode, r2.StatusCode)
	}
	if r, body := postBody(t, client(t), ts.URL+"/in/"+other, nil); r.StatusCode != 404 || len(r.Cookies()) != 0 || body != b1 {
		t.Fatalf("unknown POST: %d", r.StatusCode)
	}
	// Cross-origin POST is refused.
	req, _ := http.NewRequest("POST", ts.URL+"/in/"+tok, nil)
	req.Header.Set("Origin", "https://evil.example")
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin link login: %d", resp.StatusCode)
	}
}

func TestLinkLoginPage(t *testing.T) {
	ts, _ := linkApp(t)
	_, _, tok := linkSignup(t, ts, "alex")
	_, page := get(t, client(t), ts.URL+"/login")
	if !strings.Contains(page, "personliga inloggningslänk") || !strings.Contains(page, "Be administratören om en ny") || strings.Contains(page, `type="password"`) {
		t.Fatal("login page explains the link")
	}
	if r, body := postBody(t, client(t), ts.URL+"/login", url.Values{"link": {"https://fel.example/in/" + strings.Repeat("B", 43)}}); r.StatusCode != 404 || !strings.Contains(body, "Länken fungerar inte") {
		t.Fatalf("bad paste: %d", r.StatusCode)
	}
	c := client(t)
	r := post(t, c, ts.URL+"/login", url.Values{"link": {"  " + ts.URL + "/in/" + tok + "?next=/sedda "}, "next": {"/brader"}})
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/brader" {
		t.Fatalf("paste login: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
}

func TestLinkNextForBoardInvites(t *testing.T) {
	ts, _ := linkApp(t)
	a, _, _ := linkSignup(t, ts, "alex")
	_, _, malinTok := linkSignup(t, ts, "malin")
	id := createBoard(t, a, ts.URL, "Fredag")
	inv := inviteToken(t, a, ts.URL, id)
	next := "/inbjudan/" + inv

	// Opening the personal link with ?next= keeps it through the login.
	m := client(t)
	_, page := get(t, m, ts.URL+"/in/"+malinTok+"?next="+url.QueryEscape(next))
	if !strings.Contains(page, `name="next" value="`+next+`"`) {
		t.Fatal("landing keeps next")
	}
	r := post(t, m, ts.URL+"/in/"+malinTok, url.Values{"next": {next}})
	if r.Header.Get("Location") != next {
		t.Fatalf("next after login: %s", r.Header.Get("Location"))
	}
	if r := post(t, m, ts.URL+"/in/"+malinTok, url.Values{"next": {"https://evil.example/"}}); r.Header.Get("Location") != "/" {
		t.Fatal("next must stay on the site")
	}
	if r := post(t, m, ts.URL+next, nil); r.Header.Get("Location") != fmt.Sprintf("/b/%d/samla", id) {
		t.Fatalf("accept: %s", r.Header.Get("Location"))
	}
	// Sign-up from an invite: the save page continues to the board.
	tok2 := inviteToken(t, a, ts.URL, createBoard(t, a, ts.URL, "Lördag"))
	_, save, _ := linkSignup(t, ts, "nykomling", "invite", tok2)
	if !regexp.MustCompile(`name="next" value="/b/\d+/samla"`).MatchString(save) {
		t.Fatal("save page continues to the joined board")
	}
}

func TestLinkRenew(t *testing.T) {
	ts, _ := linkApp(t)
	c, _, old := linkSignup(t, ts, "alex")
	other := client(t)
	post(t, other, ts.URL+"/in/"+old, nil)
	_, settings := get(t, c, ts.URL+"/installningar")
	if !strings.Contains(settings, "Skapa ny inloggningslänk") || strings.Contains(settings, old) {
		t.Fatal("settings offers a new link and never shows the old one")
	}
	if r := post(t, c, ts.URL+"/installningar/lank", nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("renew needs confirmation: %d", r.StatusCode)
	}
	r, page := postBody(t, c, ts.URL+"/installningar/lank", url.Values{"confirm": {"1"}})
	m := loginLinkRe.FindStringSubmatch(page)
	if r.StatusCode != 200 || m == nil || m[1] == old || !strings.Contains(page, "Spara den här länken") {
		t.Fatalf("renew: %d", r.StatusCode)
	}
	if r := post(t, client(t), ts.URL+"/in/"+old, nil); r.StatusCode != 404 {
		t.Fatal("old link still works")
	}
	if r, _ := get(t, other, ts.URL+"/api/me"); r.StatusCode != 401 {
		t.Fatal("other sessions must end")
	}
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != 200 {
		t.Fatal("this session stays")
	}
	if r := post(t, client(t), ts.URL+"/in/"+m[1], nil); r.StatusCode != http.StatusSeeOther {
		t.Fatal("new link works")
	}
}

func TestLinkAdminCreateResetAndMigratedAccounts(t *testing.T) {
	ts, s := newAdminTestApp(t, config.Config{AdminUsername: testAdminUser, AdminPassword: testAdminPass,
		AuthMode: config.AuthLink, Signup: config.SignupClosed})
	// An account from password mode has no link.
	s.DB.Exec(`INSERT INTO users(username, name, password_hash) VALUES ('gammal', 'Gammal', 'x')`)
	admin := client(t)
	loginAdmin(t, ts, admin)
	if _, page := get(t, admin, ts.URL+"/admin"); !strings.Contains(page, "Ingen länk – återställ") {
		t.Fatal("migrated account shows it needs a reset")
	}
	if r := post(t, client(t), ts.URL+"/login", url.Values{"link": {"x"}}); r.StatusCode != 404 {
		t.Fatal("no way in without a link")
	}

	r, page := postBody(t, admin, ts.URL+"/admin/konton", url.Values{"username": {"malin"}, "name": {"Malin"}})
	m := loginLinkRe.FindStringSubmatch(page)
	if r.StatusCode != 200 || m == nil || !strings.Contains(page, "data:image/svg&#43;xml;base64,") || !strings.Contains(page, "Visas bara nu") {
		t.Fatalf("admin create: %d", r.StatusCode)
	}
	first := m[1]
	if _, again := get(t, admin, ts.URL+"/admin"); strings.Contains(again, first) || !strings.Contains(again, "Länk skapad") {
		t.Fatal("link shown once; status shows the date")
	}
	malin := client(t)
	if r := post(t, malin, ts.URL+"/in/"+first, nil); r.StatusCode != http.StatusSeeOther {
		t.Fatal("handed-over link works")
	}

	u, _ := s.Auth.UserByUsername(t.Context(), "malin")
	_, page = postBody(t, admin, fmt.Sprintf("%s/admin/konton/%d/aterstall", ts.URL, u.ID), nil)
	m = loginLinkRe.FindStringSubmatch(page)
	if m == nil || m[1] == first {
		t.Fatal("reset shows a new link")
	}
	if r, _ := get(t, malin, ts.URL+"/api/me"); r.StatusCode != 401 {
		t.Fatal("reset must end the user's sessions")
	}
	if r := post(t, client(t), ts.URL+"/in/"+first, nil); r.StatusCode != 404 {
		t.Fatal("old link must stop working")
	}
	if r := post(t, client(t), ts.URL+"/in/"+m[1], nil); r.StatusCode != http.StatusSeeOther {
		t.Fatal("new link works")
	}
	// Reset also rescues the migrated account.
	g, _ := s.Auth.UserByUsername(t.Context(), "gammal")
	_, page = postBody(t, admin, fmt.Sprintf("%s/admin/konton/%d/aterstall", ts.URL, g.ID), nil)
	if m := loginLinkRe.FindStringSubmatch(page); m == nil || post(t, client(t), ts.URL+"/in/"+m[1], nil).StatusCode != http.StatusSeeOther {
		t.Fatal("migrated account can log in after reset")
	}
}

func TestLinkRateLimited(t *testing.T) {
	ts, _ := linkApp(t)
	_, _, tok := linkSignup(t, ts, "alex")
	c := client(t)
	for i := 0; i < loginLimit; i++ {
		post(t, c, ts.URL+"/in/"+strings.Repeat("C", 43), nil)
	}
	if r := post(t, c, ts.URL+"/in/"+tok, nil); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("want 429, got %d", r.StatusCode)
	}
	if r, _ := get(t, c, ts.URL+"/in/"+tok); r.StatusCode != http.StatusTooManyRequests {
		t.Fatal("landing is limited too")
	}
}
