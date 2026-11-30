package server

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"filmkvall/internal/config"
	"filmkvall/internal/db"
)

func signup(username, name, pw string, extra ...string) url.Values {
	v := url.Values{"username": {username}, "name": {name}, "password": {pw}, "confirm": {pw}}
	for i := 0; i+1 < len(extra); i += 2 {
		v.Set(extra[i], extra[i+1])
	}
	return v
}

func postBody(t *testing.T, c *http.Client, u string, v url.Values) (*http.Response, string) {
	t.Helper()
	resp, err := c.PostForm(u, v)
	if err != nil {
		t.Fatal(err)
	}
	return resp, readAll(resp)
}

func withSignup(mode string) func(*config.Config) {
	return func(c *config.Config) { c.Signup = mode }
}

func TestUnimplementedAuthModeRefusesToStart(t *testing.T) {
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, mode := range []string{config.AuthMagicLink, config.AuthLink} {
		if methods[mode] != nil {
			continue // implemented by now
		}
		_, err := New(config.Config{AuthMode: mode}, d)
		if err == nil || err.Error() != "AUTH_MODE="+mode+" is not implemented yet" {
			t.Fatalf("%s: %v", mode, err)
		}
	}
	if _, err := New(config.Config{AuthMode: "ldap"}, d); err == nil {
		t.Fatal("unknown AUTH_MODE accepted")
	}
	if _, err := New(config.Config{Signup: "maybe"}, d); err == nil {
		t.Fatal("unknown SIGNUP accepted")
	}
}

func TestSignupOpen(t *testing.T) {
	ts := newTestServer(t)
	c := client(t)
	_, body := get(t, c, ts.URL+"/registrera")
	if strings.Contains(body, `name="code"`) {
		t.Fatal("open sign-up needs no code")
	}
	for _, tc := range []struct {
		v    url.Values
		want int
		msg  string
	}{
		{signup("a", "A", "popcorn-1"), 400, "Användarnamnet ska vara"},
		{signup("åsa", "Åsa", "popcorn-1"), 400, "Användarnamnet ska vara"},
		{signup("asa", " ", "popcorn-1"), 400, "Visningsnamnet måste vara"},
		{signup("asa", "Åsa", "kort"), 400, "minst 8 tecken"},
		{url.Values{"username": {"asa"}, "name": {"Åsa"}, "password": {"popcorn-1"}, "confirm": {"popcorn-2"}}, 400, "matchar inte"},
	} {
		r, body := postBody(t, c, ts.URL+"/registrera", tc.v)
		if r.StatusCode != tc.want || !strings.Contains(body, tc.msg) {
			t.Fatalf("%v: %d, want %d with %q", tc.v, r.StatusCode, tc.want, tc.msg)
		}
		if !strings.Contains(body, `value="`+html.EscapeString(tc.v.Get("username"))+`"`) {
			t.Fatal("form must be refilled")
		}
	}
	r := post(t, c, ts.URL+"/registrera", signup("Asa", "Åsa", "popcorn-1"))
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/" {
		t.Fatalf("register: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	if _, me := get(t, c, ts.URL+"/api/me"); !strings.Contains(me, `"username":"asa"`) || !strings.Contains(me, `"name":"Åsa"`) {
		t.Fatalf("logged in after sign-up: %s", me)
	}
	if r, body := postBody(t, client(t), ts.URL+"/registrera", signup("ASA", "Någon", "popcorn-2")); r.StatusCode != http.StatusConflict || !strings.Contains(body, "upptaget") {
		t.Fatalf("duplicate username: %d", r.StatusCode)
	}
}

