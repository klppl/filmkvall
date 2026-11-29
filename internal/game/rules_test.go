package game

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"filmkvall/internal/db"
)

const (
	gHorror = 27
	gComedy = 35
	gDrama  = 18
)

// setGenres overwrites the cached genre ids of films (the fixture caches
// every film as horror).
func (f *fixture) setGenres(t *testing.T, genres string, ids ...int64) {
	t.Helper()
	for _, id := range ids {
		mustExec(t, f.s.DB, `UPDATE movies SET genre_ids = ? WHERE tmdb_id = ?`, genres, id)
	}
}

func (f *fixture) board(t *testing.T, r Rules) int64 {
	t.Helper()
	id, err := f.s.CreateBoard(f.ctx, f.a, "Regler", r)
	if err != nil {
		t.Fatalf("create %+v: %v", r, err)
	}
	return id
}

// fullCycle plays a board of the given size: A main 1..m, B main overlapping
// by `shared` films, both submit distinct proposals, then every tile is
// scratched. It checks every size-dependent number along the way.
func fullCycle(t *testing.T, size int) {
	f := newFixture(t)
	bd := f.board(t, Rules{Size: size})
	m := int64(size / 2)
	shared := int64(2)
	f.fillOn(t, bd, f.a, append(rng(1, m), 290)...)
	f.fillOn(t, bd, f.b, append(rng(m-shared+1, 2*m-shared), 291)...)
	if err := f.s.Lock(f.ctx, bd, f.a); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Lock(f.ctx, bd, f.b); err != nil {
		t.Fatal(err)
	}
	st, _ := f.s.State(f.ctx, bd)
	if st.Phase != PhaseReconcile || st.Slots != int(shared) || st.Size != size || st.Main() != int(m) {
		t.Fatalf("size %d state %+v", size, st)
	}
	v, _ := f.s.Recon(f.ctx, bd, f.a)
	if fmt.Sprint(v.Candidates) != "[290]" {
		t.Fatalf("candidates beyond size/2: %v", v.Candidates)
	}
	proposeAllOn(t, f, bd, f.a, 281, 282)
	proposeAllOn(t, f, bd, f.b, 283, 284)
	tiles, err := f.s.Tiles(f.ctx, bd)
	if err != nil || len(tiles) != size {
		t.Fatalf("size %d: %d tiles, %v", size, len(tiles), err)
	}
	if n := f.count(t, `SELECT COUNT(DISTINCT tmdb_id) FROM board_tiles WHERE board_id = ?`, bd); n != size {
		t.Fatalf("distinct %d", n)
	}
	sum := func() BoardSummary {
		bs, _ := f.s.Boards(f.ctx, f.a)
		for _, b := range bs {
			if b.ID == bd {
				return b
			}
		}
		t.Fatal("board missing")
		return BoardSummary{}
	}
	id, _ := f.s.RandomHidden(f.ctx, bd)
	f.s.Reveal(f.ctx, bd, f.a, id)
	if got, want := sum().Status(), fmt.Sprintf("Pågår · 1 av %d skrapade", size); got != want {
		t.Fatalf("status %q want %q", got, want)
	}
	for {
		id, err := f.s.RandomHidden(f.ctx, bd)
		if err != nil {
			break
		}
		f.s.Reveal(f.ctx, bd, f.b, id)
	}
	if got := sum().Status(); got != "Klart" {
		t.Fatalf("status %q", got)
	}
}

func TestBoardSize10FullCycle(t *testing.T)  { fullCycle(t, 10) }
func TestBoardSize100FullCycle(t *testing.T) { fullCycle(t, 100) }

func TestBoardSizeLockThreshold(t *testing.T) {
	f := newFixture(t)
	bd := f.board(t, Rules{Size: 20})
	f.fillOn(t, bd, f.a, rng(1, 9)...)
	err := f.s.Lock(f.ctx, bd, f.a)
	if !errors.Is(err, ErrTooFew) || err.Error() != "Du behöver minst 10 filmer för att låsa listan." {
		t.Fatalf("lock with 9 of 10: %v", err)
	}
	f.fillOn(t, bd, f.a, 10)
	if err := f.s.Lock(f.ctx, bd, f.a); err != nil {
		t.Fatal(err)
	}
}

