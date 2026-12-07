package server

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func location(t *testing.T, c *http.Client, u string) string {
	t.Helper()
	r, _ := get(t, c, u)
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("%s: want redirect, got %d", u, r.StatusCode)
	}
	return r.Header.Get("Location")
}

func TestBoardsPageAndRedirects(t *testing.T) {
	ts := newTestServer(t)
	a := login(t, ts, "1")
	b := login(t, ts, "2")

	// No boards yet: home and old URLs lead to /brader, which shows the empty state.
	for _, p := range []string{"/", "/samla", "/bradet", "/avstamning", "/bubblare"} {
		if got := location(t, a, ts.URL+p); got != "/brader" {
			t.Fatalf("%s -> %s, want /brader", p, got)
		}
	}
	_, body := get(t, a, ts.URL+"/brader")
	if !strings.Contains(body, "Inga bräden än") || !strings.Contains(body, `action="/brader"`) {
		t.Fatal("empty /brader should show the empty state and the create form")
	}
	if strings.Contains(body, ">Lottning<") || !strings.Contains(body, "<span>Bräden</span>") {
		t.Fatal("tabbar should have Bräden and no Lottning tab")
	}

	// A bad name re-renders the form with an error.
	if r := post(t, a, ts.URL+"/brader", url.Values{"name": {"   "}}); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty name: %d", r.StatusCode)
	}

	id1 := createBoard(t, a, ts.URL, "Vårt bräde", b)
	if got := location(t, a, ts.URL+"/"); got != fmt.Sprintf("/b/%d/samla", id1) {
		t.Fatalf("home -> %s", got)
	}
	// B is a member too.
	if got := location(t, b, ts.URL+"/bradet"); got != fmt.Sprintf("/b/%d/bradet", id1) {
		t.Fatalf("old /bradet -> %s", got)
	}
	for _, p := range []string{"", "/"} {
		if got := location(t, a, fmt.Sprintf("%s/b/%d%s", ts.URL, id1, p)); got != fmt.Sprintf("/b/%d/samla", id1) {
			t.Fatalf("board home%s -> %s", p, got)
		}
	}
	// Board pages show the board's name and its tabs.
	_, body = get(t, a, fmt.Sprintf("%s/b/%d/samla", ts.URL, id1))
	if !strings.Contains(body, "Vårt bräde · ") || !strings.Contains(body, fmt.Sprintf(`href="/b/%d/samla"`, id1)) {
		t.Fatal("samla page should show the board name and board-scoped tabs")
	}
	if strings.Contains(body, "<span>Brädet</span>") || strings.Contains(body, "<span>Avstämning</span>") {
		t.Fatal("collect phase shows only Min lista among the board tabs")
	}

	// A newer board becomes current; the list shows both, newest first.
	id2 := createBoard(t, b, ts.URL, "Med <vänner>", a)
	if got := location(t, a, ts.URL+"/samla"); got != fmt.Sprintf("/b/%d/samla", id2) {
		t.Fatalf("old /samla -> %s, want newest board", got)
	}
	_, body = get(t, a, ts.URL+"/brader")
	i1, i2 := strings.Index(body, "Vårt bräde"), strings.Index(body, "Med &lt;vänner&gt;")
	if i1 < 0 || i2 < 0 || i2 > i1 {
		t.Fatalf("both boards, newest first, escaped: %d %d", i1, i2)
	}
	if strings.Count(body, ">Samlar<") != 2 || !strings.Contains(body, "Din lista är inte låst") {
		t.Fatal("collect status chips")
	}
}