func TestSignupInviteCodes(t *testing.T) {
	ts, s := newTestAppCfg(t, withSignup(config.SignupInvite))
	c := client(t)
	_, body := get(t, c, ts.URL+"/login")
	if !strings.Contains(body, `href="/registrera"`) {
		t.Fatal("login links to sign-up in invite mode")
	}
	_, body = get(t, c, ts.URL+"/registrera")
	if !strings.Contains(body, `name="code"`) {
		t.Fatal("invite mode asks for a code")
	}
	if r, body := postBody(t, c, ts.URL+"/registrera", signup("asa", "Åsa", "popcorn-1")); r.StatusCode != 400 || !strings.Contains(body, "registreringskoden") {
		t.Fatalf("no code: %d", r.StatusCode)
	}
	if r := post(t, c, ts.URL+"/registrera", signup("asa", "Åsa", "popcorn-1", "code", "AAAA-BBBB-CCCC")); r.StatusCode != 400 {
		t.Fatalf("unknown code: %d", r.StatusCode)
	}
	if n, _ := s.Auth.CountUsers(t.Context()); n != 0 {
		t.Fatal("a failed sign-up must not leave an account behind")
	}
	code, _ := s.Auth.CreateSignupCode(t.Context(), "Åsa", time.Time{})
	if r := post(t, c, ts.URL+"/registrera", signup("asa", "Åsa", "popcorn-1", "code", strings.ToLower(code))); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("valid code: %d", r.StatusCode)
	}
	if r, body := postBody(t, client(t), ts.URL+"/registrera", signup("bosse", "Bo", "popcorn-1", "code", code)); r.StatusCode != 400 || !strings.Contains(body, "gäller inte") {
		t.Fatalf("reused code: %d", r.StatusCode)
	}
	revoked, _ := s.Auth.CreateSignupCode(t.Context(), "", time.Time{})
	codes, _ := s.Auth.SignupCodes(t.Context())
	s.Auth.RevokeSignupCode(t.Context(), codes[0].ID)
	if r := post(t, client(t), ts.URL+"/registrera", signup("bob", "Bo", "popcorn-1", "code", revoked)); r.StatusCode != 400 {
		t.Fatalf("revoked code: %d", r.StatusCode)
	}
	expired, _ := s.Auth.CreateSignupCode(t.Context(), "", time.Now().Add(-time.Minute))
	if r := post(t, client(t), ts.URL+"/registrera", signup("bob", "Bo", "popcorn-1", "code", expired)); r.StatusCode != 400 {
		t.Fatalf("expired code: %d", r.StatusCode)
	}
}

func TestSignupClosed(t *testing.T) {
	ts := func() *httptest.Server { ts, _ := newTestAppCfg(t, withSignup(config.SignupClosed)); return ts }()
	c := client(t)
	if _, body := get(t, c, ts.URL+"/login"); strings.Contains(body, "/registrera") {
		t.Fatal("no sign-up link when closed")
	}
	if r, body := get(t, c, ts.URL+"/registrera"); r.StatusCode != http.StatusForbidden || !strings.Contains(body, "administratören") {
		t.Fatalf("GET closed: %d", r.StatusCode)
	}
	if r := post(t, c, ts.URL+"/registrera", signup("asa", "Åsa", "popcorn-1")); r.StatusCode != http.StatusForbidden {
		t.Fatalf("POST closed: %d", r.StatusCode)
	}
}

func TestSignupRateLimited(t *testing.T) {
	ts := newTestServer(t)
	c := client(t)
	for i := 0; i < signupLimit; i++ {
		post(t, c, ts.URL+"/registrera", signup("x", "X", "popcorn-1"))
	}
	if r := post(t, c, ts.URL+"/registrera", signup("valid", "Valid", "popcorn-1")); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("want 429, got %d", r.StatusCode)
	}
}

var tokenRe = regexp.MustCompile(`[A-Za-z0-9_-]{43}`)

