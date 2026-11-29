package mdblist

import (
	"context"
	"net/http"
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

// MDBList sometimes sends "url" as a number; that must not drop all ratings.
func TestRatingsNumericURL(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ratings":[{"source":"imdb","value":7.9,"votes":700000,"url":12345},{"source":"letterboxd","value":"3.8","url":"https://letterboxd.com/film/x/"}]}`))
	}))
	defer ts.Close()
	c := New("k")
	c.BaseURL = ts.URL
	r, err := c.Ratings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(r) != 2 || r[0].URL != "" || r[1].URL != "https://letterboxd.com/film/x/" {
		t.Fatalf("unexpected ratings %+v", r)
	}
}