func TestBoardMembership404(t *testing.T) {
	ts := newTestServer(t)
	a := login(t, ts, "1")
	b := login(t, ts, "2")
	id := createBoard(t, a, ts.URL, "Bara A") // B is never invited
	// A non-member gets exactly what an unknown board gives.
	for _, p := range append(boardPaths(id), "/api/b/%d/board/tiles/abc") {
		p = strings.ReplaceAll(p, "%d", fmt.Sprint(id))
		unknown := strings.Replace(p, fmt.Sprintf("/b/%d", id), "/b/9999", 1)
		r1, body1 := get(t, b, ts.URL+p)
		r2, body2 := get(t, b, ts.URL+unknown)
		if r1.StatusCode != http.StatusNotFound || r1.StatusCode != r2.StatusCode || body1 != body2 {
			t.Fatalf("%s: non-member %d %q, unknown %d %q", p, r1.StatusCode, body1, r2.StatusCode, body2)
		}
		if strings.Contains(body1, "Bara A") {
			t.Fatal("board name leaked")
		}
		if r, _ := get(t, a, ts.URL+p); r.StatusCode == http.StatusNotFound && !strings.Contains(p, "tiles") {
			t.Fatalf("%s: member should get the page", p)
		}
	}
	for _, m := range []struct{ method, path string }{
		{"POST", "/list"}, {"DELETE", "/list/1001"}, {"PUT", "/list/order"}, {"POST", "/list/lock"},
		{"PUT", "/recon/proposals/0"}, {"DELETE", "/recon/proposals/0"}, {"POST", "/recon/submit"},
		{"POST", "/board/random"}, {"POST", "/board/tiles/abc/reveal"}, {"POST", "/board/tiles/abc/swap"}, {"POST", "/pool"},
	} {
		code, body := doJSON(t, b, m.method, fmt.Sprintf("%s/api/b/%d%s", ts.URL, id, m.path), map[string]any{"tmdb_id": 1001})
		if code != http.StatusNotFound || !strings.Contains(body, "Hittades inte.") {
			t.Fatalf("%s %s by non-member: %d %s", m.method, m.path, code, body)
		}
	}
	if code, _ := doJSON(t, b, "GET", ts.URL+"/api/b/abc/state", nil); code != http.StatusNotFound {
		t.Fatal("non-numeric board id")
	}
	_, body := get(t, b, ts.URL+"/brader")
	if strings.Contains(body, "Bara A") {
		t.Fatal("non-member sees the board on /brader")
	}
	if got := location(t, b, ts.URL+"/"); got != "/brader" {
		t.Fatalf("B has no boards; home -> %s", got)
	}
}

func TestBoardStatusOnBradenPage(t *testing.T) {
	ts := newTestServer(t)
	a := login(t, ts, "1")
	b := login(t, ts, "2")
	id := createBoard(t, a, ts.URL, "Snabbt", b)
	api := fmt.Sprintf("%s/api/b/%d", ts.URL, id)
	addAll(t, a, api, ids(1001, 1025))
	addAll(t, b, api, ids(1026, 1050))
	doJSON(t, a, "POST", api+"/list/lock", nil)
	_, body := get(t, a, ts.URL+"/brader")
	if !strings.Contains(body, "Du har låst din lista") {
		t.Fatal("own lock state should show")
	}
	_, body = get(t, b, ts.URL+"/brader")
	if strings.Contains(body, "Du har låst") || !strings.Contains(body, "Din lista är inte låst") {
		t.Fatal("B must see only B's own lock state")
	}
	doJSON(t, b, "POST", api+"/list/lock", nil) // no overlap: straight to the board
	_, rnd := doJSON(t, a, "POST", api+"/board/random", nil)
	var tile string
	fmt.Sscanf(rnd, `{"tile_id":"%18s"}`, &tile)
	if code, body := doJSON(t, a, "POST", api+"/board/tiles/"+tile+"/reveal", nil); code != 200 {
		t.Fatalf("reveal %q: %d %s", tile, code, body)
	}
	_, body = get(t, a, ts.URL+"/brader")
	if !strings.Contains(body, "Pågår · 1 av 50 skrapade") || !strings.Contains(body, fmt.Sprintf(`href="/b/%d/avstamning">Visa lottningen`, id)) {
		t.Fatal("board phase card should show progress and a link to the draw")
	}
	_, page := get(t, a, fmt.Sprintf("%s/b/%d/bradet", ts.URL, id))
	if !strings.Contains(page, "<span>Brädet</span>") || !strings.Contains(page, "<span>Reserver</span>") || strings.Contains(page, "<span>Min lista</span>") {
		t.Fatal("board phase tabs")
	}
}

