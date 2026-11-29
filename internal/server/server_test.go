package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"filmkvall/internal/config"
	"filmkvall/internal/db"
	"filmkvall/internal/fakeapi"
)

func newTestServer(t *testing.T) *httptest.Server {
	ts, _ := newTestApp(t)
	return ts
}

func newTestApp(t *testing.T) (*httptest.Server, *Server) {
	return newTestAppCfg(t, nil)
}

// newTestAppCfg starts a test server with SIGNUP=open (so login can register
// accounts) unless edit changes the config.
func newTestAppCfg(t *testing.T, edit func(*config.Config)) (*httptest.Server, *Server) {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	fake := httptest.NewServer(fakeapi.New(150).Handler())
	t.Cleanup(fake.Close)
	cfg := config.Config{Signup: config.SignupOpen, DataDir: t.TempDir(),
		TMDBAPIKey: "test", TMDBBaseURL: fake.URL + "/3", TMDBImageURL: fake.URL + "/t/p",
		MDBListKey: "test", MDBListBaseURL: fake.URL + "/mdb"}
	if edit != nil {
		edit(&cfg)
	}
	s, err := New(cfg, d)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, s
}

// testUser maps the old slot shorthands to accounts: "1" is alex
// (Alexander), "2" is malin (Malin); anything else is used as is.
func testUser(who string) (username, name string) {
	switch who {
	case "1":
		return "alex", "Alexander"
	case "2":
		return "malin", "Malin"
	}
	return who, strings.ToUpper(who[:1]) + who[1:]
}

// login logs an account in, registering it first (SIGNUP=open) if needed,
// and returns the logged-in client.
func login(t *testing.T, ts *httptest.Server, who string) *http.Client {
	t.Helper()
	username, name := testUser(who)
	pw := "popcorn-" + username
	c := client(t)
	r := post(t, c, ts.URL+"/login", url.Values{"username": {username}, "password": {pw}})
	if r.StatusCode != http.StatusSeeOther {
		r = post(t, c, ts.URL+"/registrera", url.Values{"username": {username}, "name": {name}, "password": {pw}, "confirm": {pw}})
	}
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("login %s: %d", who, r.StatusCode)
	}
	return c
}

func TestSearchAndImages(t *testing.T) {
	ts := newTestServer(t)
	c := login(t, ts, "1")
	r, body := get(t, c, ts.URL+"/api/search?q=stockholm")
	if r.StatusCode != 200 || !strings.Contains(body, `"poster":"/img/w342/p`) {
		t.Fatalf("search: %d %s", r.StatusCode, body)
	}
	if r, _ := get(t, c, ts.URL+"/img/w342/p1001.svg"); r.StatusCode != 200 {
		t.Fatalf("image proxy: %d", r.StatusCode)
	}
	if r, _ := get(t, client(t), ts.URL+"/img/w342/p1001.svg"); r.StatusCode == 200 {
		t.Fatal("image proxy must require login")
	}
}