func TestBoardInviteFlow(t *testing.T) {
	ts, _ := newTestAppCfg(t, func(c *config.Config) { c.PublicURL = "https://film.example" })
	a := login(t, ts, "1")
	b := login(t, ts, "2")
	carol := login(t, ts, "carol")
	id := createBoard(t, a, ts.URL, "Fredag")
	samla := fmt.Sprintf("%s/b/%d/samla", ts.URL, id)

	_, page := get(t, a, samla)
	if !strings.Contains(page, "Väntar på din filmkompis") || !strings.Contains(page, "https://film.example/inbjudan/") ||
		!strings.Contains(page, fmt.Sprintf(`src="/b/%d/inbjudan.svg"`, id)) || !strings.Contains(page, "Kopiera") {
		t.Fatal("creator sees the invite panel with PUBLIC_URL link and QR")
	}
	_, brader := get(t, a, ts.URL+"/brader")
	if !strings.Contains(brader, "Väntar på filmkompis") || !strings.Contains(brader, "Visa inbjudan") {
		t.Fatal("board card shows waiting + invite")
	}
	if _, api := get(t, a, ts.URL+"/api/boards"); tokenRe.MatchString(api) || !strings.Contains(api, `"waiting":true`) {
		t.Fatalf("API must not carry tokens: %s", api)
	}
	qr := fmt.Sprintf("%s/b/%d/inbjudan.svg", ts.URL, id)
	if r, svg := get(t, a, qr); r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(svg, "<svg") {
		t.Fatalf("QR: %d %s", r.StatusCode, r.Header.Get("Content-Type"))
	}
	if r, _ := get(t, b, qr); r.StatusCode != 404 {
		t.Fatal("QR is creator-only")
	}
	tok := inviteToken(t, a, ts.URL, id)

	// The invite page: board name, inviter's display name, rules. Nothing else.
	anon := client(t)
	r, inv := get(t, anon, ts.URL+"/inbjudan/"+tok)
	if r.StatusCode != 200 || !strings.Contains(inv, "Fredag") || !strings.Contains(inv, "Alexander") || !strings.Contains(inv, "50 filmer") {
		t.Fatalf("invite page: %d", r.StatusCode)
	}
	if strings.Contains(inv, ">alex<") || strings.Contains(inv, "@alex") || strings.Contains(inv, "/b/") {
		t.Fatal("invite page leaks more than the three fields")
	}
	if !strings.Contains(inv, "/login?next=%2Finbjudan%2F"+tok) || !strings.Contains(inv, "/registrera?inbjudan="+tok) {
		t.Fatal("logged out: offer login and sign-up that return to the invite")
	}
	if r.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("invite page must not leak its URL as referrer")
	}
	// Not logged in: accepting sends you to log in and back.
	if r := post(t, anon, ts.URL+"/inbjudan/"+tok, nil); r.Header.Get("Location") != "/login?next=%2Finbjudan%2F"+tok {
		t.Fatalf("anon accept: %s", r.Header.Get("Location"))
	}
	// Own invite is refused.
	if r, body := postBody(t, a, ts.URL+"/inbjudan/"+tok, nil); r.StatusCode != http.StatusConflict || !strings.Contains(body, "din egen inbjudan") {
		t.Fatalf("own invite: %d", r.StatusCode)
	}
	if _, body := get(t, a, ts.URL+"/inbjudan/"+tok); strings.Contains(body, "Acceptera inbjudan") {
		t.Fatal("no accept button on your own invite")
	}

	// Regenerate: the old link dies; revoke: no link at all.
	post(t, a, fmt.Sprintf("%s/b/%d/inbjudan", ts.URL, id), url.Values{"action": {"ny"}})
	tok2 := inviteToken(t, a, ts.URL, id)
	if tok2 == tok {
		t.Fatal("regenerate gave the same token")
	}
	if r, body := get(t, b, ts.URL+"/inbjudan/"+tok); r.StatusCode != 404 || !strings.Contains(body, "Inbjudan gäller inte längre") || strings.Contains(body, "Fredag") {
		t.Fatalf("old token: %d", r.StatusCode)
	}
	if r := post(t, a, fmt.Sprintf("%s/b/%d/inbjudan", ts.URL, id), url.Values{"action": {"aterkalla"}, "back": {"/brader"}}); r.Header.Get("Location") != fmt.Sprintf("/brader#b%d", id) {
		t.Fatalf("revoke redirect: %s", r.Header.Get("Location"))
	}
	if r, _ := get(t, b, ts.URL+"/inbjudan/"+tok2); r.StatusCode != 404 {
		t.Fatal("revoked token still works")
	}
	if _, page := get(t, a, samla); tokenRe.MatchString(strings.ReplaceAll(page, "inbjudan.svg", "")) && strings.Contains(page, "/inbjudan/") {
		t.Fatal("revoked invite still shown")
	}
	// Non-creators cannot manage the invite: bare 404.
	if r := post(t, b, fmt.Sprintf("%s/b/%d/inbjudan", ts.URL, id), url.Values{"action": {"ny"}}); r.StatusCode != 404 {
		t.Fatalf("non-member renew: %d", r.StatusCode)
	}

	// Accept, then the invite is used up for everyone else.
	post(t, a, fmt.Sprintf("%s/b/%d/inbjudan", ts.URL, id), url.Values{"action": {"ny"}})
	tok3 := inviteToken(t, a, ts.URL, id)
	if r := post(t, b, ts.URL+"/inbjudan/"+tok3, nil); r.Header.Get("Location") != fmt.Sprintf("/b/%d/samla", id) {
		t.Fatalf("accept: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	if r := post(t, carol, ts.URL+"/inbjudan/"+tok3, nil); r.StatusCode != 404 {
		t.Fatalf("third person: %d", r.StatusCode)
	}
	if r, _ := get(t, carol, samla); r.StatusCode != 404 {
		t.Fatal("carol is not a member")
	}
	if r := post(t, b, ts.URL+"/inbjudan/"+tok3, nil); r.StatusCode != 404 {
		t.Fatal("used invite cannot be accepted again")
	}
	if r, _ := get(t, a, qr); r.StatusCode != 404 {
		t.Fatal("no QR once the partner has joined")
	}
	_, brader = get(t, a, ts.URL+"/brader")
	if !strings.Contains(brader, "Med Malin") || !strings.Contains(brader, "@malin") || strings.Contains(brader, "Visa inbjudan") {
		t.Fatal("card shows the partner once joined")
	}
	_, brader = get(t, b, ts.URL+"/brader")
	if !strings.Contains(brader, "Med Alexander") || !strings.Contains(brader, "Fredag") {
		t.Fatal("partner sees the board and the creator")
	}
	for _, p := range []string{samla, ts.URL + "/brader", ts.URL + "/api/boards", fmt.Sprintf("%s/api/b/%d/state", ts.URL, id)} {
		for _, c := range []*http.Client{a, b} {
			_, body := get(t, c, p)
			for _, old := range []string{tok, tok2, tok3} {
				if strings.Contains(body, old) {
					t.Fatalf("%s: used/revoked token in response", p)
				}
			}
		}
	}
}

