package server

import (
	"context"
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
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	fake := httptest.NewServer(fakeapi.New(150).Handler())
	t.Cleanup(fake.Close)
	s, err := New(config.Config{User1Name: "Alexander", User2Name: "Malin", DataDir: t.TempDir(),
		TMDBAPIKey: "test", TMDBBaseURL: fake.URL + "/3", TMDBImageURL: fake.URL + "/t/p",
		MDBListKey: "test", MDBListBaseURL: fake.URL + "/mdb"}, d)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Auth.EnsureUsers(context.Background(), "Alexander", "Malin"); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, s
}

// login sets up the password for a slot and returns a logged-in client.
func login(t *testing.T, ts *httptest.Server, slot string) *http.Client {
	t.Helper()
	c := client(t)
	r := post(t, c, ts.URL+"/login/"+slot, url.Values{"action": {"setup"}, "password": {"popcorn-" + slot}, "confirm": {"popcorn-" + slot}})
	if r.StatusCode != http.StatusSeeOther {
		r = post(t, c, ts.URL+"/login/"+slot, url.Values{"action": {"login"}, "password": {"popcorn-" + slot}})
	}
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("login %s: %d", slot, r.StatusCode)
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
	if r, _ := get(t, c, ts.URL+"/"); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login" {
		t.Fatalf("home should redirect to login, got %d", r.StatusCode)
	}
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("api should 401, got %d", r.StatusCode)
	}
	r, body := get(t, c, ts.URL+"/login")
	if r.StatusCode != 200 || !strings.Contains(body, "Alexander") || !strings.Contains(body, "Malin") {
		t.Fatalf("picker missing users: %d", r.StatusCode)
	}
}

func TestSetupLoginResetFlow(t *testing.T) {
	ts := newTestServer(t)
	c := client(t)

	_, body := get(t, c, ts.URL+"/login/1")
	if !strings.Contains(body, `value="setup"`) {
		t.Fatal("first visit should show setup form")
	}
	if r := post(t, c, ts.URL+"/login/1", url.Values{"action": {"setup"}, "password": {"popcorn-1"}, "confirm": {"nope"}}); r.StatusCode != 400 {
		t.Fatalf("mismatch should 400, got %d", r.StatusCode)
	}
	r := post(t, c, ts.URL+"/login/1", url.Values{"action": {"setup"}, "password": {"popcorn-1"}, "confirm": {"popcorn-1"}})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("setup should redirect, got %d", r.StatusCode)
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
	if resp.StatusCode != 200 || !strings.Contains(body, `"name":"Alexander"`) {
		t.Fatalf("me: %d %s", resp.StatusCode, body)
	}

	// Logout, then the login form (not setup) is shown; setup can't be replayed.
	post(t, c, ts.URL+"/logout", nil)
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != 401 {
		t.Fatal("logout did not end session")
	}
	_, body = get(t, c, ts.URL+"/login/1")
	if !strings.Contains(body, `value="login"`) || !strings.Contains(body, "Sätt nytt lösenord") {
		t.Fatal("second visit should show login form with reset link")
	}
	if r := post(t, c, ts.URL+"/login/1", url.Values{"action": {"setup"}, "password": {"hijack-1"}, "confirm": {"hijack-1"}}); r.StatusCode != 401 {
		t.Fatalf("setup replay must be treated as login and fail, got %d", r.StatusCode)
	}
	if r := post(t, c, ts.URL+"/login/1", url.Values{"action": {"login"}, "password": {"popcorn-1"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("login failed: %d", r.StatusCode)
	}

	// Reset from another browser: no verification, old session ends.
	c2 := client(t)
	if r := post(t, c2, ts.URL+"/login/1", url.Values{"action": {"reset"}, "password": {"ny-popcorn"}, "confirm": {"ny-popcorn"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("reset failed: %d", r.StatusCode)
	}
	if r, _ := get(t, c, ts.URL+"/api/me"); r.StatusCode != 401 {
		t.Fatal("reset should end other sessions")
	}
	if r, _ := get(t, c2, ts.URL+"/api/me"); r.StatusCode != 200 {
		t.Fatal("reset should log in")
	}
}

func TestCrossOriginPostRejected(t *testing.T) {
	ts := newTestServer(t)
	req, _ := http.NewRequest("POST", ts.URL+"/login/1", strings.NewReader("action=setup&password=popcorn-1&confirm=popcorn-1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://evil.example")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("want 403, got %d", resp.StatusCode)
	}
}

func TestSettingsPage(t *testing.T) {
	ts := newTestServer(t)
	url := ts.URL + "/installningar"
	if r, _ := get(t, client(t), url); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login" {
		t.Fatalf("settings should redirect to login, got %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	c := login(t, ts, "1")
	r, body := get(t, c, url)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("settings page: %d", r.StatusCode)
	}
	for _, want := range []string{`href="/installningar" aria-label="Inställningar"`, `value="Alexander"`, "/static/installningar.js"} {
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
		{"duplicate", `{"name":" mALIn "}`, http.StatusConflict},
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
	if status != http.StatusOK || body != `{"id":1,"name":"`+name+`","slot":1}`+"\n" {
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
