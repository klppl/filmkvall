package tmdb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"filmkvall/internal/fakeapi"
)

func TestAuthModes(t *testing.T) {
	var gotAuth, gotKey string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotKey = r.Header.Get("Authorization"), r.URL.Query().Get("api_key")
		w.Write([]byte(`{"results":[]}`))
	}))
	defer ts.Close()

	c := New("abc123v3key")
	c.BaseURL = ts.URL
	c.SearchMovies(context.Background(), "x")
	if gotKey != "abc123v3key" || gotAuth != "" {
		t.Fatalf("v3 key should be a query param: auth=%q key=%q", gotAuth, gotKey)
	}
	jwt := "eyJhbGciOiJIUzI1NiJ9." + strings.Repeat("a", 60) + ".sig"
	c.Key = jwt
	c.SearchMovies(context.Background(), "x")
	if gotAuth != "Bearer "+jwt || gotKey != "" {
		t.Fatalf("v4 token should be a bearer header: auth=%q key=%q", gotAuth, gotKey)
	}
}

func TestNoKey(t *testing.T) {
	if _, err := New("").SearchMovies(context.Background(), "x"); err != ErrNoKey {
		t.Fatalf("want ErrNoKey, got %v", err)
	}
}

func TestDetailsFallbackAndTrailer(t *testing.T) {
	f := fakeapi.New(20)
	ts := httptest.NewServer(f.Handler())
	defer ts.Close()
	c := New("k")
	c.BaseURL = ts.URL + "/3"

	// Catalog index 4 (id 1005) has no Swedish overview.
	d, err := c.MovieDetails(context.Background(), 1005)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(d.Overview, "An invented film") {
		t.Fatalf("expected English fallback overview, got %q", d.Overview)
	}
	if d.Trailer() != "dQw4w9WgXcQ" {
		t.Fatalf("trailer: %q", d.Trailer())
	}
	if _, ok := d.WatchProviders.Results["SE"]; !ok {
		t.Fatal("expected SE providers")
	}
	d, _ = c.MovieDetails(context.Background(), 1001)
	if !strings.HasPrefix(d.Overview, "En fiktiv") {
		t.Fatalf("expected Swedish overview, got %q", d.Overview)
	}
	if _, err := c.MovieDetails(context.Background(), 99); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
