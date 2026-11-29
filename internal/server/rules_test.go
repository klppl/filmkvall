package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"filmkvall/internal/fakeapi"
)

// catalogGenres maps the fake catalogue's film ids to their genres.
func catalogGenres() map[int64][]int {
	out := map[int64][]int{}
	for _, m := range fakeapi.Catalog(150) {
		out[m.ID] = m.Genres
	}
	return out
}

func has(gs []int, g int) bool {
	for _, x := range gs {
		if x == g {
			return true
		}
	}
	return false
}

// createRulesBoard posts the /brader form and returns the new board's id.
// With a partner, the partner accepts the board's invite.
func createRulesBoard(t *testing.T, c *http.Client, base string, v url.Values, partner ...*http.Client) int64 {
	t.Helper()
	r := post(t, c, base+"/brader", v)
	var id int64
	if _, err := fmt.Sscanf(r.Header.Get("Location"), "/b/%d/samla", &id); r.StatusCode != http.StatusSeeOther || err != nil {
		t.Fatalf("create %v: %d", v, r.StatusCode)
	}
	for _, p := range partner {
		join(t, c, p, base, id)
	}
	return id
}

func TestCreateFormRules(t *testing.T) {
	ts := newTestServer(t)
	a := login(t, ts, "1")

	_, body := get(t, a, ts.URL+"/brader")
	for _, want := range []string{`name="size" value="50"`, `step="2"`, "Fler regler", `name="genre" value="27"`, "Skräck", `name="qg"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("form lacks %q", want)
		}
	}
	if strings.Contains(body, "<details class=\"board-rules\" open") {
		t.Fatal("rules should start collapsed")
	}

	for _, c := range []struct {
		v    url.Values
		want string
	}{
		{url.Values{"name": {"X"}, "size": {"21"}}, "jämnt tal"},
		{url.Values{"name": {"X"}, "size": {"8"}}, "jämnt tal"},
		{url.Values{"name": {"X"}, "size": {"102"}}, "jämnt tal"},
		{url.Values{"name": {"X"}, "size": {"tjugo"}}, "jämnt tal"},
		{url.Values{"name": {"Kvot"}, "size": {"10"}, "qg": {"27"}, "qm": {"6"}}, "Genrekraven är 6 filmer tillsammans, men huvudlistan har bara 5 platser."},
		{url.Values{"name": {"Kvot"}, "size": {"20"}, "genre": {"27"}, "qg": {"35"}, "qm": {"2"}}, "Genrekravet på Komedi gäller en genre som brädet inte är låst till."},
		{url.Values{"name": {"Kvot"}, "genre": {"1"}}, "Okänd genre."},
		{url.Values{"name": {"Kvot"}, "qg": {"27"}, "qm": {""}}, "Ett genrekrav"},
	} {
		resp, err := a.PostForm(ts.URL+"/brader", c.v)
		if err != nil {
			t.Fatal(err)
		}
		b := readAll(resp)
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(b, c.want) {
			t.Fatalf("%v: %d, want %q", c.v, resp.StatusCode, c.want)
		}
		// The form is refilled.
		if c.v.Get("genre") == "27" && !strings.Contains(b, `value="27" checked`) {
			t.Fatal("checked genre lost after an error")
		}
		if c.v.Get("qg") != "" && !strings.Contains(b, `<details class="board-rules" open`) {
			t.Fatal("rules should stay open after a rules error")
		}
	}

	id := createRulesBoard(t, a, ts.URL, url.Values{"name": {"Skräckis"}, "size": {"20"},
		"genre": {"35", "27"}, "qg": {"0", "27"}, "qm": {"", "3"}})
	_, body = get(t, a, ts.URL+"/brader")
	if !strings.Contains(body, "20 filmer · Komedi, Skräck · minst 3 Skräck") {
		t.Fatal("card should show the rules")
	}
	_, page := get(t, a, fmt.Sprintf("%s/b/%d/samla", ts.URL, id))
	if !strings.Contains(page, "20 filmer · Komedi, Skräck · minst 3 Skräck") || !strings.Contains(page, "De 10 översta") {
		t.Fatal("board pages should show the rules and the main list size")
	}
	plain := createRulesBoard(t, a, ts.URL, url.Values{"name": {"Vanligt"}})
	_, st := doJSON(t, a, "GET", fmt.Sprintf("%s/api/b/%d/state", ts.URL, plain), nil)
	if !strings.Contains(st, `"size":50`) || !strings.Contains(st, `"main_size":25`) {
		t.Fatalf("default size: %s", st)
	}
}

func TestRulesBoardAPI(t *testing.T) {
	ts, srv := newTestApp(t)
	a := login(t, ts, "1")
	genres := catalogGenres()
	id := createRulesBoard(t, a, ts.URL, url.Values{"name": {"Skräck"}, "size": {"20"}, "genre": {"27"}, "qg": {"27"}, "qm": {"2"}})
	api := fmt.Sprintf("%s/api/b/%d", ts.URL, id)

	_, st := doJSON(t, a, "GET", api+"/state", nil)
	if !strings.Contains(st, `"size":20`) || !strings.Contains(st, `"main_size":10`) {
		t.Fatalf("state %s", st)
	}
	_, list := doJSON(t, a, "GET", api+"/list", nil)
	if !strings.Contains(list, `"main_size":10`) || !strings.Contains(list, `"quotas":[{"genre":27,"name":"Skräck","min":2,"have":0}]`) {
		t.Fatalf("list %s", list)
	}

	// Search on the board greys out films outside the theme.
	var res struct {
		Results []struct {
			ID      int64  `json:"tmdb_id"`
			Blocked string `json:"blocked"`
		} `json:"results"`
	}
	_, raw := doJSON(t, a, "GET", ts.URL+"/api/search?q=the&b="+fmt.Sprint(id), nil)
	json.Unmarshal([]byte(raw), &res)
	blocked, open := 0, 0
	for _, r := range res.Results {
		fits := has(genres[r.ID], 27)
		if fits == (r.Blocked != "") {
			t.Fatalf("film %d genres %v blocked=%q", r.ID, genres[r.ID], r.Blocked)
		}
		if r.Blocked != "" {
			blocked++
			if r.Blocked != "Passar inte brädets tema" {
				t.Fatal(r.Blocked)
			}
		} else {
			open++
		}
	}
	if blocked == 0 || open == 0 {
		t.Fatalf("want both kinds in %s", raw)
	}
	if _, raw := doJSON(t, a, "GET", ts.URL+"/api/search?q=the", nil); strings.Contains(raw, "blocked") {
		t.Fatal("search without a board marks nothing")
	}
	if code, _ := doJSON(t, a, "GET", ts.URL+"/api/search?q=the&b=9999", nil); code != http.StatusNotFound {
		t.Fatal("search on an unknown board")
	}

	// The server refuses films outside the theme on every entry path.
	var horror, other []int64
	for id := int64(1001); id <= 1150; id++ {
		if has(genres[id], 27) {
			horror = append(horror, id)
		} else {
			other = append(other, id)
		}
	}
	code, body := doJSON(t, a, "POST", api+"/list", map[string]int64{"tmdb_id": other[0]})
	if code != http.StatusConflict || !strings.Contains(body, "Passar inte brädets tema.") {
		t.Fatalf("add outside the theme: %d %s", code, body)
	}
	// A cached film without genre data gets its details fetched before deciding.
	if _, err := srv.DB.Exec(`INSERT INTO movies(tmdb_id, title, genre_ids) VALUES (?, 'Utan genrer', '[]')
		ON CONFLICT(tmdb_id) DO UPDATE SET genre_ids = '[]', details_at = NULL`, horror[0]); err != nil {
		t.Fatal(err)
	}
	if code, body := doJSON(t, a, "POST", api+"/list", map[string]int64{"tmdb_id": horror[0]}); code != 200 {
		t.Fatalf("genre-less cached horror film: %d %s", code, body)
	}
	if _, err := srv.DB.Exec(`INSERT INTO movies(tmdb_id, title, genre_ids) VALUES (?, 'Utan genrer', '[]')
		ON CONFLICT(tmdb_id) DO UPDATE SET genre_ids = '[]', details_at = NULL`, other[1]); err != nil {
		t.Fatal(err)
	}
	if code, _ := doJSON(t, a, "POST", api+"/list", map[string]int64{"tmdb_id": other[1]}); code != http.StatusConflict {
		t.Fatal("genre-less cached non-horror film must be refused after fetching details")
	}
	addAll(t, a, api, horror[1:10])
	_, list = doJSON(t, a, "GET", api+"/list", nil)
	if !strings.Contains(list, `"have":10`) {
		t.Fatalf("quota progress: %s", list)
	}
	if code, body := doJSON(t, a, "POST", api+"/list/lock", nil); code != 200 {
		t.Fatalf("lock: %d %s", code, body)
	}
}

func TestQuotaLockRefusedOverHTTP(t *testing.T) {
	ts := newTestServer(t)
	a := login(t, ts, "1")
	genres := catalogGenres()
	id := createRulesBoard(t, a, ts.URL, url.Values{"name": {"Kvot"}, "size": {"10"}, "qg": {"35"}, "qm": {"2"}})
	api := fmt.Sprintf("%s/api/b/%d", ts.URL, id)
	var nonComedy []int64
	for id := int64(1001); len(nonComedy) < 5; id++ {
		if !has(genres[id], 35) {
			nonComedy = append(nonComedy, id)
		}
	}
	addAll(t, a, api, nonComedy)
	code, body := doJSON(t, a, "POST", api+"/list/lock", nil)
	if code != http.StatusConflict || !strings.Contains(body, "Din huvudlista behöver minst 2 Komedi (du har 0).") {
		t.Fatalf("lock: %d %s", code, body)
	}
}

func readAll(r *http.Response) string {
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return string(b)
}

// A board with a size, genre lock and quotas leaks nothing about the other
// person's list: not through the quota meters, the lock refusal, search on
// the board, or any page or endpoint.
func TestRulesBoardNeverLeaks(t *testing.T) {
	ts, srv := newTestApp(t)
	base := ts.URL
	a := login(t, ts, "1")
	b := login(t, ts, "2")
	genres := catalogGenres()
	lock := []int{27, 35, 18, 53}
	fits := func(id int64) bool {
		for _, g := range lock {
			if has(genres[id], g) {
				return true
			}
		}
		return false
	}
	var ok []int64
	for id := int64(1031); id <= 1150; id++ {
		if fits(id) {
			ok = append(ok, id)
		}
	}
	if len(ok) < 24 {
		t.Fatalf("only %d films fit", len(ok))
	}
	aMain, bMain := ok[0:10], ok[8:18] // two shared
	// Pick a quota genre both main lists can meet once.
	quota := 0
	for _, g := range lock {
		ca, cb := 0, 0
		for i := range aMain {
			if has(genres[aMain[i]], g) {
				ca++
			}
			if has(genres[bMain[i]], g) {
				cb++
			}
		}
		if ca > 0 && cb > 0 {
			quota = g
			break
		}
	}
	if quota == 0 {
		t.Fatal("no common quota genre")
	}
	id := createRulesBoard(t, a, base, url.Values{"name": {"Tema"}, "size": {"20"},
		"genre": {"27", "35", "18", "53"}, "qg": {fmt.Sprint(quota)}, "qm": {"1"}}, b)
	boards := []int64{id}
	api := fmt.Sprintf("%s/api/b/%d", base, id)
	searchPath := fmt.Sprintf("/api/search?q=zzz&b=%d", id)

	addAll(t, a, api, append(append([]int64{}, aMain...), ok[20]))
	snapshot := func(c *http.Client) string {
		var out string
		for _, p := range []string{api + "/state", api + "/list", base + "/api/boards", base + "/brader"} {
			_, body := doJSON(t, c, "GET", p, nil)
			out += body
		}
		return out
	}
	before := snapshot(a)
	addAll(t, b, api, append(append([]int64{}, bMain...), ok[21]))
	bPrivate := newLeakChecker(t, srv, append(append([]int64{}, ok[10:18]...), ok[21]))
	aPrivate := newLeakChecker(t, srv, append(append([]int64{}, ok[0:8]...), ok[20]))
	bPrivate.sweep(a, base, boards, searchPath)
	aPrivate.sweep(b, base, boards, searchPath)
	if code, body := doJSON(t, b, "POST", api+"/list/lock", nil); code != 200 {
		t.Fatalf("B lock: %d %s", code, body)
	}
	if after := snapshot(a); after != before {
		t.Fatal("A's view changed when B filled and locked their list")
	}
	bPrivate.sweep(a, base, boards, searchPath)

	if code, body := doJSON(t, a, "POST", api+"/list/lock", nil); code != 200 {
		t.Fatalf("A lock: %d %s", code, body)
	}
	_, recon := doJSON(t, a, "GET", api+"/recon", nil)
	if !strings.Contains(recon, `"size":20`) || !strings.Contains(recon, fmt.Sprintf(`"tmdb_id":%d`, ok[8])) {
		t.Fatalf("recon %s", recon)
	}
	// After both locked: B's non-shared main films stay hidden.
	hiddenB := newLeakChecker(t, srv, ok[10:18])
	hiddenA := newLeakChecker(t, srv, ok[0:8])
	hiddenB.sweep(a, base, boards, searchPath)
	hiddenA.sweep(b, base, boards, searchPath)
}
