package mdblist

import (
	"context"
	"net/http/httptest"
	"testing"

	"filmkvall/internal/fakeapi"
)

func TestRatingsParse(t *testing.T) {
	f := fakeapi.New(5)
	ts := httptest.NewServer(f.Handler())
	defer ts.Close()
	c := New("k")
	c.BaseURL = ts.URL + "/mdb"
	r, err := c.Ratings(context.Background(), 1001)
	if err != nil {
		t.Fatal(err)
	}
	// imdb, metacritic, letterboxd (string value); tomatoes is null -> skipped.
	if len(r) != 3 || r[0].Label != "IMDb" || r[1].Source != "metacritic" || r[2].Value != 3.6 {
		t.Fatalf("unexpected ratings %+v", r)
	}
	f.MDBListDown.Store(true)
	if _, err := c.Ratings(context.Background(), 1001); err == nil {
		t.Fatal("expected error when down")
	}
	if _, err := New("").Ratings(context.Background(), 1); err != ErrNoKey {
		t.Fatal("expected ErrNoKey")
	}
}