func client(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func post(t *testing.T, c *http.Client, u string, v url.Values) *http.Response {
	t.Helper()
	resp, err := c.PostForm(u, v)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func get(t *testing.T, c *http.Client, u string) (*http.Response, string) {
	t.Helper()
	resp, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(b)
}

func TestUnauthenticated(t *testing.T) {
	ts := newTestServer(t)
	c := client(t)
	// Visitors get the public landing page; it links to login and sign-up.
	if r, body := get(t, c, ts.URL+"/"); r.StatusCode != http.StatusOK || !strings.Contains(body, `href="/login"`) || !strings.Contains(body, "Skrapa fram kvällens film") {
		t.Fatalf("home should show the landing page, got %d", r.StatusCode)
	}
	// Only allowlisted posters are served without login.
	if r, _ := get(t, c, ts.URL+"/landing/img/notallowed.jpg"); r.StatusCode != http.StatusNotFound {
		t.Fatalf("unlisted landing poster: %d", r.StatusCode)
	}
	if r, _ := get(t, c, ts.URL+"/brader"); r.Header.Get("Location") != "/login?next=%2Fbrader" {
		t.Fatalf("pages redirect to login and back: %s", r.Header.Get("Location"))
	}
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("api should 401, got %d", r.StatusCode)
	}
	login(t, ts, "1")
	r, body := get(t, c, ts.URL+"/login")
	if r.StatusCode != 200 || !strings.Contains(body, `name="username"`) || !strings.Contains(body, `href="/registrera"`) {
		t.Fatalf("login form: %d", r.StatusCode)
	}
	if strings.Contains(body, "Alexander") || strings.Contains(body, "alex") {
		t.Fatal("the login page must not list users")
	}
}

func TestLoginLogoutAndRemovedSelfReset(t *testing.T) {
	ts := newTestServer(t)
	login(t, ts, "1") // registers alex
	c := client(t)
	if r := post(t, c, ts.URL+"/login", url.Values{"username": {"alex"}, "password": {"fel-lösen"}}); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d", r.StatusCode)
	}
	if r := post(t, c, ts.URL+"/login", url.Values{"username": {"okand"}, "password": {"popcorn-alex"}}); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unknown user: %d", r.StatusCode)
	}
	r := post(t, c, ts.URL+"/login", url.Values{"username": {"Alex"}, "password": {"popcorn-alex"}, "next": {"/brader"}})
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/brader" {
		t.Fatalf("login: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	var sc *http.Cookie
	for _, ck := range r.Cookies() {
		if ck.Name == CookieName {
			sc = ck
		}
	}
	if sc == nil || !sc.HttpOnly || sc.SameSite != http.SameSiteLaxMode {
		t.Fatalf("bad session cookie: %+v", sc)
	}
	resp, body := get(t, c, ts.URL+"/api/me")
	if resp.StatusCode != 200 || !strings.Contains(body, `"name":"Alexander"`) || !strings.Contains(body, `"username":"alex"`) {
		t.Fatalf("me: %d %s", resp.StatusCode, body)
	}
	// next never leaves the site.
	for _, bad := range []string{"https://evil.example/", "//evil.example/", "/\\evil.example"} {
		r := post(t, client(t), ts.URL+"/login", url.Values{"username": {"alex"}, "password": {"popcorn-alex"}, "next": {bad}})
		if r.Header.Get("Location") != "/" {
			t.Fatalf("next %q -> %s", bad, r.Header.Get("Location"))
		}
	}

	post(t, c, ts.URL+"/logout", nil)
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != 401 {
		t.Fatal("logout did not end session")
	}
	// The old picker and the no-verification reset are gone.
	for _, p := range []string{"/login/1", "/login/1?reset=1"} {
		if r, _ := get(t, c, ts.URL+p); r.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s: %d", p, r.StatusCode)
		}
	}
	if r := post(t, c, ts.URL+"/login/1", url.Values{"action": {"reset"}, "password": {"ny-popcorn"}, "confirm": {"ny-popcorn"}}); r.StatusCode != http.StatusNotFound {
		t.Fatalf("self reset must be gone: %d", r.StatusCode)
	}
	if r := post(t, c, ts.URL+"/login", url.Values{"username": {"alex"}, "password": {"ny-popcorn"}}); r.StatusCode != http.StatusUnauthorized {
		t.Fatal("password changed without verification")
	}
}

func TestLoginRateLimited(t *testing.T) {
	ts := newTestServer(t)
	login(t, ts, "1")
	c := client(t)
	for i := 0; i < loginLimit; i++ {
		post(t, c, ts.URL+"/login", url.Values{"username": {"alex"}, "password": {"fel"}})
	}
	if r := post(t, c, ts.URL+"/login", url.Values{"username": {"alex"}, "password": {"popcorn-alex"}}); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("want 429 after %d failures, got %d", loginLimit, r.StatusCode)
	}
}

