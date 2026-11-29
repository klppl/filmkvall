package game

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"filmkvall/internal/auth"
	"filmkvall/internal/db"
	"filmkvall/internal/movies"
)

// oldDB builds a database at the schema before boards (migrations up to 0006)
// with both users and 300 cached films, and returns it with the user ids.
func oldDB(t *testing.T) (*sql.DB, int64, int64) {
	t.Helper()
	d, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { d.Close() })
	if err := db.MigrateTo(d, 6); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	as := auth.NewStore(d)
	if err := as.EnsureUsers(ctx, "Alexander", "Malin"); err != nil {
		t.Fatal(err)
	}
	for id := int64(1); id <= 300; id++ {
		if err := movies.UpsertBasic(ctx, d, movies.Movie{TMDBID: id, Title: fmt.Sprintf("Film %d", id)}); err != nil {
			t.Fatal(err)
		}
	}
	ua, _ := as.UserBySlot(ctx, 1)
	ub, _ := as.UserBySlot(ctx, 2)
	return d, ua.ID, ub.ID
}

func mustExec(t *testing.T, d *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := d.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// A real game stopped mid-reconciliation: both locked, 5 shared films, A has
// proposed and submitted, B has not. After the migration B can finish it.
func TestMigrationMidReconcileIntoBoard1(t *testing.T) {
	d, a, b := oldDB(t)
	for i, id := range append(rng(1, 25), 101, 102) {
		mustExec(t, d, `INSERT INTO list_items(user_id, tmdb_id, position) VALUES (?, ?, ?)`, a, id, i)
	}
	for i, id := range append(rng(21, 45), 103) {
		mustExec(t, d, `INSERT INTO list_items(user_id, tmdb_id, position) VALUES (?, ?, ?)`, b, id, i)
	}
	mustExec(t, d, `UPDATE users SET locked_at = datetime('now')`)
	for id := int64(1); id <= 45; id++ {
		mask := 1
		if id > 25 {
			mask = 2
		}
		if id >= 21 && id <= 25 {
			mask = 3
		}
		mustExec(t, d, `INSERT INTO pot(tmdb_id, chosen_by, source) VALUES (?, ?, 'main')`, id, mask)
	}
	mustExec(t, d, `UPDATE game SET phase = 'reconcile', slots = 5, round = 1, started_at = datetime('now') WHERE id = 1`)
	for sl := 0; sl < 5; sl++ {
		mustExec(t, d, `INSERT INTO recon_slots(slot) VALUES (?)`, sl)
		mustExec(t, d, `INSERT INTO proposals(user_id, slot, tmdb_id) VALUES (?, ?, ?)`, a, sl, 150+sl)
	}
	mustExec(t, d, `INSERT INTO recon_submitted(user_id) VALUES (?)`, a)

	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	s := New(d)
	s.Rand = &seqRand{}
	ctx := context.Background()
	bd, err := s.BoardFor(ctx, 1, a)
	if err != nil || bd.Name != "Vårt bräde" || bd.Phase != PhaseReconcile || bd.Slots != 5 || bd.Round != 1 {
		t.Fatalf("board 1: %+v %v", bd, err)
	}
	if _, err := s.BoardFor(ctx, 1, b); err != nil {
		t.Fatal("B must be a member of board 1")
	}
	for _, u := range []int64{a, b} {
		if l, err := s.Locked(ctx, 1, u); err != nil || !l {
			t.Fatalf("lock state not carried over for %d: %v", u, err)
		}
	}
	if l, _ := s.List(ctx, 1, a); len(l) != 27 || l[0] != 1 || l[26] != 102 {
		t.Fatalf("A list: %v", l)
	}
	va, err := s.Recon(ctx, 1, a)
	if err != nil || !va.Submitted || len(va.Mine) != 5 || len(va.Shared) != 5 || fmt.Sprint(va.Candidates) != "[101 102]" {
		t.Fatalf("A recon: %+v %v", va, err)
	}
	vb, _ := s.Recon(ctx, 1, b)
	if vb.Submitted || len(vb.Mine) != 0 {
		t.Fatalf("B recon: %+v", vb)
	}
	f := &fixture{s: s, a: a, b: b, bd: 1, ctx: ctx}
	proposeAll(t, f, b, 160, 161, 162, 163, 164)
	if st, _ := s.State(ctx, 1); st.Phase != PhaseBoard {
		t.Fatalf("phase after B submits: %v", st.Phase)
	}
	if n := f.count(t, `SELECT COUNT(DISTINCT tmdb_id) FROM board_tiles WHERE board_id = 1`); n != 50 {
		t.Fatalf("tiles %d", n)
	}
	// New boards get fresh ids and do not collide with board 1.
	id2, err := s.CreateBoard(ctx, a, "Nästa", Rules{})
	if err != nil || id2 == 1 {
		t.Fatalf("create: %d %v", id2, err)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM sqlite_master WHERE name IN ('game', 'old_pot', 'old_list_items')`); n != 0 {
		t.Fatal("old tables left behind")
	}
}

// A game in the board phase with reveals, a bubblare pool, tonight's film and
// a swap is carried over with tile ids intact.
func TestMigrationBoardPhaseIntoBoard1(t *testing.T) {
	d, a, b := oldDB(t)
	mustExec(t, d, `UPDATE users SET locked_at = datetime('now')`)
	mustExec(t, d, `UPDATE game SET phase = 'board', slots = 0, round = 1 WHERE id = 1`)
	for i := int64(1); i <= 50; i++ {
		mustExec(t, d, `INSERT INTO pot(tmdb_id, chosen_by, source) VALUES (?, 1, 'main')`, i)
		mustExec(t, d, `INSERT INTO board_tiles(id, position, tmdb_id) VALUES (?, ?, ?)`, fmt.Sprintf("tile%02d", i), i-1, i)
	}
	mustExec(t, d, `UPDATE board_tiles SET revealed_at = datetime('now'), revealed_by = ? WHERE id IN ('tile01', 'tile02')`, a)
	mustExec(t, d, `INSERT INTO bubblare(tmdb_id, source) VALUES (201, 'draw'), (202, 'candidate')`)
	mustExec(t, d, `INSERT INTO tonight(tmdb_id, source, user_id) VALUES (2, 'board', ?)`, a)
	mustExec(t, d, `INSERT INTO swaps(rejected, chosen, user_id) VALUES (3, 203, ?)`, b)
	mustExec(t, d, `INSERT INTO draws(round, slot, tmdb_1, tmdb_2, winner, outcome) VALUES (1, 0, 40, 41, 40, 'draw')`)
	mustExec(t, d, `INSERT INTO seen(tmdb_id, user_id) VALUES (1, ?)`, a)

	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	s := New(d)
	ctx := context.Background()
	tiles, err := s.Tiles(ctx, 1)
	if err != nil || len(tiles) != 50 || tiles[0].ID != "tile01" || !tiles[0].Revealed || tiles[2].Revealed {
		t.Fatalf("tiles: %v %v", len(tiles), err)
	}
	if film, err := s.RevealedFilm(ctx, 1, "tile02"); err != nil || film != 2 {
		t.Fatalf("revealed film: %d %v", film, err)
	}
	if pool, _ := s.Pool(ctx, 1); fmt.Sprint(pool) != "[201 202]" {
		t.Fatalf("pool %v", pool)
	}
	if tn, ok, _ := s.Tonight(ctx, 1); !ok || tn.TMDBID != 2 {
		t.Fatalf("tonight %+v", tn)
	}
	if sw, _ := s.Swaps(ctx, 1); len(sw) != 1 || sw[0].Chosen != 203 || sw[0].BoardName != "Vårt bräde" {
		t.Fatalf("swaps %+v", sw)
	}
	if v, _ := s.Recon(ctx, 1, b); len(v.Draws) != 1 || v.Draws[0].Winner != 40 {
		t.Fatalf("draws %+v", v.Draws)
	}
	if list, _ := s.Seen(ctx, b); len(list) != 1 {
		t.Fatal("seen films are global and must survive")
	}
	// The board still plays: swap the revealed tonight film for a bubblare.
	if y, err := s.Swap(ctx, 1, a, "tile02", 202); err != nil || y != 202 {
		t.Fatalf("swap after migration: %d %v", y, err)
	}
	bs, _ := s.Boards(ctx, a)
	if len(bs) != 1 || bs[0].Status() != "Pågår · 1 av 50 skrapade" {
		t.Fatalf("status %+v", bs)
	}
}

func TestFreshDatabaseHasNoBoards(t *testing.T) {
	f := newFixture(t) // users are created after migrations, as in main
	if n := f.count(t, `SELECT COUNT(*) FROM boards WHERE id <> ?`, f.bd); n != 0 {
		t.Fatalf("fresh database should start without boards, got %d", n)
	}
}

func TestCreateBoardName(t *testing.T) {
	f := newFixture(t)
	for _, bad := range []string{"", "   ", strings.Repeat("å", MaxBoardName+1)} {
		if _, err := f.s.CreateBoard(f.ctx, f.a, bad, Rules{}); !errors.Is(err, ErrBoardName) {
			t.Fatalf("name %q: %v", bad, err)
		}
	}
	id, err := f.s.CreateBoard(f.ctx, f.b, "  Med   vänner ", Rules{})
	if err != nil {
		t.Fatal(err)
	}
	bd, err := f.s.BoardFor(f.ctx, id, f.a)
	if err != nil || bd.Name != "Med vänner" || bd.CreatedBy != f.b || bd.Phase != PhaseCollect {
		t.Fatalf("%+v %v", bd, err)
	}
}

func TestTwoBoardsProgressIndependently(t *testing.T) {
	f := setupRecon(t) // board 1 in reconcile
	b2, err := f.s.CreateBoard(f.ctx, f.b, "Med vänner", Rules{})
	if err != nil {
		t.Fatal(err)
	}
	// Same films on board 2 are fine; lists and locks are per board.
	f.fillOn(t, b2, f.a, rng(1, 25)...)
	if l, _ := f.s.List(f.ctx, b2, f.a); len(l) != 25 {
		t.Fatalf("board 2 list %d", len(l))
	}
	if l, _ := f.s.Locked(f.ctx, b2, f.a); l {
		t.Fatal("lock on board 1 leaked to board 2")
	}
	if err := f.s.Lock(f.ctx, b2, f.a); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.s.State(f.ctx, b2); st.Phase != PhaseCollect {
		t.Fatal("one lock on board 2 must not start its reconciliation")
	}
	// Finish board 1 while board 2 waits.
	proposeAll(t, f, f.a, 150, 151, 152, 153, 154)
	proposeAll(t, f, f.b, 160, 161, 162, 163, 164)
	if st, _ := f.s.State(f.ctx, f.bd); st.Phase != PhaseBoard {
		t.Fatal("board 1 should be on the board phase")
	}
	if st, _ := f.s.State(f.ctx, b2); st.Phase != PhaseCollect {
		t.Fatal("board 2 must still be collecting")
	}
	// Board 2: no overlap, built directly.
	f.fillOn(t, b2, f.b, rng(26, 50)...)
	if err := f.s.Lock(f.ctx, b2, f.b); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.s.State(f.ctx, b2); st.Phase != PhaseBoard {
		t.Fatal("board 2 should be built")
	}
	if n := f.count(t, `SELECT COUNT(*) FROM board_tiles WHERE board_id = ?`, b2); n != 50 {
		t.Fatalf("board 2 tiles %d", n)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM board_tiles WHERE board_id = ?`, f.bd); n != 50 {
		t.Fatalf("board 1 tiles %d", n)
	}
	// Both boards share films 1-25 on their tiles; reveal on one only.
	id1, _ := f.s.RandomHidden(f.ctx, f.bd)
	film, _ := f.s.Reveal(f.ctx, f.bd, f.a, id1)
	if n := f.count(t, `SELECT COUNT(*) FROM board_tiles WHERE board_id = ? AND revealed_at IS NOT NULL`, b2); n != 0 {
		t.Fatalf("reveal on board 1 touched board 2 (film %d)", film)
	}
	if _, ok, _ := f.s.Tonight(f.ctx, b2); ok {
		t.Fatal("tonight is per board")
	}
}

func TestCrossBoardIsolation(t *testing.T) {
	f := boardFixture(t) // board 1 on the board phase
	b2, _ := f.s.CreateBoard(f.ctx, f.a, "Andra", Rules{})
	// Board 2 in reconcile with proposals.
	f.fillOn(t, b2, f.a, append(rng(201, 225), 290)...)
	f.fillOn(t, b2, f.b, rng(221, 245)...)
	f.s.Lock(f.ctx, b2, f.a)
	f.s.Lock(f.ctx, b2, f.b)
	if st, _ := f.s.State(f.ctx, b2); st.Phase != PhaseReconcile || st.Slots != 5 {
		t.Fatalf("board 2 state %+v", st)
	}
	if err := f.s.Propose(f.ctx, b2, f.b, 0, 290); err != nil {
		t.Fatal(err)
	}

	// Lists: board 1 lists are not on board 2 and vice versa.
	l1, _ := f.s.List(f.ctx, f.bd, f.a)
	l2, _ := f.s.List(f.ctx, b2, f.a)
	if l1[0] == l2[0] || len(l2) != 26 {
		t.Fatalf("lists mixed: %v / %v", l1[:3], l2[:3])
	}
	// Proposals: B's proposal on board 2 is not visible on board 1 or to A.
	if v, _ := f.s.Recon(f.ctx, f.bd, f.b); len(v.Mine) != 0 || len(v.OpenSlots) != 0 {
		t.Fatalf("board 2 proposals visible on board 1: %+v", v)
	}
	if v, _ := f.s.Recon(f.ctx, b2, f.a); len(v.Mine) != 0 {
		t.Fatal("B's hidden proposal visible to A")
	}
	// A film in board 1's pot can still be proposed on board 2.
	if err := f.s.Propose(f.ctx, b2, f.a, 0, 150); err != nil {
		t.Fatalf("board 1 pot must not block board 2: %v", err)
	}
	// Board 1 has no slots; proposing there fails without touching board 2.
	if err := f.s.Propose(f.ctx, f.bd, f.a, 1, 291); !errors.Is(err, ErrWrongPhase) {
		t.Fatalf("propose on board 1: %v", err)
	}

	// Tiles of board 1 cannot be used through board 2.
	tile, _ := f.s.RandomHidden(f.ctx, f.bd)
	if _, err := f.s.RevealedFilm(f.ctx, b2, tile); !errors.Is(err, ErrNotFound) {
		t.Fatalf("board 1 tile readable via board 2: %v", err)
	}
	if _, err := f.s.Reveal(f.ctx, b2, f.a, tile); !errors.Is(err, ErrWrongPhase) {
		t.Fatalf("reveal via board 2 (reconcile): %v", err)
	}
	if _, err := f.s.Pool(f.ctx, b2); !errors.Is(err, ErrWrongPhase) {
		t.Fatalf("board 2 pool before its board: %v", err)
	}
	// Move board 2 to the board phase too, then try again.
	proposeAllOn(t, f, b2, f.b, 290, 291, 292, 293, 294)
	if err := f.s.Submit(f.ctx, b2, f.a); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("A has only one proposal: %v", err)
	}
	for i, id := range []int64{295, 296, 297, 298} {
		if err := f.s.Propose(f.ctx, b2, f.a, i+1, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.s.Submit(f.ctx, b2, f.a); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.s.State(f.ctx, b2); st.Phase != PhaseBoard {
		t.Fatal("board 2 should be built")
	}
	if _, err := f.s.Reveal(f.ctx, b2, f.a, tile); !errors.Is(err, ErrNotFound) {
		t.Fatalf("board 1 tile revealed via board 2: %v", err)
	}
	if _, err := f.s.Swap(f.ctx, b2, f.a, tile, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("board 1 tile swapped via board 2: %v", err)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM board_tiles WHERE id = ? AND revealed_at IS NULL`, tile); n != 1 {
		t.Fatal("board 1 tile changed")
	}
	// Pools are separate: board 1's bubblare are not on board 2.
	p1, _ := f.s.Pool(f.ctx, f.bd)
	p2, _ := f.s.Pool(f.ctx, b2)
	for _, x := range p1 {
		for _, y := range p2 {
			if x == y {
				t.Fatalf("pool film %d on both boards", x)
			}
		}
	}
	if err := f.s.AddBubblare(f.ctx, b2, f.a, p1[0]); err != nil {
		t.Fatalf("board 1 bubblare should be addable on board 2: %v", err)
	}
	// Swap logs are per board.
	t1, _ := f.s.RandomHidden(f.ctx, f.bd)
	f.s.Reveal(f.ctx, f.bd, f.a, t1)
	if _, err := f.s.Swap(f.ctx, f.bd, f.a, t1, 0); err != nil {
		t.Fatal(err)
	}
	if sw, _ := f.s.Swaps(f.ctx, b2); len(sw) != 0 {
		t.Fatal("board 1 swap in board 2 log")
	}
	if sw, _ := f.s.AllSwaps(f.ctx, f.b); len(sw) != 1 {
		t.Fatal("AllSwaps should include member boards")
	}
}

func TestMembershipRequired(t *testing.T) {
	f := newFixture(t)
	b2, _ := f.s.CreateBoard(f.ctx, f.a, "Bara A", Rules{})
	mustExec(t, f.s.DB, `DELETE FROM board_members WHERE board_id = ? AND user_id = ?`, b2, f.b)

	if _, err := f.s.BoardFor(f.ctx, b2, f.b); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-member BoardFor: %v", err)
	}
	if _, err := f.s.BoardFor(f.ctx, 9999, f.a); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown board: %v", err)
	}
	for name, err := range map[string]error{
		"add":    f.s.Add(f.ctx, b2, f.b, 1),
		"remove": f.s.Remove(f.ctx, b2, f.b, 1),
		"order":  f.s.Reorder(f.ctx, b2, f.b, nil),
		"lock":   f.s.Lock(f.ctx, b2, f.b),
		"submit": f.s.Submit(f.ctx, b2, f.b),
		"prop":   f.s.Propose(f.ctx, b2, f.b, 0, 1),
		"bubbl":  f.s.AddBubblare(f.ctx, b2, f.b, 1),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s by non-member: %v", name, err)
		}
	}
	if _, err := f.s.Recon(f.ctx, b2, f.b); !errors.Is(err, ErrNotFound) {
		t.Fatalf("recon by non-member: %v", err)
	}
	if bs, _ := f.s.Boards(f.ctx, f.b); len(bs) != 1 || bs[0].ID != f.bd {
		t.Fatalf("B's boards: %+v", bs)
	}
	if bs, _ := f.s.Boards(f.ctx, f.a); len(bs) != 2 || bs[0].ID != b2 {
		t.Fatalf("A's boards, newest first: %+v", bs)
	}
}

func TestBoardStatus(t *testing.T) {
	cases := []struct {
		s    BoardSummary
		want string
		done bool
	}{
		{BoardSummary{Board: Board{State: State{Phase: PhaseCollect}}}, "Samlar", false},
		{BoardSummary{Board: Board{State: State{Phase: PhaseCollect}}, Locked: true}, "Samlar", false},
		{BoardSummary{Board: Board{State: State{Phase: PhaseReconcile}}}, "Lottning", false},
		{BoardSummary{Board: Board{State: State{Phase: PhaseBoard}}, Revealed: 0, Total: 50}, "Pågår · 0 av 50 skrapade", false},
		{BoardSummary{Board: Board{State: State{Phase: PhaseBoard}}, Revealed: 12, Total: 50}, "Pågår · 12 av 50 skrapade", false},
		{BoardSummary{Board: Board{State: State{Phase: PhaseBoard}}, Revealed: 50, Total: 50}, "Klart", true},
	}
	for _, c := range cases {
		if got := c.s.Status(); got != c.want || c.s.Done() != c.done {
			t.Fatalf("%+v: %q done=%v", c.s, got, c.s.Done())
		}
	}

	f := boardFixture(t)
	b2, _ := f.s.CreateBoard(f.ctx, f.a, "Ny", Rules{})
	f.s.Add(f.ctx, b2, f.b, 1)
	cur, ok, _ := f.s.CurrentBoard(f.ctx, f.a)
	if !ok || cur.ID != b2 {
		t.Fatalf("current should be the newest unfinished board, got %+v", cur)
	}
	byID := func(uid int64) map[int64]BoardSummary {
		bs, err := f.s.Boards(f.ctx, uid)
		if err != nil {
			t.Fatal(err)
		}
		m := map[int64]BoardSummary{}
		for _, b := range bs {
			m[b.ID] = b
		}
		return m
	}
	if m := byID(f.a); m[b2].Status() != "Samlar" || m[b2].Locked || m[f.bd].Status() != "Pågår · 0 av 50 skrapade" {
		t.Fatalf("statuses %+v", m)
	}
	for i := 0; i < 12; i++ {
		id, _ := f.s.RandomHidden(f.ctx, f.bd)
		f.s.Reveal(f.ctx, f.bd, f.b, id)
	}
	if got := byID(f.b)[f.bd].Status(); got != "Pågår · 12 av 50 skrapade" {
		t.Fatalf("got %q", got)
	}
	// Locked is the caller's own state only.
	f.fillOn(t, b2, f.a, rng(1, 25)...)
	f.s.Lock(f.ctx, b2, f.a)
	if !byID(f.a)[b2].Locked || byID(f.b)[b2].Locked {
		t.Fatal("Locked must be per caller")
	}
	for {
		id, err := f.s.RandomHidden(f.ctx, f.bd)
		if err != nil {
			break
		}
		f.s.Reveal(f.ctx, f.bd, f.a, id)
	}
	if got := byID(f.a)[f.bd].Status(); got != "Klart" {
		t.Fatalf("got %q", got)
	}
	// With no unfinished board left for A, current falls back to the newest.
	mustExec(t, f.s.DB, `DELETE FROM board_members WHERE board_id = ?`, b2)
	if cur, ok, _ := f.s.CurrentBoard(f.ctx, f.a); !ok || cur.ID != f.bd {
		t.Fatalf("fallback current: %+v", cur)
	}
}