func TestSignupViaBoardInvite(t *testing.T) {
	for _, mode := range []string{config.SignupInvite, config.SignupOpen, config.SignupClosed} {
		t.Run(mode, func(t *testing.T) {
			ts, s := newTestAppCfg(t, withSignup(config.SignupOpen))
			a := login(t, ts, "1")
			s.Cfg.Signup = mode // switch after alex has registered
			id := createBoard(t, a, ts.URL, "Fredag")
			tok := inviteToken(t, a, ts.URL, id)
			c := client(t)
			_, inv := get(t, c, ts.URL+"/inbjudan/"+tok)
			if mode == config.SignupClosed {
				if strings.Contains(inv, "/registrera") {
					t.Fatal("no sign-up offer when closed")
				}
				if r := post(t, c, ts.URL+"/registrera", signup("nykomling", "Ny", "popcorn-1", "invite", tok)); r.StatusCode != http.StatusForbidden {
					t.Fatalf("closed: %d", r.StatusCode)
				}
				return
			}
			_, form := get(t, c, ts.URL+"/registrera?inbjudan="+tok)
			if strings.Contains(form, `name="code"`) || !strings.Contains(form, "Fredag") || !strings.Contains(form, `name="invite" value="`+tok+`"`) {
				t.Fatal("sign-up from an invite needs no code and names the board")
			}
			r := post(t, c, ts.URL+"/registrera", signup("nykomling", "Ny", "popcorn-1", "invite", tok))
			if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != fmt.Sprintf("/b/%d/samla", id) {
				t.Fatalf("sign-up via invite: %d %s", r.StatusCode, r.Header.Get("Location"))
			}
			if r, _ := get(t, c, fmt.Sprintf("%s/b/%d/samla", ts.URL, id)); r.StatusCode != 200 {
				t.Fatal("new account is the board's partner")
			}
			// The invite is used up: in invite mode it no longer opens sign-up.
			if mode == config.SignupInvite {
				if r, body := postBody(t, client(t), ts.URL+"/registrera", signup("tredje", "Tredje", "popcorn-1", "invite", tok)); r.StatusCode != 400 || !strings.Contains(body, "Inbjudan gäller inte längre") {
					t.Fatalf("used invite as sign-up ticket: %d", r.StatusCode)
				}
			}
		})
	}
}

func TestInviteRateLimited(t *testing.T) {
	ts := newTestServer(t)
	c := client(t)
	for i := 0; i < inviteLimit; i++ {
		get(t, c, ts.URL+"/inbjudan/"+strings.Repeat("x", 43))
	}
	if r, _ := get(t, c, ts.URL+"/inbjudan/"+strings.Repeat("y", 43)); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("want 429, got %d", r.StatusCode)
	}
}

