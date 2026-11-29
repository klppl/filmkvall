package server

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"filmkvall/internal/config"
	"filmkvall/internal/db"
)

const (
	testAdminUser = "fixture-admin"
	testAdminPass = "fixture-admin-password"
)

func newAdminTestApp(t *testing.T, cfg config.Config) (*httptest.Server, *Server) {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if cfg.Signup == "" {
		cfg.Signup = config.SignupOpen // so login() can register players
	}
	s, err := New(cfg, d)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, s
}

func adminLoginForm(username, password string) url.Values {
	return url.Values{"username": {username}, "password": {password}}
}

func loginAdmin(t *testing.T, ts *httptest.Server, c *http.Client) *http.Cookie {
	t.Helper()
	r := post(t, c, ts.URL+"/admin/login", adminLoginForm(testAdminUser, testAdminPass))
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/admin" {
		t.Fatalf("admin login: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	for _, cookie := range r.Cookies() {
		if cookie.Name == adminCookieName {
			return cookie
		}
	}
	t.Fatal("missing admin cookie")
	return nil
}

func TestAdminDisabledWithoutBothEnvironmentVariables(t *testing.T) {
	for _, tc := range []struct{ username, password string }{
		{}, {username: testAdminUser}, {password: testAdminPass},
	} {
		t.Setenv("ADMIN_USERNAME", tc.username)
		t.Setenv("ADMIN_PASSWORD", tc.password)
		ts, _ := newAdminTestApp(t, config.Load())
		for _, endpoint := range []struct{ method, path string }{
			{"GET", "/admin"}, {"GET", "/admin/login"}, {"POST", "/admin/login"},
			{"POST", "/admin/logout"}, {"GET", "/api/admin/stats"},
		} {
			req, err := http.NewRequest(endpoint.method, ts.URL+endpoint.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Origin", "https://other.example")
			r, err := client(t).Do(req)
			if err != nil {
				t.Fatal(err)
			}
			r.Body.Close()
			if r.StatusCode != http.StatusNotFound {
				t.Errorf("disabled %s %s: %d", endpoint.method, endpoint.path, r.StatusCode)
			}
		}
	}
}

func TestAdminSessionIsolationAndLogout(t *testing.T) {
	t.Setenv("ADMIN_USERNAME", testAdminUser)
	t.Setenv("ADMIN_PASSWORD", testAdminPass)
	t.Setenv("COOKIE_SECURE", "false")
	t.Setenv("SIGNUP", "open")
	ts, s := newAdminTestApp(t, config.Load())
	a := login(t, ts, "1")
	if r, _ := get(t, a, ts.URL+"/admin"); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/admin/login" {
		t.Fatalf("player reached admin dashboard: %d", r.StatusCode)
	}
	if r, _ := get(t, a, ts.URL+"/api/admin/stats"); r.StatusCode != http.StatusNotFound {
		t.Fatalf("player reached admin API: %d", r.StatusCode)
	}

	admin := client(t)
	if r, body := get(t, admin, ts.URL+"/admin/login"); r.StatusCode != http.StatusOK ||
		!strings.Contains(body, `action="/admin/login"`) || strings.Contains(body, testAdminUser) {
		t.Fatalf("admin login form: %d %s", r.StatusCode, body)
	}
	for _, form := range []url.Values{adminLoginForm("wrong", testAdminPass), adminLoginForm(testAdminUser, "wrong")} {
		r := post(t, admin, ts.URL+"/admin/login", form)
		if r.StatusCode != http.StatusUnauthorized || len(r.Cookies()) != 0 {
			t.Fatalf("wrong credentials: %d", r.StatusCode)
		}
	}
	cookie := loginAdmin(t, ts, admin)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Secure ||
		cookie.Path != "/admin" || !cookie.Expires.After(time.Now()) {
		t.Fatalf("wrong admin cookie attributes")
	}
	var hash string
	if err := s.DB.QueryRow(`SELECT token_hash FROM admin_sessions`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if hash != fmt.Sprintf("%x", sha256.Sum256([]byte(cookie.Value))) {
		t.Fatal("stored session value is not the cookie's SHA-256 hash")
	}
	if r, body := get(t, admin, ts.URL+"/admin"); r.StatusCode != http.StatusOK ||
		!strings.Contains(body, "Inga klara bräden än.") || strings.Contains(body, testAdminUser) {
		t.Fatalf("empty admin dashboard: %d %s", r.StatusCode, body)
	}
	for _, path := range []string{"/api/me", "/api/boards", "/api/seen", "/api/b/1/board"} {
		if r, _ := get(t, admin, ts.URL+path); r.StatusCode != http.StatusUnauthorized {
			t.Errorf("admin reached player API %s: %d", path, r.StatusCode)
		}
	}
	// Even relabeling a token with the other cookie name cannot cross stores.
	playerURL, _ := url.Parse(ts.URL)
	playerCookies := a.Jar.Cookies(playerURL)
	for _, tc := range []struct {
		name, token, path string
		status            int
	}{
		{CookieName, cookie.Value, "/api/me", http.StatusUnauthorized},
		{adminCookieName, playerCookies[0].Value, "/admin", http.StatusSeeOther},
	} {
		req := httptest.NewRequest("GET", tc.path, nil)
		req.AddCookie(&http.Cookie{Name: tc.name, Value: tc.token})
		w := httptest.NewRecorder()
		ts.Config.Handler.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("relabelled cookie reached %s: %d", tc.path, w.Code)
		}
	}

	// A browser can keep both sessions and logging out of admin changes only one.
	cookie = loginAdmin(t, ts, a)
	adminURL, _ := url.Parse(ts.URL + "/admin")
	r := post(t, a, ts.URL+"/admin/logout", nil)
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/admin/login" ||
		len(a.Jar.Cookies(adminURL)) != 1 {
		t.Fatalf("admin logout: %d", r.StatusCode)
	}
	if r, _ := get(t, a, ts.URL+"/api/me"); r.StatusCode != http.StatusOK {
		t.Fatalf("admin logout ended player session: %d", r.StatusCode)
	}
	a.Jar.SetCookies(adminURL, []*http.Cookie{cookie})
	if r, _ := get(t, a, ts.URL+"/admin"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("logged-out token still authorized: %d", r.StatusCode)
	}
}

