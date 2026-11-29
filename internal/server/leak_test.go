package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"filmkvall/internal/movies"
)

func doJSON(t *testing.T, c *http.Client, method, url string, body any) (int, string) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func ids(from, to int64) []int64 {
	var out []int64
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	return out
}

// leakChecker fails if a response mentions any of the given films by id,
// title or poster file.
type leakChecker struct {
	t      *testing.T
	needle map[int64][]string
}

func newLeakChecker(t *testing.T, s *Server, films []int64) *leakChecker {
	lc := &leakChecker{t: t, needle: map[int64][]string{}}
	for _, id := range films {
		m, err := movies.Get(t.Context(), s.DB, id)
		if err != nil {
			t.Fatalf("movie %d not cached: %v", id, err)
		}
		lc.needle[id] = []string{fmt.Sprintf(`"tmdb_id":%d`, id), `"` + m.Title + `"`, fmt.Sprintf("p%d.svg", id)}
	}
	return lc
}

func (lc *leakChecker) check(where, body string) {
	lc.t.Helper()
	for id, ns := range lc.needle {
		for _, n := range ns {
			if strings.Contains(body, n) {
				lc.t.Fatalf("LEAK in %s: film %d (%s) visible", where, id, n)
			}
		}
	}
}

func (lc *leakChecker) sweep(c *http.Client, base string, extra ...string) {
	lc.t.Helper()
	paths := append([]string{"/api/state", "/api/list", "/api/recon", "/api/board", "/api/pool", "/api/tonight",
		"/api/history", "/api/seen", "/api/me", "/samla", "/avstamning", "/bradet", "/bubblare", "/sedda", "/installningar"}, extra...)
	for _, p := range paths {
		_, body := doJSON(lc.t, c, "GET", base+p, nil)
		lc.check(p, body)
	}
}

func addAll(t *testing.T, c *http.Client, base string, films []int64) {
	t.Helper()
	for _, id := range films {
		if code, body := doJSON(t, c, "POST", base+"/api/list", map[string]int64{"tmdb_id": id}); code != 200 {
			t.Fatalf("add %d: %d %s", id, code, body)
		}
	}
}