func TestAdminAccounts(t *testing.T) {
	ts, s := newAdminTestApp(t, config.Config{AdminUsername: testAdminUser, AdminPassword: testAdminPass, Signup: config.SignupClosed})
	admin := client(t)
	loginAdmin(t, ts, admin)
	secretRe := regexp.MustCompile(`value="([a-z2-9]{4}-[a-z2-9]{4}-[a-z2-9]{4}-[a-z2-9]{4})" readonly`)

	// Create an account although SIGNUP=closed.
	r, body := postBody(t, admin, ts.URL+"/admin/konton", url.Values{"username": {"Malin"}, "name": {"Malin"}})
	m := secretRe.FindStringSubmatch(body)
	if r.StatusCode != 200 || m == nil || !strings.Contains(body, "Kontot malin är skapat") {
		t.Fatalf("create account: %d", r.StatusCode)
	}
	temp := m[1]
	if _, again := get(t, admin, ts.URL+"/admin"); strings.Contains(again, temp) {
		t.Fatal("the temporary password is shown once only")
	}
	if r, _ := postBody(t, admin, ts.URL+"/admin/konton", url.Values{"username": {"malin"}}); r.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate: %d", r.StatusCode)
	}
	malin := client(t)
	if r := post(t, malin, ts.URL+"/login", url.Values{"username": {"malin"}, "password": {temp}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("login with temporary password: %d", r.StatusCode)
	}
	var stored string
	s.DB.QueryRow(`SELECT password_hash FROM users WHERE username = 'malin'`).Scan(&stored)
	if strings.Contains(stored, temp) {
		t.Fatal("temporary password stored in plain text")
	}

	// Reset: new temporary password, all sessions end.
	u, _ := s.Auth.UserByUsername(t.Context(), "malin")
	r, body = postBody(t, admin, fmt.Sprintf("%s/admin/konton/%d/aterstall", ts.URL, u.ID), nil)
	m = secretRe.FindStringSubmatch(body)
	if r.StatusCode != 200 || m == nil || m[1] == temp {
		t.Fatalf("reset: %d", r.StatusCode)
	}
	if r, _ := get(t, malin, ts.URL+"/api/me"); r.StatusCode != http.StatusUnauthorized {
		t.Fatal("admin reset must end the user's sessions")
	}
	if r := post(t, client(t), ts.URL+"/login", url.Values{"username": {"malin"}, "password": {temp}}); r.StatusCode != http.StatusUnauthorized {
		t.Fatal("old password still works")
	}
	if r := post(t, client(t), ts.URL+"/login", url.Values{"username": {"malin"}, "password": {m[1]}}); r.StatusCode != http.StatusSeeOther {
		t.Fatal("new temporary password must work")
	}
	if r, _ := postBody(t, admin, ts.URL+"/admin/konton/9999/aterstall", nil); r.StatusCode != 404 {
		t.Fatal("unknown user")
	}

	// Sign-up codes: create, list, revoke.
	r, body = postBody(t, admin, ts.URL+"/admin/koder", url.Values{"note": {"Till Bo"}, "expires": {"7"}})
	code := regexp.MustCompile(`value="([A-Z2-9]{4}-[A-Z2-9]{4}-[A-Z2-9]{4})" readonly`).FindStringSubmatch(body)
	if r.StatusCode != 200 || code == nil || !strings.Contains(body, "Till Bo") || !strings.Contains(body, ">aktiv<") {
		t.Fatalf("create code: %d", r.StatusCode)
	}
	if _, again := get(t, admin, ts.URL+"/admin"); strings.Contains(again, code[1]) {
		t.Fatal("codes are shown once only")
	}
	codes, _ := s.Auth.SignupCodes(t.Context())
	if r := post(t, admin, fmt.Sprintf("%s/admin/koder/%d/aterkalla", ts.URL, codes[0].ID), nil); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("revoke: %d", r.StatusCode)
	}
	if _, page := get(t, admin, ts.URL+"/admin"); !strings.Contains(page, ">återkallad<") {
		t.Fatal("revoked code listed as such")
	}

	// Players cannot reach any of it; cross-origin admin POSTs are refused.
	if r := post(t, malin, ts.URL+"/admin/konton", url.Values{"username": {"hacker"}}); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/admin/login" {
		t.Fatalf("player creating accounts: %d", r.StatusCode)
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s/admin/konton/%d/aterstall", ts.URL, u.ID), nil)
	req.Header.Set("Origin", "https://evil.example")
	resp, err := admin.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin admin reset: %d", resp.StatusCode)
	}
}