func TestAdminOriginAndExpiry(t *testing.T) {
	ts, s := newAdminTestApp(t, config.Config{
		AdminUsername: testAdminUser, AdminPassword: testAdminPass, CookieSecure: true,
	})
	h := ts.Config.Handler
	form := adminLoginForm(testAdminUser, testAdminPass).Encode()
	request := func(path, origin string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://filmkvall.example"+path, strings.NewReader(form))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	for _, origin := range []string{"https://other.example", "http://filmkvall.example", "null"} {
		if w := request("/admin/login", origin, nil); w.Code != http.StatusForbidden {
			t.Errorf("login from %s: %d", origin, w.Code)
		}
	}
	w := request("/admin/login", "https://filmkvall.example", nil)
	cookies := w.Result().Cookies()
	if w.Code != http.StatusSeeOther || len(cookies) != 1 || !cookies[0].Secure {
		t.Fatalf("same-origin login with COOKIE_SECURE: %d", w.Code)
	}
	cookie := cookies[0]
	if w := request("/admin/logout", "https://other.example", cookie); w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin logout: %d", w.Code)
	}
	if valid, err := s.Auth.AdminSessionValid(t.Context(), cookie.Value); err != nil || !valid {
		t.Fatalf("cross-origin logout changed session: %t %v", valid, err)
	}
	if _, err := s.DB.Exec(`UPDATE admin_sessions SET expires_at = datetime('now', '-1 second')`); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/admin", nil)
	req.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/admin/login" {
		t.Fatalf("expired session reached admin: %d", w.Code)
	}
}

func TestAdminLoginLimitsFailuresPerIP(t *testing.T) {
	a := newAdminLogin(testAdminUser, testAdminPass)
	now := time.Now()
	for i := range adminLoginLimit {
		if status := a.check(testAdminUser, "wrong", fmt.Sprintf("127.0.0.1:%d", 1000+i), now); status != http.StatusUnauthorized {
			t.Fatalf("failure %d: %d", i, status)
		}
	}
	if status := a.check(testAdminUser, testAdminPass, "127.0.0.1:2000", now); status != http.StatusTooManyRequests {
		t.Fatalf("limited address: %d", status)
	}
	if status := a.check(testAdminUser, testAdminPass, "127.0.0.2:2000", now); status != http.StatusOK {
		t.Fatalf("second address: %d", status)
	}
	if status := a.check(testAdminUser, testAdminPass, "127.0.0.1:2000", now.Add(adminLoginWindow)); status != http.StatusOK {
		t.Fatalf("first address after cooldown: %d", status)
	}
}