func TestChangePassword(t *testing.T) {
	ts := newTestServer(t)
	a := login(t, ts, "1")
	other := login(t, ts, "1")
	form := func(cur, pw, confirm string) url.Values {
		return url.Values{"current": {cur}, "password": {pw}, "confirm": {confirm}}
	}
	if r := post(t, a, ts.URL+"/installningar/losenord", form("fel", "nytt-lösen-1", "nytt-lösen-1")); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("wrong current: %d", r.StatusCode)
	}
	if r := post(t, a, ts.URL+"/installningar/losenord", form("popcorn-alex", "nytt-lösen-1", "annat")); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("mismatch: %d", r.StatusCode)
	}
	if r := post(t, a, ts.URL+"/installningar/losenord", form("popcorn-alex", "nytt-lösen-1", "nytt-lösen-1")); r.StatusCode != http.StatusOK {
		t.Fatalf("change: %d", r.StatusCode)
	}
	if r, _ := get(t, a, ts.URL+"/api/me"); r.StatusCode != 200 {
		t.Fatal("this session stays")
	}
	if r, _ := get(t, other, ts.URL+"/api/me"); r.StatusCode != 401 {
		t.Fatal("other sessions end")
	}
	if r := post(t, client(t), ts.URL+"/login", url.Values{"username": {"alex"}, "password": {"nytt-lösen-1"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatal("new password works")
	}
}

func TestCrossOriginPostRejected(t *testing.T) {
	ts := newTestServer(t)
	for _, p := range []string{"/login", "/registrera", "/inbjudan/x", "/logout"} {
		req, _ := http.NewRequest("POST", ts.URL+p, strings.NewReader("username=alex&password=popcorn-1"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "https://evil.example")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s: want 403, got %d", p, resp.StatusCode)
		}
	}
}

func TestSettingsPage(t *testing.T) {
	ts := newTestServer(t)
	url := ts.URL + "/installningar"
	if r, _ := get(t, client(t), url); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login?next=%2Finstallningar" {
		t.Fatalf("settings should redirect to login, got %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	c := login(t, ts, "1")
	r, body := get(t, c, url)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("settings page: %d", r.StatusCode)
	}
	for _, want := range []string{`href="/installningar" aria-label="Inställningar"`, `value="Alexander"`, "/static/installningar.js",
		"<strong>alex</strong>", `action="/installningar/losenord"`, `name="current"`} {
		if !strings.Contains(body, want) {
			t.Errorf("settings page missing %q", want)
		}
	}
}

func TestUpdateDisplayName(t *testing.T) {
	ts := newTestServer(t)
	c := login(t, ts, "1")
	endpoint := ts.URL + "/api/me/name"
	put := func(t *testing.T, client *http.Client, origin, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPut, endpoint, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(data)
	}

	for _, tc := range []struct {
		label, body string
		status      int
	}{
		{"malformed JSON", `{"name":`, http.StatusBadRequest},
		{"blank", `{"name":"  "}`, http.StatusBadRequest},
		{"too long", `{"name":"` + strings.Repeat("🍿", 31) + `"}`, http.StatusBadRequest},
		{"control character", `{"name":"Al\u0085ex"}`, http.StatusBadRequest},
		{"leading control character", `{"name":"\tAlex"}`, http.StatusBadRequest},
	} {
		t.Run(tc.label, func(t *testing.T) {
			status, body := put(t, c, ts.URL, tc.body)
			var response struct{ Error string }
			if status != tc.status || json.Unmarshal([]byte(body), &response) != nil || response.Error == "" {
				t.Fatalf("want %d and a JSON error, got %d %s", tc.status, status, body)
			}
		})
	}
	const valid = `{"name":"Alex"}`
	if status, body := put(t, client(t), ts.URL, valid); status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated rename: %d %s", status, body)
	}
	status, body := put(t, c, "https://evil.example", valid)
	var originError struct{ Error string }
	if status != http.StatusForbidden || json.Unmarshal([]byte(body), &originError) != nil || originError.Error == "" {
		t.Fatalf("cross-origin rename: %d %s", status, body)
	}
	if _, body := get(t, c, ts.URL+"/api/me"); !strings.Contains(body, `"name":"Alexander"`) {
		t.Fatalf("rejected requests changed the name: %s", body)
	}

	name := strings.Repeat("🍿", 30)
	status, body = put(t, c, ts.URL, `{"name":" `+name+` "}`)
	if status != http.StatusOK || body != `{"id":1,"name":"`+name+`","username":"alex"}`+"\n" {
		t.Fatalf("rename response: %d %s", status, body)
	}
	if r, me := get(t, c, ts.URL+"/api/me"); r.StatusCode != http.StatusOK || me != body {
		t.Fatalf("rename response differs from GET /api/me: %d %s", r.StatusCode, me)
	}
}

// /om carries the TMDB/JustWatch attribution and license notices, so it must
// be reachable without logging in and must link the full license texts.
func TestAboutPagePublic(t *testing.T) {
	ts := newTestServer(t)
	c := client(t)
	r, body := get(t, c, ts.URL+"/om")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("/om: %d", r.StatusCode)
	}
	for _, want := range []string{"inte godkänd eller certifierad av TMDB", "JustWatch", "MDBList",
		"/static/fonts/OFL.txt", "/static/licenses.txt"} {
		if !strings.Contains(body, want) {
			t.Fatalf("/om missing %q", want)
		}
	}
	for _, p := range []string{"/static/licenses.txt", "/static/fonts/OFL.txt"} {
		if r, b := get(t, c, ts.URL+p); r.StatusCode != http.StatusOK || !strings.Contains(b, "icense") {
			t.Fatalf("%s: %d", p, r.StatusCode)
		}
	}
	if _, b := get(t, c, ts.URL+"/login"); !strings.Contains(b, `href="/om"`) {
		t.Fatal("login page should link to /om")
	}
}