func TestBoardSizeValidation(t *testing.T) {
	f := newFixture(t)
	for _, n := range []int{-2, 8, 9, 11, 99, 101, 102} {
		if _, err := f.s.CreateBoard(f.ctx, f.a, "X", Rules{Size: n}); !errors.Is(err, ErrBoardSize) {
			t.Fatalf("size %d: %v", n, err)
		}
	}
	for _, n := range []int{10, 12, 50, 98, 100} {
		id := f.board(t, Rules{Size: n})
		if st, _ := f.s.State(f.ctx, id); st.Size != n {
			t.Fatalf("size %d stored as %d", n, st.Size)
		}
	}
	id := f.board(t, Rules{})
	if bd, _ := f.s.BoardFor(f.ctx, id, f.a); bd.Size != DefaultSize || bd.RulesText() != "50 filmer" {
		t.Fatalf("default: %+v %q", bd, bd.RulesText())
	}
}

func TestCreateRulesValidation(t *testing.T) {
	f := newFixture(t)
	cases := []struct {
		r    Rules
		want error
	}{
		{Rules{Size: 20, Quotas: []Quota{{gHorror, 6}, {gComedy, 5}}}, ErrQuotaSum},
		{Rules{Size: 20, Genres: []int{gHorror}, Quotas: []Quota{{gComedy, 2}}}, ErrQuotaGenre},
		{Rules{Genres: []int{12345}}, ErrBadGenre},
		{Rules{Quotas: []Quota{{12345, 1}}}, ErrBadGenre},
		{Rules{Quotas: []Quota{{gHorror, 0}}}, ErrBadQuota},
		{Rules{Quotas: []Quota{{gHorror, 2}, {gHorror, 3}}}, ErrBadQuota},
	}
	for _, c := range cases {
		if _, err := f.s.CreateBoard(f.ctx, f.a, "X", c.r); !errors.Is(err, c.want) {
			t.Fatalf("%+v: got %v want %v", c.r, err, c.want)
		}
	}
	// Exactly size/2 is fine; genres come back in catalogue order.
	id := f.board(t, Rules{Size: 20, Genres: []int{gHorror, gComedy}, Quotas: []Quota{{gHorror, 5}, {gComedy, 5}}})
	bd, _ := f.s.BoardFor(f.ctx, id, f.b)
	if got := bd.RulesText(); got != "20 filmer · Komedi, Skräck · minst 5 Skräck, minst 5 Komedi" {
		t.Fatalf("rules text %q", got)
	}
}

func TestGenreLockOnEveryEntryPath(t *testing.T) {
	f := newFixture(t)
	// 1..300 are horror. Comedy: 101-160; horror+comedy: 161-170; no genres: 171.
	f.setGenres(t, "[35]", rng(101, 160)...)
	f.setGenres(t, "[27,35]", rng(161, 170)...)
	f.setGenres(t, "[]", 171)
	bd := f.board(t, Rules{Size: 10, Genres: []int{gComedy}})

	// List add.
	if err := f.s.Add(f.ctx, bd, f.a, 1); !errors.Is(err, ErrGenre) || err.Error() != "Passar inte brädets tema." {
		t.Fatalf("horror film on a comedy board: %v", err)
	}
	if err := f.s.Add(f.ctx, bd, f.a, 171); !errors.Is(err, ErrGenre) {
		t.Fatalf("film without genres must not slip through: %v", err)
	}
	if err := f.s.Add(f.ctx, bd, f.a, 161); err != nil {
		t.Fatalf("one matching genre is enough: %v", err)
	}
	f.fillOn(t, bd, f.a, 101, 102, 103, 104, 150)
	f.fillOn(t, bd, f.b, 161, 105, 106, 107, 108, 151)
	f.s.Lock(f.ctx, bd, f.a)
	if err := f.s.Lock(f.ctx, bd, f.b); err != nil {
		t.Fatal(err)
	}
	// Recon proposals: one shared film (161) -> one slot.
	if err := f.s.Propose(f.ctx, bd, f.a, 0, 2); !errors.Is(err, ErrGenre) {
		t.Fatalf("proposal outside the theme: %v", err)
	}
	if err := f.s.Propose(f.ctx, bd, f.a, 0, 171); !errors.Is(err, ErrGenre) {
		t.Fatalf("proposal without genres: %v", err)
	}
	proposeAllOn(t, f, bd, f.a, 120)
	proposeAllOn(t, f, bd, f.b, 121)
	if st, _ := f.s.State(f.ctx, bd); st.Phase != PhaseBoard {
		t.Fatal("board should be built")
	}
	// Bubblare.
	if err := f.s.AddBubblare(f.ctx, bd, f.a, 3); !errors.Is(err, ErrGenre) {
		t.Fatalf("bubblare outside the theme: %v", err)
	}
	if err := f.s.AddBubblare(f.ctx, bd, f.a, 130); err != nil {
		t.Fatal(err)
	}
	// Swaps only take films from the pool, which all passed the lock.
	pool, _ := f.s.Pool(f.ctx, bd)
	for _, id := range pool {
		gs, _ := filmGenres(f.ctx, f.s.DB, id)
		if !Allowed([]int{gComedy}, gs) {
			t.Fatalf("pool film %d outside the theme", id)
		}
	}
	tile, _ := f.s.RandomHidden(f.ctx, bd)
	f.s.Reveal(f.ctx, bd, f.a, tile)
	if _, err := f.s.Swap(f.ctx, bd, f.a, tile, 4); !errors.Is(err, ErrNotFound) {
		t.Fatalf("swap to a film outside the pool: %v", err)
	}
	// Other boards are unaffected by this lock.
	if err := f.s.Add(f.ctx, f.bd, f.a, 1); err != nil {
		t.Fatal(err)
	}
}

