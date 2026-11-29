package movies

import (
	"context"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"filmkvall/internal/db"
	"filmkvall/internal/fakeapi"
	"filmkvall/internal/mdblist"
	"filmkvall/internal/tmdb"
)

func setup(t *testing.T) (*Service, *fakeapi.Server) {
	t.Helper()
	f := fakeapi.New(60)
	ts := httptest.NewServer(f.Handler())
	t.Cleanup(ts.Close)
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	tc := tmdb.New("k")
	tc.BaseURL, tc.ImageURL = ts.URL+"/3", ts.URL+"/t/p"
	mc := mdblist.New("k")
	mc.BaseURL = ts.URL + "/mdb"
	return New(d, tc, mc, t.TempDir()), f
}

func TestSearchCachesMetadata(t *testing.T) {
	s, f := setup(t)
	ctx := context.Background()
	res, err := s.Search(ctx, "Stockholm")
	if err != nil || len(res) == 0 {
		t.Fatalf("search: %v %d", err, len(res))
	}
	calls := f.TMDBCalls.Load()
	if _, err := s.Search(ctx, "stockholm "); err != nil {
		t.Fatal(err)
	}
	if f.TMDBCalls.Load() != calls {
		t.Fatal("repeated search should hit the cache")
	}
	m, err := Get(ctx, s.DB, res[0].TMDBID)
	if err != nil || m.Title == "" || m.Year == 0 || len(m.GenreIDs) == 0 {
		t.Fatalf("not cached: %+v %v", m, err)
	}
}

func TestFullRefreshAndTTL(t *testing.T) {
	s, f := setup(t)
	ctx := context.Background()
	m, err := s.Full(ctx, 1002)
	if err != nil {
		t.Fatal(err)
	}
	if m.Runtime == 0 || m.TrailerKey == "" || len(m.Ratings) == 0 || m.Providers.Link == "" || len(m.Genres) != 2 {
		t.Fatalf("details incomplete: %+v", m)
	}
	tc, mc := f.TMDBCalls.Load(), f.MDBListCalls.Load()
	s.Full(ctx, 1002)
	if f.TMDBCalls.Load() != tc || f.MDBListCalls.Load() != mc {
		t.Fatal("fresh data should not refetch")
	}
	s.Now = func() time.Time { return time.Now().Add(DetailsTTL + time.Hour) }
	s.Full(ctx, 1002)
	if f.TMDBCalls.Load() == tc || f.MDBListCalls.Load() == mc {
		t.Fatal("stale data should refetch")
	}
}

func TestMDBListDownIsGraceful(t *testing.T) {
	s, f := setup(t)
	f.MDBListDown.Store(true)
	m, err := s.Full(context.Background(), 1003)
	if err != nil {
		t.Fatalf("Full must not fail when MDBList is down: %v", err)
	}
	if m.Title == "" || len(m.Ratings) != 0 {
		t.Fatalf("unexpected %+v", m)
	}
	// No MDBList key at all is fine too.
	s.MDB = mdblist.New("")
	if _, err := s.Full(context.Background(), 1004); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureUnknown(t *testing.T) {
	s, _ := setup(t)
	if _, err := s.Ensure(context.Background(), 5); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestImageCache(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	p, err := s.ImagePath(ctx, "w342", "p1001.svg")
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(p); err != nil || fi.Size() == 0 {
		t.Fatal("image not cached")
	}
	for _, bad := range [][2]string{{"w342", "../x.jpg"}, {"original", "a.jpg"}, {"w342", "a.exe"}} {
		if _, err := s.ImagePath(ctx, bad[0], bad[1]); err == nil {
			t.Fatalf("accepted bad image %v", bad)
		}
	}
}

func TestIconFor(t *testing.T) {
	if IconFor([]int{99, 27}) != IconHorror || IconFor(nil) != IconGeneric || IconFor([]int{12}) != IconAction {
		t.Fatal("icon mapping")
	}
}
