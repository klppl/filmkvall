package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"filmkvall/internal/config"
	"filmkvall/internal/game"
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
	"/installningar", "/om", "/api/me", "/api/seen", "/api/history", "/api/boards"}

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
// With a partner, the partner accepts the board's invite.
func createBoard(t *testing.T, c *http.Client, base, name string, partner ...*http.Client) int64 {
	t.Helper()
	return createRulesBoard(t, c, base, url.Values{"name": {name}}, partner...)
}

var inviteRe = regexp.MustCompile(`/inbjudan/([A-Za-z0-9_-]{43})`)

// inviteToken reads the invite link from the creator's samla page.
func inviteToken(t *testing.T, c *http.Client, base string, board int64) string {
	t.Helper()
	_, body := get(t, c, fmt.Sprintf("%s/b/%d/samla", base, board))
	m := inviteRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no invite link on board %d", board)
	}
	return m[1]
}

// join makes c accept the invite of board (created by creator).
func join(t *testing.T, creator, c *http.Client, base string, board int64) {
	t.Helper()
	tok := inviteToken(t, creator, base, board)
	r := post(t, c, base+"/inbjudan/"+tok, nil)
	if want := fmt.Sprintf("/b/%d/samla", board); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != want {
		t.Fatalf("accept invite: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
}

func TestAPINeverLeaksOtherListOrHiddenTiles(t *testing.T) {
	ts, srv := newTestApp(t)
	base := ts.URL
	a := login(t, ts, "1")
	b := login(t, ts, "2")

	// Two boards: board 1 runs the whole cycle, board 2 trails one phase
	// behind so every sweep sees boards in different phases.
	id1 := createBoard(t, a, base, "Vårt bräde", b)
	id2 := createBoard(t, b, base, "Med vänner", a)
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

	// The reserves are hidden too: the pool gives a count, never films.
	if code, body := doJSON(t, a, "GET", b1+"/pool", nil); code != 200 || !strings.Contains(body, `"count"`) ||
		strings.Contains(body, "tmdb_id") || strings.Contains(body, "title") || strings.Contains(body, "poster") {
		t.Fatalf("pool must only give a count: %d %s", code, body)
	}
	_, html = doJSON(t, a, "GET", fmt.Sprintf("%s/b/%d/bubblare", base, id1), nil)
	if strings.Contains(html, "tmdb") || strings.Contains(html, "/img/") {
		t.Fatal("reserves HTML must not contain film data")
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

	// Remix: a hidden tile can't be remixed; a revealed one is covered again
	// and the answer names only the next tile, never a film.
	_, body = doJSON(t, a, "POST", b1+"/board/random", nil)
	var pick struct {
		TileID string `json:"tile_id"`
	}
	json.Unmarshal([]byte(body), &pick)
	secondTile = pick.TileID
	if code, _ := doJSON(t, a, "POST", b1+"/board/tiles/"+secondTile+"/remix", nil); code != http.StatusConflict {
		t.Fatal("remix of hidden tile must fail")
	}
	if code, body := doJSON(t, a, "POST", b1+"/board/tiles/"+secondTile+"/reveal", nil); code != 200 {
		t.Fatalf("reveal: %d %s", code, body)
	}
	code, body = doJSON(t, a, "POST", b1+"/board/tiles/"+secondTile+"/remix", nil)
	if code != 200 {
		t.Fatalf("remix: %d %s", code, body)
	}
	var rm struct {
		TileID string `json:"tile_id"`
	}
	json.Unmarshal([]byte(body), &rm)
	if rm.TileID == "" || strings.Contains(body, "title") || strings.Contains(body, "tmdb") {
		t.Fatalf("remix answer: %s", body)
	}
	_, raw = doJSON(t, b, "GET", b1+"/board", nil)
	if !strings.Contains(raw, rm.TileID) || strings.Contains(raw, secondTile) {
		t.Fatal("board after remix: next tile must be on it and the old id gone")
	}
	hiddenA.check("/api/board after remix", raw)
	hiddenB.check("/api/board after remix", raw)
}

func TestAdminOnlyRanksFinishedBoards(t *testing.T) {
	ts, s := newAdminTestApp(t, config.Config{AdminUsername: testAdminUser, AdminPassword: testAdminPass})
	player := login(t, ts, "1")
	u, err := s.Auth.UserByUsername(t.Context(), "alex")
	if err != nil {
		t.Fatal(err)
	}
	board := func(name string, phase game.Phase, rules game.Rules) int64 {
		id, err := s.Game.CreateBoard(t.Context(), u.ID, name, rules)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB.Exec(`UPDATE boards SET phase = ? WHERE id = ?`, phase, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := s.DB.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	rules := game.Rules{Size: 10, Genres: []int{27, 53}, Quotas: []game.Quota{{Genre: 27, Min: 2}}}
	collect := board("Samlarlistan", game.PhaseCollect, rules)
	reconcile := board("Lottningen", game.PhaseReconcile, rules)
	inPlay := board("Pågående bräde", game.PhaseBoard, rules)
	finished := board("Klart bräde", game.PhaseBoard, rules)

	// Each possible spoiler source has a distinct film. The in-play board
	// includes a revealed tile too, so the filter must apply to the whole board.
	hidden := map[int64]string{
		76541001: "Hemlig listfilm",
		76541002: "Hemligt förslag",
		76541003: "Hemlig pottfilm",
		76541004: "Hemlig bricka",
		76541005: "Skrapad men fortfarande hemlig",
		76541006: "Hemlig bubblare",
		76541007: "Hemligt lottningsresultat",
		76541008: "Hemlig kvällsfilm",
		76541009: "Hemlig bytesfilm",
	}
	for id, name := range hidden {
		run(`INSERT INTO movies(tmdb_id, title, genre_ids) VALUES (?, ?, '[27,53]')`, id, name)
	}
	const shared, reserve int64 = 76541101, 76541102
	run(`INSERT INTO movies(tmdb_id, title, genre_ids) VALUES (?, 'Trygg & skrapad', '[53]'), (?, 'Trygg bubblare', '[27]')`, shared, reserve)
	run(`INSERT INTO list_items(board_id, user_id, tmdb_id, position) VALUES (?, ?, 76541001, 0), (?, ?, ?, 1), (?, ?, ?, 0)`,
		collect, u.ID, collect, u.ID, shared, finished, u.ID, shared)
	run(`INSERT INTO recon_slots(board_id, slot) VALUES (?, 0)`, reconcile)
	run(`INSERT INTO proposals(board_id, user_id, slot, tmdb_id) VALUES (?, ?, 0, 76541002)`, reconcile, u.ID)
	run(`INSERT INTO pot(board_id, tmdb_id, chosen_by, source) VALUES
		(?, 76541003, 3, 'main'), (?, ?, 3, 'main'), (?, ?, 3, 'main')`, reconcile, inPlay, shared, finished, shared)
	run(`INSERT INTO board_tiles(id, board_id, position, tmdb_id, revealed_at) VALUES
		('hidden-tile', ?, 0, 76541004, NULL), ('revealed-tile', ?, 1, 76541005, datetime('now')),
		('finished-tile', ?, 0, ?, datetime('now'))`, inPlay, inPlay, finished, shared)
	for i := 1; i < 10; i++ {
		finishedID := int64(76541300 + i)
		run(`INSERT INTO movies(tmdb_id, title) VALUES (?, ?)`, finishedID, fmt.Sprintf("Klar bricka %d", i))
		if i < 9 {
			unfinishedID := int64(76541200 + i)
			name := fmt.Sprintf("Hemlig reservbricka %d", i)
			hidden[unfinishedID] = name
			run(`INSERT INTO movies(tmdb_id, title) VALUES (?, ?)`, unfinishedID, name)
			run(`INSERT INTO board_tiles(id, board_id, position, tmdb_id) VALUES (?, ?, ?, ?)`,
				fmt.Sprintf("hidden-%d", i), inPlay, i+1, unfinishedID)
		}
		run(`INSERT INTO board_tiles(id, board_id, position, tmdb_id, revealed_at) VALUES (?, ?, ?, ?, datetime('now'))`,
			fmt.Sprintf("finished-%d", i), finished, i, finishedID)
	}
	run(`INSERT INTO bubblare(board_id, tmdb_id, source) VALUES (?, 76541006, 'added'), (?, ?, 'added'), (?, ?, 'added')`,
		inPlay, inPlay, reserve, finished, reserve)
	run(`INSERT INTO draws(board_id, round, slot, tmdb_1, tmdb_2, winner, outcome)
		VALUES (?, 1, 0, 76541002, 76541007, 76541007, 'draw')`, reconcile)
	run(`INSERT INTO tonight(board_id, tmdb_id, source) VALUES (?, 76541008, 'bubblare')`, inPlay)
	run(`INSERT INTO swaps(board_id, rejected, chosen) VALUES (?, 76541009, 76541005)`, inPlay)
	run(`INSERT INTO seen(user_id, tmdb_id) VALUES (?, ?)`, u.ID, shared)
	run(`INSERT INTO film_ratings(user_id, tmdb_id, score) VALUES (?, ?, 9)`, u.ID, shared)

	// Use a browser with both cookies. The admin pages must remain independent
	// of player routes even when the same browser has a legitimate player session.
	token := loginAdmin(t, ts, player)
	for _, endpoint := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/admin/login", http.StatusOK},
		{"POST", "/admin/login", http.StatusUnauthorized},
		{"GET", "/admin", http.StatusOK},
		{"GET", "/api/admin/stats", http.StatusNotFound},
		{"POST", "/admin/logout", http.StatusSeeOther},
	} {
		status, body := doJSON(t, player, endpoint.method, ts.URL+endpoint.path, nil)
		if status != endpoint.status {
			t.Fatalf("%s %s: %d %s", endpoint.method, endpoint.path, status, body)
		}
		for id, title := range hidden {
			if strings.Contains(body, itoa(id)) || strings.Contains(body, html.EscapeString(title)) {
				t.Errorf("unfinished film %d (%s) leaked from %s %s", id, title, endpoint.method, endpoint.path)
			}
		}
		if endpoint.path != "/admin" {
			continue
		}
		for _, want := range []string{
			`<dt>Konton</dt><dd>1</dd>`, `<dt>Bräden</dt><dd>4</dd>`,
			`<dt>Samlar</dt><dd>1</dd>`, `<dt>Lottning</dt><dd>1</dd>`,
			`<dt>Pågår</dt><dd>1</dd>`, `<dt>Klart</dt><dd>1</dd>`,
			`<dt>Filmer i listor</dt><dd>3</dd>`, `<dt>Unika filmer i listor</dt><dd>2</dd>`,
			`<dt>Reserver</dt><dd>3</dd>`, `<dt>Skrapade rutor</dt><dd>11</dd>`,
			`<dt>Oskrapade rutor</dt><dd>9</dd>`, `<dt>Sedda filmer</dt><dd>1</dd>`,
			`<dt>Antal betyg</dt><dd>1</dd>`, `<dt>Snittbetyg</dt><dd>9,0/10</dd>`,
			`Thriller <strong>3</strong>`, `Skräck <strong>1</strong>`,
			"10 filmer · Skräck, Thriller · minst 2 Skräck", "1 av 10 skrapade", "10 av 10 skrapade",
			"Topplistor räknas bara från klara bräden, så att inget spoilas.",
			`<dt>Medlemmar</dt><dd>Alexander</dd>`, `<h3 class="h3">alex</h3>`, `<dt>Visningsnamn</dt><dd>Alexander</dd>`,
			`<dt>Medlem i antal bräden</dt><dd>4</dd>`, `<span class="chip">Lösenord satt</span>`,
			`<dt>Trygg &amp; skrapad</dt><dd>1</dd>`, `<dt>Trygg bubblare</dt><dd>1</dd>`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("dashboard missing %q", want)
			}
		}
		if strings.Count(body, `<dt>Trygg &amp; skrapad</dt><dd>1</dd>`) != 2 {
			t.Error("finished film must appear in both pick rankings with one board each")
		}
		var passwordHash, tokenHash string
		if err := s.DB.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, u.ID).Scan(&passwordHash); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.QueryRow(`SELECT token_hash FROM admin_sessions`).Scan(&tokenHash); err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{passwordHash, tokenHash, token.Value, testAdminUser, testAdminPass,
			`class="tabbar"`, `action="/logout"`, `href="/b/`} {
			if strings.Contains(body, secret) {
				t.Fatal("dashboard included a credential, token, or player navigation")
			}
		}
	}
}

// Accounts that share no board never see each other: not names, usernames,
// boards, seen films or ratings.
func TestStrangersSeeNothingOfEachOther(t *testing.T) {
	ts, srv := newTestApp(t)
	base := ts.URL
	a := login(t, ts, "1")
	b := login(t, ts, "2")
	carol := login(t, ts, "carol")
	dave := login(t, ts, "dave")
	ab := createBoard(t, a, base, "Alex och Malin", b)
	cd := createBoard(t, carol, base, "Carols hemliga bräde", dave)
	// Both boards played through quickly (no overlap), A reveals and marks seen.
	for _, g := range []struct {
		board        int64
		x, y         *http.Client
		from1, from2 int64
	}{{ab, a, b, 1001, 1026}, {cd, carol, dave, 1051, 1076}} {
		api := fmt.Sprintf("%s/api/b/%d", base, g.board)
		addAll(t, g.x, api, ids(g.from1, g.from1+24))
		addAll(t, g.y, api, ids(g.from2, g.from2+24))
		doJSON(t, g.x, "POST", api+"/list/lock", nil)
		doJSON(t, g.y, "POST", api+"/list/lock", nil)
		_, rnd := doJSON(t, g.x, "POST", api+"/board/random", nil)
		var tile string
		fmt.Sscanf(rnd, `{"tile_id":"%18s"}`, &tile)
		_, rev := doJSON(t, g.x, "POST", api+"/board/tiles/"+tile+"/reveal", nil)
		var film int64
		fmt.Sscanf(rev[strings.Index(rev, `"tmdb_id":`):], `"tmdb_id":%d`, &film)
		if code, body := doJSON(t, g.x, "POST", base+"/api/seen", map[string]any{"tmdb_id": film}); code != 200 {
			t.Fatalf("seen: %d %s", code, body)
		}
		rate := fmt.Sprintf("%s/api/seen/%d/rating", base, film)
		doJSON(t, g.x, "PUT", rate, map[string]any{"score": 7})
		if code, body := doJSON(t, g.x, "PUT", rate, map[string]any{"score": 7.5}); code != 200 || !strings.Contains(body, `"mine":7.5`) {
			t.Fatalf("half point: %d %s", code, body)
		}
		if code, _ := doJSON(t, g.x, "PUT", rate, map[string]any{"score": 7.3}); code != 400 {
			t.Fatalf("score 7.3: %d", code)
		}
	}
	_, seenA := doJSON(t, a, "GET", base+"/api/seen", nil)
	_, seenB := doJSON(t, b, "GET", base+"/api/seen", nil)
	if strings.Count(seenA, `"tmdb_id"`) != 1 || strings.Count(seenB, `"tmdb_id"`) != 1 ||
		!strings.Contains(seenB, `"other_name":"Alexander"`) || !strings.Contains(seenA, `"other_name":"Malin"`) {
		t.Fatalf("partners share the seen list: %s / %s", seenA, seenB)
	}
	pages := []string{"/brader", "/sedda", "/installningar", "/api/boards", "/api/seen", "/api/history", "/api/me"}
	check := func(c *http.Client, boards []int64, forbidden ...string) {
		t.Helper()
		var all []string
		for _, p := range pages {
			all = append(all, base+p)
		}
		for _, id := range boards {
			for _, p := range boardPaths(id) {
				all = append(all, base+strings.ReplaceAll(p, "%d", fmt.Sprint(id)))
			}
		}
		for _, u := range all {
			_, body := get(t, c, u)
			for _, f := range forbidden {
				if strings.Contains(body, f) {
					t.Errorf("%s leaks %q", u, f)
				}
			}
		}
	}
	check(a, []int64{ab}, "Carol", "carol", "Dave", "dave", "Carols hemliga")
	check(b, []int64{ab}, "Carol", "carol", "Dave", "dave", "Carols hemliga")
	check(carol, []int64{cd}, "Alexander", "alex", "Malin", "malin", "Alex och Malin")
	// The other pair's seen film and rating are not in Carol's list.
	_, seenC := doJSON(t, carol, "GET", base+"/api/seen", nil)
	if strings.Count(seenC, `"tmdb_id"`) != 1 {
		t.Fatalf("carol sees only her circle's seen films: %s", seenC)
	}
	// Carol cannot rate A's film or reach A's board.
	var aFilm int64
	srv.DB.QueryRow(`SELECT tmdb_id FROM seen WHERE user_id = (SELECT id FROM users WHERE username = 'alex')`).Scan(&aFilm)
	if code, _ := doJSON(t, carol, "PUT", fmt.Sprintf("%s/api/seen/%d/rating", base, aFilm), map[string]any{"score": 1}); code == 200 {
		t.Fatal("carol rated a film outside her circle")
	}
	if r, _ := get(t, carol, fmt.Sprintf("%s/b/%d/samla", base, ab)); r.StatusCode != 404 {
		t.Fatal("carol reached A's board")
	}
	// show_chosen_by is per user: Carol turning it off does not affect A.
	doJSON(t, carol, "PUT", base+"/api/settings", map[string]any{"show_chosen_by": false})
	if _, body := doJSON(t, a, "GET", fmt.Sprintf("%s/api/b/%d/board", base, ab), nil); !strings.Contains(body, `"show_chosen_by":true`) {
		t.Fatal("another user's setting changed A's board")
	}
}

// The invite page shows the board name, the inviter's display name and the
// rules, and nothing else: no username, lists, films, partner or board id.
// Tokens never reach anyone but the creator.
func TestInvitePageAndTokensLeakNothing(t *testing.T) {
	ts, srv := newTestApp(t)
	base := ts.URL
	a := login(t, ts, "1")
	b := login(t, ts, "2")
	carol := login(t, ts, "carol")
	id := createRulesBoard(t, a, base, url.Values{"name": {"Skräckkväll"}, "size": {"20"}})
	api := fmt.Sprintf("%s/api/b/%d", base, id)
	addAll(t, a, api, ids(1001, 1010))
	tok := inviteToken(t, a, base, id)
	secret := newLeakChecker(t, srv, ids(1001, 1010))

	for _, c := range []*http.Client{client(t), b, carol} {
		_, page := get(t, c, base+"/inbjudan/"+tok)
		secret.check("invite page", page)
		main := page[strings.Index(page, "<main"):strings.Index(page, "</main>")]
		for _, f := range []string{"alex", fmt.Sprintf("/b/%d", id), "Min lista", "Låst"} {
			if strings.Contains(main, f) {
				t.Errorf("invite page leaks %q", f)
			}
		}
		for _, want := range []string{"Skräckkväll", "Alexander", "20 filmer"} {
			if !strings.Contains(main, want) {
				t.Errorf("invite page lacks %q", want)
			}
		}
	}
	// Before and after accepting, no one but the creator gets the token.
	sweepNoToken := func(c *http.Client, boards []int64) {
		t.Helper()
		var paths []string
		for _, p := range globalPaths {
			paths = append(paths, base+p)
		}
		for _, bd := range boards {
			for _, p := range boardPaths(bd) {
				paths = append(paths, base+p)
			}
		}
		for _, u := range paths {
			if _, body := get(t, c, u); strings.Contains(body, tok) {
				t.Errorf("%s: token in a non-creator response", u)
			}
		}
	}
	sweepNoToken(b, nil)
	sweepNoToken(carol, nil)
	join(t, a, b, base, id)
	sweepNoToken(b, []int64{id})
	sweepNoToken(a, []int64{id}) // used up: not even the creator sees it now
	if r, body := get(t, carol, base+"/inbjudan/"+tok); r.StatusCode != 404 || strings.Contains(body, "Skräckkväll") || strings.Contains(body, "Alexander") {
		t.Fatal("a used invite reveals nothing")
	}
}