func TestAPINeverLeaksOtherListOrHiddenTiles(t *testing.T) {
	ts, srv := newTestApp(t)
	base := ts.URL
	a := login(t, ts, "1")
	b := login(t, ts, "2")

	// A: main 1001-1025, candidates 1090-1091.
	// B: main 1021-1045 (shared 1021-1025), candidates 1092-1093.
	addAll(t, a, base, append(ids(1001, 1025), 1090, 1091))
	addAll(t, b, base, append(ids(1021, 1045), 1092, 1093))
	bPrivate := append(ids(1026, 1045), 1092, 1093)
	aPrivate := append(ids(1001, 1020), 1090, 1091)
	leakB := newLeakChecker(t, srv, bPrivate)
	leakA := newLeakChecker(t, srv, aPrivate)

	// Phase 1: nothing about the other's list, not even a count or lock state.
	leakB.sweep(a, base)
	leakA.sweep(b, base)
	_, stateBefore := doJSON(t, a, "GET", base+"/api/state", nil)
	if code, _ := doJSON(t, b, "POST", base+"/api/list/lock", nil); code != 200 {
		t.Fatal("B lock failed")
	}
	_, stateAfter := doJSON(t, a, "GET", base+"/api/state", nil)
	if stateBefore != stateAfter {
		t.Fatalf("A can tell that B locked:\n%s\n%s", stateBefore, stateAfter)
	}
	// Shared films aren't revealed as shared before both lock either.
	_, reconBody := doJSON(t, a, "GET", base+"/api/recon", nil)
	_ = reconBody // recon is not available before both have locked
	if strings.Contains(reconBody, "1021") {
		t.Fatal("shared films must not be shown before both have locked")
	}
	leakB.sweep(a, base)

	// Phase 2: A locks -> reconciliation. Shared films may show; B's other films not.
	if code, _ := doJSON(t, a, "POST", base+"/api/list/lock", nil); code != 200 {
		t.Fatal("A lock failed")
	}
	_, recon := doJSON(t, a, "GET", base+"/api/recon", nil)
	if !strings.Contains(recon, `"tmdb_id":1021`) {
		t.Fatal("shared films should be shown")
	}
	leakB.sweep(a, base)

	// B proposes a candidate; it stays hidden from A until both submit.
	if code, body := doJSON(t, b, "PUT", base+"/api/recon/proposals/0", map[string]int64{"tmdb_id": 1092}); code != 200 {
		t.Fatalf("propose: %d %s", code, body)
	}
	leakB.sweep(a, base)
	// "Already in the pot" does not say whose it was.
	code, body := doJSON(t, a, "PUT", base+"/api/recon/proposals/0", map[string]int64{"tmdb_id": 1030})
	if code != http.StatusConflict || !strings.Contains(body, "Den finns redan i potten") || strings.Contains(body, "Malin") {
		t.Fatalf("in-pot rejection: %d %s", code, body)
	}
	for i, id := range []int64{1093, 1100, 1101, 1102} {
		doJSON(t, b, "PUT", fmt.Sprintf("%s/api/recon/proposals/%d", base, i+1), map[string]int64{"tmdb_id": id})
	}
	for i, id := range []int64{1090, 1091, 1110, 1111, 1112} {
		doJSON(t, a, "PUT", fmt.Sprintf("%s/api/recon/proposals/%d", base, i), map[string]int64{"tmdb_id": id})
	}
	if code, body := doJSON(t, b, "POST", base+"/api/recon/submit", nil); code != 200 {
		t.Fatalf("B submit: %d %s", code, body)
	}
	leakB.sweep(a, base)
	if code, body := doJSON(t, a, "POST", base+"/api/recon/submit", nil); code != 200 {
		t.Fatalf("A submit: %d %s", code, body)
	}

	// Phase 3: board. No hidden tile's film appears anywhere.
	var board struct {
		Tiles []map[string]any `json:"tiles"`
	}
	_, raw := doJSON(t, a, "GET", base+"/api/board", nil)
	json.Unmarshal([]byte(raw), &board)
	if len(board.Tiles) != 50 {
		t.Fatalf("tiles: %d", len(board.Tiles))
	}
	for _, tile := range board.Tiles {
		for k := range tile {
			if k != "id" && k != "n" && k != "icon" && k != "revealed" {
				t.Fatalf("hidden tile has extra field %q: %v", k, tile)
			}
		}
	}
	if strings.Contains(raw, "tmdb_id") || strings.Contains(raw, "title") || strings.Contains(raw, "poster") {
		t.Fatal("board payload must not contain film data for hidden tiles")
	}
	// The other person's non-shared main films are on the board, hidden: they
	// must not appear anywhere for either user (own list aside).
	hiddenB := newLeakChecker(t, srv, ids(1026, 1045))
	hiddenA := newLeakChecker(t, srv, ids(1001, 1020))
	firstTile := board.Tiles[0]["id"].(string)
	secondTile := board.Tiles[1]["id"].(string)
	hiddenB.sweep(a, base, "/api/board/tiles/"+firstTile)
	hiddenA.sweep(b, base, "/api/board/tiles/"+firstTile)
	_, html := doJSON(t, a, "GET", base+"/bradet", nil)
	if strings.Contains(html, "tmdb") || strings.Contains(html, "/img/") {
		t.Fatal("board HTML must not contain film data")
	}

	// Fetching a hidden tile's film is refused.
	if code, body := doJSON(t, a, "GET", base+"/api/board/tiles/"+secondTile, nil); code != http.StatusForbidden {
		t.Fatalf("hidden tile detail: %d %s", code, body)
	}
	if code, _ := doJSON(t, a, "POST", base+"/api/board/tiles/"+secondTile+"/swap", nil); code != http.StatusConflict {
		t.Fatal("swap of hidden tile must fail")
	}

	// After reveal, only that film becomes visible.
	code, body = doJSON(t, a, "POST", base+"/api/board/tiles/"+firstTile+"/reveal", nil)
	if code != 200 {
		t.Fatalf("reveal: %d %s", code, body)
	}
	var rev struct {
		Film movieCard `json:"film"`
	}
	json.Unmarshal([]byte(body), &rev)
	if code, _ := doJSON(t, a, "GET", base+"/api/board/tiles/"+firstTile, nil); code != 200 {
		t.Fatal("revealed tile detail should work")
	}
	delete(hiddenB.needle, rev.Film.TMDBID)
	delete(hiddenA.needle, rev.Film.TMDBID)
	hiddenB.sweep(a, base)
	hiddenA.sweep(b, base)

	// Swap the revealed film away: it is hidden again and must disappear from
	// the board payload (it may appear in the swap history, which is by design).
	code, body = doJSON(t, a, "POST", base+"/api/board/tiles/"+firstTile+"/swap", map[string]any{})
	if code != 200 {
		t.Fatalf("swap: %d %s", code, body)
	}
	_, raw = doJSON(t, b, "GET", base+"/api/board", nil)
	again := newLeakChecker(t, srv, []int64{rev.Film.TMDBID})
	again.check("/api/board after swap", raw)
	hiddenA.check("/api/board after swap", raw)
	hiddenB.check("/api/board after swap", raw)
	if strings.Contains(raw, firstTile) {
		t.Fatal("old tile id still on the board after swap")
	}
	code, body = doJSON(t, a, "PUT", base+"/api/me/name", map[string]string{"name": "Alex"})
	if code != http.StatusOK {
		t.Fatalf("rename: %d %s", code, body)
	}
	hiddenB.check("PUT /api/me/name", body)
	again.check("PUT /api/me/name", body)
}

var _ = httptest.NewServer