// Two people who have never met the app: they register with codes, one makes
// a board and the other joins through the invite, and they play it through.
func TestFullCycleNewAccounts(t *testing.T) {
	ts, s := newTestAppCfg(t, withSignup(config.SignupInvite))
	code1, _ := s.Auth.CreateSignupCode(t.Context(), "", time.Time{})
	ann, bo := client(t), client(t)
	if r := post(t, ann, ts.URL+"/registrera", signup("ann", "Ann", "popcorn-ann", "code", code1)); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("ann: %d", r.StatusCode)
	}
	id := createBoard(t, ann, ts.URL, "Vår första")
	tok := inviteToken(t, ann, ts.URL, id)
	// Bo has no account: the invite lets Bo register without a code.
	if r := post(t, bo, ts.URL+"/registrera", signup("bosse", "Bo", "popcorn-bo", "invite", tok)); r.Header.Get("Location") != fmt.Sprintf("/b/%d/samla", id) {
		t.Fatalf("bo: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	api := fmt.Sprintf("%s/api/b/%d", ts.URL, id)
	// Ann may lock before Bo joined... here both build lists; 5 films shared.
	addAll(t, ann, api, ids(1001, 1025))
	addAll(t, bo, api, ids(1021, 1045))
	if code, body := doJSON(t, ann, "POST", api+"/list/lock", nil); code != 200 || !strings.Contains(body, `"phase":"collect"`) {
		t.Fatalf("ann lock: %d %s", code, body)
	}
	if code, body := doJSON(t, bo, "POST", api+"/list/lock", nil); code != 200 || !strings.Contains(body, `"phase":"reconcile"`) {
		t.Fatalf("bo lock: %d %s", code, body)
	}
	_, recon := doJSON(t, bo, "GET", api+"/recon", nil)
	if !strings.Contains(recon, `"other_name":"Ann"`) || !strings.Contains(recon, `"open_slots":[0,1,2,3,4]`) {
		t.Fatalf("recon: %s", recon)
	}
	for i, film := range []int64{1050, 1051, 1052, 1053, 1054} {
		doJSON(t, ann, "PUT", fmt.Sprintf("%s/recon/proposals/%d", api, i), map[string]any{"tmdb_id": film})
		doJSON(t, bo, "PUT", fmt.Sprintf("%s/recon/proposals/%d", api, i), map[string]any{"tmdb_id": film + 10})
	}
	doJSON(t, ann, "POST", api+"/recon/submit", nil)
	if code, body := doJSON(t, bo, "POST", api+"/recon/submit", nil); code != 200 || !strings.Contains(body, `"phase":"board"`) {
		t.Fatalf("submit: %d %s", code, body)
	}
	_, recon = doJSON(t, ann, "GET", api+"/recon", nil)
	if strings.Count(recon, `"won_by":"me"`)+strings.Count(recon, `"won_by":"them"`) != 5 {
		t.Fatalf("draws: %s", recon)
	}
	for i := 0; i < 50; i++ {
		_, rnd := doJSON(t, ann, "POST", api+"/board/random", nil)
		var tile string
		fmt.Sscanf(rnd, `{"tile_id":"%18s"}`, &tile)
		c := ann
		if i%2 == 1 {
			c = bo
		}
		if code, body := doJSON(t, c, "POST", api+"/board/tiles/"+tile+"/reveal", nil); code != 200 {
			t.Fatalf("reveal %d: %d %s", i, code, body)
		}
		if i == 0 {
			_, detail := doJSON(t, bo, "GET", api+"/board/tiles/"+tile, nil)
			if !strings.Contains(detail, `"other_name":"Ann"`) || !strings.Contains(detail, `"chosen_by":"`) {
				t.Fatalf("detail: %s", detail)
			}
		}
	}
	_, brader := get(t, bo, ts.URL+"/brader")
	if !strings.Contains(brader, "Klart") || !strings.Contains(brader, "Med Ann") {
		t.Fatal("finished board")
	}
}
