package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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

// globalPaths are every GET endpoint and page that is not tied to a board.
// /api/search is left out: it returns TMDB's public catalogue, not anyone's data.
var globalPaths = []string{"/", "/brader", "/sedda", "/samla", "/avstamning", "/bradet", "/bubblare",
	"/installningar", "/api/me", "/api/seen", "/api/history", "/api/boards"}

// boardPaths are every GET endpoint and page of one board.
func boardPaths(id int64) []string {
	b := fmt.Sprintf("/b/%d", id)
	out := []string{b, b + "/"}
	for _, p := range []string{"samla", "avstamning", "bradet", "bubblare"} {
		out = append(out, b+"/"+p)
	}
	for _, p := range []string{"state", "list", "recon", "board", "pool", "tonight", "history"} {
		out = append(out, "/api"+b+"/"+p)
	}
	return out
}

// sweep GETs every global path and every path of each board, plus extra.
func (lc *leakChecker) sweep(c *http.Client, base string, boards []int64, extra ...string) {
	lc.t.Helper()
	paths := append([]string{}, globalPaths...)
	for _, id := range boards {
		paths = append(paths, boardPaths(id)...)
	}
	for _, p := range append(paths, extra...) {
		_, body := doJSON(lc.t, c, "GET", base+p, nil)
		lc.check(p, body)
	}
}

func merge(lcs ...*leakChecker) *leakChecker {
	out := &leakChecker{t: lcs[0].t, needle: map[int64][]string{}}
	for _, lc := range lcs {
		for k, v := range lc.needle {
			out.needle[k] = v
		}
	}
	return out
}

func addAll(t *testing.T, c *http.Client, api string, films []int64) {
	t.Helper()
	for _, id := range films {
		if code, body := doJSON(t, c, "POST", api+"/list", map[string]int64{"tmdb_id": id}); code != 200 {
			t.Fatalf("add %d: %d %s", id, code, body)
		}
	}
}