// The app uses the same words as the landing page: ruta, reserv, filmkompis.
func TestAppVocabulary(t *testing.T) {
	for _, dir := range []string{"../../web/templates", "../../web/static"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		re := regexp.MustCompile(`(?i)\bbrick(a|an|or|orna)\b|motspelare|"[^"]*\bbubblar(e|na|en)\b[^"]*"|>[^<]*\bbubblar(e|na|en)\b[^<]*<|\bden andra\b`)
		for _, e := range entries {
			name := e.Name()
			if !(strings.HasSuffix(name, ".html") || strings.HasSuffix(name, ".js")) || name == "licenses.txt" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(string(b), "\n") {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "*") {
					continue
				}
				if m := re.FindString(line); m != "" && !strings.Contains(line, `page("bubblare")`) && !strings.Contains(line, `=== "bubblare"`) && !strings.Contains(line, `"bubblare"}`) {
					t.Errorf("%s: old word %q in %q", name, m, trimmed)
				}
			}
		}
	}
}

func TestDeleteBoardEndpoint(t *testing.T) {
	ts := newTestServer(t)
	a := login(t, ts, "1")
	b := login(t, ts, "2")
	c := login(t, ts, "kim")
	id := createBoard(t, a, ts.URL, "Skräckveckan", b)
	keep := createBoard(t, b, ts.URL, "Bs bräde", a)
	del := fmt.Sprintf("%s/api/b/%d", ts.URL, id)

	// Only the creator sees the button.
	_, body := get(t, a, ts.URL+"/brader")
	if !strings.Contains(body, fmt.Sprintf(`data-delete-board="%d"`, id)) || strings.Contains(body, fmt.Sprintf(`data-delete-board="%d"`, keep)) {
		t.Fatal("A should see Radera bräde on A's board only")
	}
	_, body = get(t, b, ts.URL+"/brader")
	if strings.Contains(body, fmt.Sprintf(`data-delete-board="%d"`, id)) {
		t.Fatal("the partner must not see Radera bräde")
	}

	if code, body := doJSON(t, b, "DELETE", del, nil); code != http.StatusForbidden || !strings.Contains(body, "Bara den som skapade") {
		t.Fatalf("partner delete: %d %s", code, body)
	}
	if code, _ := doJSON(t, c, "DELETE", del, nil); code != http.StatusNotFound {
		t.Fatalf("non-member delete: %d", code)
	}
	if code, _ := doJSON(t, a, "DELETE", ts.URL+"/api/b/9999", nil); code != http.StatusNotFound {
		t.Fatalf("unknown board: %d", code)
	}
	if code, _ := doJSON(t, a, "DELETE", ts.URL+"/api/b/abc", nil); code != http.StatusNotFound {
		t.Fatalf("bad id: %d", code)
	}
	req, _ := http.NewRequest("DELETE", del, nil)
	req.Header.Set("Origin", "https://evil.example")
	if r, err := a.Do(req); err != nil || r.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin delete: %v %v", r, err)
	} else {
		r.Body.Close()
	}
	if code, _ := doJSON(t, client(t), "DELETE", del, nil); code != http.StatusUnauthorized {
		t.Fatalf("logged-out delete: %d", code)
	}

	if code, body := doJSON(t, a, "DELETE", del, nil); code != http.StatusOK {
		t.Fatalf("creator delete: %d %s", code, body)
	}
	for _, u := range []*http.Client{a, b} {
		if r, _ := get(t, u, fmt.Sprintf("%s/b/%d/samla", ts.URL, id)); r.StatusCode != http.StatusNotFound {
			t.Fatalf("deleted board page: %d", r.StatusCode)
		}
		_, body := get(t, u, ts.URL+"/brader")
		if strings.Contains(body, "Skräckveckan") || !strings.Contains(body, "Bs bräde") {
			t.Fatal("/brader should list only the remaining board")
		}
	}
	if code, _ := doJSON(t, a, "DELETE", del, nil); code != http.StatusNotFound {
		t.Fatalf("second delete: %d", code)
	}
}