func TestQuotasAtLock(t *testing.T) {
	f := newFixture(t)
	// 1..300 horror. Comedy: 101-110. Horror+comedy: 161-162. Drama: 201-210.
	f.setGenres(t, "[35]", rng(101, 110)...)
	f.setGenres(t, "[27,35]", 161, 162)
	f.setGenres(t, "[18]", rng(201, 210)...)
	bd := f.board(t, Rules{Size: 10, Quotas: []Quota{{gHorror, 2}, {gComedy, 2}}})

	// Main = 5. A: drama x4 + horror 1; comedy only below the line.
	f.fillOn(t, bd, f.a, 201, 202, 203, 204, 1, 101, 102)
	qs, _ := f.s.QuotaProgress(f.ctx, bd, f.a)
	if fmt.Sprint(qs) != "[{{27 2} Skräck 1} {{35 2} Komedi 0}]" {
		t.Fatalf("progress %v", qs)
	}
	err := f.s.Lock(f.ctx, bd, f.a)
	if !errors.Is(err, ErrQuota) || err.Error() != "Din huvudlista behöver minst 2 Skräck (du har 1) och minst 2 Komedi (du har 0)." {
		t.Fatalf("lock: %v", err)
	}
	// B's list is measured separately and never shows up in A's numbers.
	f.fillOn(t, bd, f.b, 161, 162, 2, 3, 4)
	if qa, _ := f.s.QuotaProgress(f.ctx, bd, f.a); qa[1].Have != 0 {
		t.Fatalf("B's films counted for A: %v", qa)
	}
	// Two horror+comedy films count toward both quotas.
	qb, _ := f.s.QuotaProgress(f.ctx, bd, f.b)
	if qb[0].Have != 5 || qb[1].Have != 2 {
		t.Fatalf("multi-genre counting: %v", qb)
	}
	if err := f.s.Lock(f.ctx, bd, f.b); err != nil {
		t.Fatal(err)
	}
	// A moves two comedies into the main list (drama drops below the line).
	if err := f.s.Reorder(f.ctx, bd, f.a, []int64{201, 1, 101, 102, 2, 202, 203, 204}); err == nil {
		t.Fatal("order must be a permutation of the list")
	}
	f.fillOn(t, bd, f.a, 2)
	if err := f.s.Reorder(f.ctx, bd, f.a, []int64{201, 1, 101, 102, 2, 202, 203, 204}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Lock(f.ctx, bd, f.a); err != nil {
		t.Fatalf("quotas met: %v", err)
	}
	if st, _ := f.s.State(f.ctx, bd); st.Phase != PhaseReconcile && st.Phase != PhaseBoard {
		t.Fatalf("phase %v", st.Phase)
	}
}

func TestMigratedBoardHasNoRules(t *testing.T) {
	d, a, _ := oldDB(t)
	mustExec(t, d, `INSERT INTO list_items(user_id, tmdb_id, position) VALUES (?, 1, 0)`, a)
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	s := New(d)
	bd, err := s.BoardFor(t.Context(), 1, a)
	if err != nil || bd.Size != 50 || bd.Main() != 25 || len(bd.Genres) != 0 || len(bd.Quotas) != 0 {
		t.Fatalf("migrated board: %+v %v", bd, err)
	}
	if !strings.HasPrefix(bd.RulesText(), "50 filmer") {
		t.Fatal(bd.RulesText())
	}
}