// createBoard creates a board through the /brader form and returns its id.
func createBoard(t *testing.T, c *http.Client, base, name string) int64 {
	t.Helper()
	r := post(t, c, base+"/brader", url.Values{"name": {name}})
	var id int64
	if _, err := fmt.Sscanf(r.Header.Get("Location"), "/b/%d/samla", &id); r.StatusCode != http.StatusSeeOther || err != nil {
		t.Fatalf("create board: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	return id
}

func TestAPINeverLeaksOtherListOrHiddenTiles(t *testing.T) {
	ts, srv := newTestApp(t)
	base := ts.URL
	a := login(t, ts, "1")
	b := login(t, ts, "2")

	// Two boards: board 1 runs the whole cycle, board 2 trails one phase
	// behind so every sweep sees boards in different phases.
	id1 := createBoard(t, a, base, "Vårt bräde")
	id2 := createBoard(t, b, base, "Med vänner")
	boards := []int64{id1, id2}
	b1 := fmt.Sprintf("%s/api/b/%d", base, id1)
	b2 := fmt.Sprintf("%s/api/b/%d", base, id2)

	// Board 1. A: main 1001-1025, candidates 1090-1091.
	// B: main 1021-1045 (shared 1021-1025), candidates 1092-1093.
	addAll(t, a, b1, append(ids(1001, 1025), 1090, 1091))
	addAll(t, b, b1, append(ids(1021, 1045), 1092, 1093))
	// Board 2. A: main 1046-1070, candidate 1120.
	// B: main 1066-1089 + 1114 (shared 1066-1070), candidate 1121.
	addAll(t, a, b2, append(ids(1046, 1070), 1120))
	addAll(t, b, b2, append(append(ids(1066, 1089), 1114), 1121))

	bPrivate1 := newLeakChecker(t, srv, append(ids(1026, 1045), 1092, 1093))
	aPrivate1 := newLeakChecker(t, srv, append(ids(1001, 1020), 1090, 1091))
	bPrivate2 := newLeakChecker(t, srv, append(append(ids(1071, 1089), 1114), 1121))
	aPrivate2 := newLeakChecker(t, srv, append(ids(1046, 1065), 1120))
	leakB := merge(bPrivate1, bPrivate2)
	leakA := merge(aPrivate1, aPrivate2)

	// Phase 1 on both: nothing about the other's lists, not even a count or
	// lock state, on either board.
	leakB.sweep(a, base, boards)
	leakA.sweep(b, base, boards)
	_, stateBefore := doJSON(t, a, "GET", b1+"/state", nil)
	_, boardsBefore := doJSON(t, a, "GET", base+"/api/boards", nil)
	_, pageBefore := doJSON(t, a, "GET", base+"/brader", nil)
	if code, _ := doJSON(t, b, "POST", b1+"/list/lock", nil); code != 200 {
		t.Fatal("B lock failed")
	}
	_, stateAfter := doJSON(t, a, "GET", b1+"/state", nil)
	_, boardsAfter := doJSON(t, a, "GET", base+"/api/boards", nil)
	_, pageAfter := doJSON(t, a, "GET", base+"/brader", nil)
	if stateBefore != stateAfter || boardsBefore != boardsAfter || pageBefore != pageAfter {
		t.Fatalf("A can tell that B locked:\n%s\n%s\n%s\n%s", stateBefore, stateAfter, boardsBefore, boardsAfter)
	}
	// Shared films aren't revealed as shared before both lock either.
	_, reconBody := doJSON(t, a, "GET", b1+"/recon", nil)
	if strings.Contains(reconBody, "1021") {
		t.Fatal("shared films must not be shown before both have locked")
	}
	leakB.sweep(a, base, boards)

	// Phase 2 on board 1, board 2 still collecting. Shared films may show;
	// B's other films not.
	if code, _ := doJSON(t, a, "POST", b1+"/list/lock", nil); code != 200 {
		t.Fatal("A lock failed")
	}
	_, recon := doJSON(t, a, "GET", b1+"/recon", nil)
	if !strings.Contains(recon, `"tmdb_id":1021`) {
		t.Fatal("shared films should be shown")
	}
	if _, recon2 := doJSON(t, a, "GET", b2+"/recon", nil); strings.Contains(recon2, "1066") {
		t.Fatal("board 2 has not reconciled; its shared films must stay hidden")
	}
	leakB.sweep(a, base, boards)
	leakA.sweep(b, base, boards)

	// B proposes a candidate; it stays hidden from A until both submit.
	if code, body := doJSON(t, b, "PUT", b1+"/recon/proposals/0", map[string]int64{"tmdb_id": 1092}); code != 200 {
		t.Fatalf("propose: %d %s", code, body)
	}
	leakB.sweep(a, base, boards)
	// "Already in the pot" does not say whose it was.
	code, body := doJSON(t, a, "PUT", b1+"/recon/proposals/0", map[string]int64{"tmdb_id": 1030})
	if code != http.StatusConflict || !strings.Contains(body, "Den finns redan i potten") || strings.Contains(body, "Malin") {
		t.Fatalf("in-pot rejection: %d %s", code, body)
	}
	// Board 2 is still collecting: no proposals there.
	if code, _ := doJSON(t, a, "PUT", b2+"/recon/proposals/0", map[string]int64{"tmdb_id": 1030}); code != http.StatusConflict {
		t.Fatalf("propose on a collecting board: %d", code)
	}
	for i, id := range []int64{1093, 1100, 1101, 1102} {
		doJSON(t, b, "PUT", fmt.Sprintf("%s/recon/proposals/%d", b1, i+1), map[string]int64{"tmdb_id": id})
	}
	for i, id := range []int64{1090, 1091, 1110, 1111, 1112} {
		doJSON(t, a, "PUT", fmt.Sprintf("%s/recon/proposals/%d", b1, i), map[string]int64{"tmdb_id": id})
	}
	if code, body := doJSON(t, b, "POST", b1+"/recon/submit", nil); code != 200 {
		t.Fatalf("B submit: %d %s", code, body)
	}
	leakB.sweep(a, base, boards)
	if code, body := doJSON(t, a, "POST", b1+"/recon/submit", nil); code != 200 {
		t.Fatalf("A submit: %d %s", code, body)
	}

	// Board 2 moves to reconciliation; B hides a proposal there.
	for _, c := range []*http.Client{a, b} {
		if code, body := doJSON(t, c, "POST", b2+"/list/lock", nil); code != 200 {
			t.Fatalf("board 2 lock: %d %s", code, body)
		}
	}
	if code, body := doJSON(t, b, "PUT", b2+"/recon/proposals/0", map[string]int64{"tmdb_id": 1122}); code != 200 {
		t.Fatalf("board 2 propose: %d %s", code, body)
	}
	bPrivate2 = merge(bPrivate2, newLeakChecker(t, srv, []int64{1122}))

	// Phase 3 on board 1, phase 2 on board 2. No hidden tile's film appears anywhere.
	var board struct {
		Tiles []map[string]any `json:"tiles"`
	}
	_, raw := doJSON(t, a, "GET", b1+"/board", nil)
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
	hiddenB := merge(newLeakChecker(t, srv, ids(1026, 1045)), bPrivate2)
	hiddenA := merge(newLeakChecker(t, srv, ids(1001, 1020)), aPrivate2)
	firstTile := board.Tiles[0]["id"].(string)
	secondTile := board.Tiles[1]["id"].(string)
	tilePath := fmt.Sprintf("/api/b/%d/board/tiles/", id1)
	hiddenB.sweep(a, base, boards, tilePath+firstTile)
	hiddenA.sweep(b, base, boards, tilePath+firstTile)
	_, html := doJSON(t, a, "GET", fmt.Sprintf("%s/b/%d/bradet", base, id1), nil)
	if strings.Contains(html, "tmdb") || strings.Contains(html, "/img/") {
		t.Fatal("board HTML must not contain film data")
	}

	// Fetching a hidden tile's film is refused.
	if code, body := doJSON(t, a, "GET", b1+"/board/tiles/"+secondTile, nil); code != http.StatusForbidden {
		t.Fatalf("hidden tile detail: %d %s", code, body)
	}
	if code, _ := doJSON(t, a, "POST", b1+"/board/tiles/"+secondTile+"/swap", nil); code != http.StatusConflict {
		t.Fatal("swap of hidden tile must fail")
	}
	// Board 1's tile ids mean nothing on board 2.
	if code, _ := doJSON(t, a, "GET", b2+"/board/tiles/"+secondTile, nil); code != http.StatusNotFound {
		t.Fatalf("board 1 tile via board 2: %d", code)
	}

	// After reveal, only that film becomes visible.
	code, body = doJSON(t, a, "POST", b1+"/board/tiles/"+firstTile+"/reveal", nil)
	if code != 200 {
		t.Fatalf("reveal: %d %s", code, body)
	}
	var rev struct {
		Film movieCard `json:"film"`
	}
	json.Unmarshal([]byte(body), &rev)
	if code, _ := doJSON(t, a, "GET", b1+"/board/tiles/"+firstTile, nil); code != 200 {
		t.Fatal("revealed tile detail should work")
	}
	if code, _ := doJSON(t, a, "GET", b2+"/board/tiles/"+firstTile, nil); code != http.StatusNotFound {
		t.Fatal("revealed board 1 tile must not be readable via board 2")
	}
	delete(hiddenB.needle, rev.Film.TMDBID)
	delete(hiddenA.needle, rev.Film.TMDBID)
	hiddenB.sweep(a, base, boards)
	hiddenA.sweep(b, base, boards)

	// Swap the revealed film away: it is hidden again and must disappear from
	// the board payload (it may appear in the swap history, which is by design).
	code, body = doJSON(t, a, "POST", b1+"/board/tiles/"+firstTile+"/swap", map[string]any{})
	if code != 200 {
		t.Fatalf("swap: %d %s", code, body)
	}
	_, raw = doJSON(t, b, "GET", b1+"/board", nil)
	again := newLeakChecker(t, srv, []int64{rev.Film.TMDBID})
	again.check("/api/board after swap", raw)
	hiddenA.check("/api/board after swap", raw)
	hiddenB.check("/api/board after swap", raw)
	if strings.Contains(raw, firstTile) {
		t.Fatal("old tile id still on the board after swap")
	}
	if code, body := doJSON(t, a, "PUT", base+"/api/me/name", map[string]string{"name": "Alex"}); code != http.StatusOK {
		t.Fatalf("rename: %d %s", code, body)
	} else {
		hiddenB.check("PUT /api/me/name", body)
		again.check("PUT /api/me/name", body)
	}
	// The swap shows in board 1's log only.
	if _, h2 := doJSON(t, a, "GET", b2+"/history", nil); strings.Contains(h2, "rejected\":{") {
		t.Fatalf("board 1 swap in board 2 history: %s", h2)
	}
	hiddenB.sweep(a, base, boards)
	hiddenA.sweep(b, base, boards)
}

var _ = httptest.NewServer
