package game

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"testing"

	"filmkvall/internal/db"
	"filmkvall/internal/movies"
)

// seqRand returns queued values, then 0.
type seqRand struct{ vals []int }

func (r *seqRand) Intn(n int) int {
	if len(r.vals) == 0 {
		return 0
	}
	v := r.vals[0]
	r.vals = r.vals[1:]
	return v % n
}

type fixture struct {
	s    *Service
	a, b int64 // user ids: a creates the test board (position 1), b joins it
	bd   int64 // the board under test
	ctx  context.Context
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	ctx := context.Background()
	a, b := mkUsers(t, d)
	for id := int64(1); id <= 300; id++ {
		if err := movies.UpsertBasic(ctx, d, movies.Movie{TMDBID: id, Title: fmt.Sprintf("Film %d", id), GenreIDs: []int{27}}); err != nil {
			t.Fatal(err)
		}
	}
	s := New(d)
	s.Rand = &seqRand{}
	f := &fixture{s: s, a: a, b: b, ctx: ctx}
	f.bd = f.pair(t, a, "Testbrädet", Rules{})
	return f
}

// mkUsers creates the accounts alex (Alexander) and malin (Malin).
func mkUsers(t *testing.T, d *sql.DB) (int64, int64) {
	t.Helper()
	var ids [2]int64
	for i, n := range [][2]string{{"alex", "Alexander"}, {"malin", "Malin"}} {
		if err := d.QueryRow(`INSERT INTO users(username, name) VALUES (?, ?) RETURNING id`, n[0], n[1]).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	return ids[0], ids[1]
}

// pair creates a board by creator and lets the other fixture user accept
// its invite, so both are members.
func (f *fixture) pair(t *testing.T, creator int64, name string, r Rules) int64 {
	t.Helper()
	id, err := f.s.CreateBoard(f.ctx, creator, name, r)
	if err != nil {
		t.Fatalf("create %q %+v: %v", name, r, err)
	}
	other := f.b
	if creator == f.b {
		other = f.a
	}
	f.join(t, id, creator, other)
	return id
}

// join accepts board's invite (created by creator) as uid.
func (f *fixture) join(t *testing.T, board, creator, uid int64) {
	t.Helper()
	tok, ok, err := f.s.Invite(f.ctx, board, creator)
	if err != nil || !ok {
		t.Fatalf("invite for %d: %v %v", board, ok, err)
	}
	if got, err := f.s.AcceptInvite(f.ctx, tok, uid); err != nil || got != board {
		t.Fatalf("accept: %d %v", got, err)
	}
}

func (f *fixture) fill(t *testing.T, uid int64, ids ...int64) {
	t.Helper()
	f.fillOn(t, f.bd, uid, ids...)
}

func (f *fixture) fillOn(t *testing.T, board, uid int64, ids ...int64) {
	t.Helper()
	for _, id := range ids {
		if err := f.s.Add(f.ctx, board, uid, id); err != nil {
			t.Fatalf("add %d: %v", id, err)
		}
	}
}

func rng(from, to int64) []int64 {
	var out []int64
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	return out
}

func (f *fixture) phase(t *testing.T) State {
	st, err := f.s.State(f.ctx, f.bd)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func (f *fixture) count(t *testing.T, q string, args ...any) int {
	var n int
	if err := f.s.DB.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestListRulesAndLock(t *testing.T) {
	f := newFixture(t)
	f.fill(t, f.a, rng(1, 24)...)
	if err := f.s.Add(f.ctx, f.bd, f.a, 3); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("dup: %v", err)
	}
	if err := f.s.Lock(f.ctx, f.bd, f.a); !errors.Is(err, ErrTooFew) {
		t.Fatalf("lock with 24: %v", err)
	}
	f.fill(t, f.a, 25, 26)
	// Reorder: move 26 to the top.
	order := append([]int64{26}, rng(1, 25)...)
	if err := f.s.Reorder(f.ctx, f.bd, f.a, order); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Reorder(f.ctx, f.bd, f.a, rng(1, 26)[:25]); !errors.Is(err, ErrBadOrder) {
		t.Fatalf("bad order accepted: %v", err)
	}
	l, _ := f.s.List(f.ctx, f.bd, f.a)
	if l[0] != 26 || len(l) != 26 {
		t.Fatalf("order: %v", l)
	}
	if err := f.s.Remove(f.ctx, f.bd, f.a, 1); err != nil {
		t.Fatal(err)
	}
	f.fill(t, f.a, 1)
	if err := f.s.Lock(f.ctx, f.bd, f.a); err != nil {
		t.Fatal(err)
	}
	if f.phase(t).Phase != PhaseCollect {
		t.Fatal("one lock must not start reconciliation")
	}
	for _, err := range []error{f.s.Add(f.ctx, f.bd, f.a, 99), f.s.Remove(f.ctx, f.bd, f.a, 2), f.s.Reorder(f.ctx, f.bd, f.a, l), f.s.Lock(f.ctx, f.bd, f.a)} {
		if !errors.Is(err, ErrLocked) {
			t.Fatalf("locked list modified: %v", err)
		}
	}
	// The other list is unaffected and separate.
	if l, _ := f.s.List(f.ctx, f.bd, f.b); len(l) != 0 {
		t.Fatal("lists must be per user")
	}
}

// setupRecon: A main = 1..25 (+ candidates 101..103), B main = 21..45
// (+ candidates 103, 104, 201). Shared = 21..25 -> 5 slots.
func setupRecon(t *testing.T) *fixture {
	f := newFixture(t)
	f.fill(t, f.a, append(rng(1, 25), 101, 102, 103)...)
	f.fill(t, f.b, append(rng(21, 45), 103, 104, 201)...)
	if err := f.s.Lock(f.ctx, f.bd, f.a); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Lock(f.ctx, f.bd, f.b); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestReconOverlaps(t *testing.T) {
	f := setupRecon(t)
	st := f.phase(t)
	if st.Phase != PhaseReconcile || st.Slots != 5 || st.Round != 1 {
		t.Fatalf("state %+v", st)
	}
	v, err := f.s.Recon(f.ctx, f.bd, f.a)
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(v.Shared, func(i, j int) bool { return v.Shared[i] < v.Shared[j] })
	if fmt.Sprint(v.Shared) != "[21 22 23 24 25]" || len(v.OpenSlots) != 5 {
		t.Fatalf("shared %v open %v", v.Shared, v.OpenSlots)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM pot`); n != 45 {
		t.Fatalf("pot %d, want 45 distinct", n)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM pot WHERE chosen_by = 3`); n != 5 {
		t.Fatalf("shared counted %d", n)
	}
	if fmt.Sprint(v.Candidates) != "[101 102 103]" {
		t.Fatalf("candidates %v", v.Candidates)
	}
}

func TestNoOverlapBuildsBoardDirectly(t *testing.T) {
	f := newFixture(t)
	f.fill(t, f.a, rng(1, 25)...)
	f.fill(t, f.b, rng(26, 50)...)
	f.s.Lock(f.ctx, f.bd, f.a)
	if err := f.s.Lock(f.ctx, f.bd, f.b); err != nil {
		t.Fatal(err)
	}
	if f.phase(t).Phase != PhaseBoard || f.count(t, `SELECT COUNT(*) FROM board_tiles`) != 50 {
		t.Fatal("board should be built when there is no overlap")
	}
}

func TestProposalAlreadyInPot(t *testing.T) {
	f := setupRecon(t)
	// 40 is in B's main list; A must get the anonymous message.
	err := f.s.Propose(f.ctx, f.bd, f.a, 0, 40)
	if !errors.Is(err, ErrInPot) || err.Error() != "Den finns redan i potten." {
		t.Fatalf("want ErrInPot, got %v", err)
	}
	// Own main list too, and shared films.
	if err := f.s.Propose(f.ctx, f.bd, f.a, 0, 5); !errors.Is(err, ErrInPot) {
		t.Fatal(err)
	}
	if err := f.s.Propose(f.ctx, f.bd, f.b, 0, 22); !errors.Is(err, ErrInPot) {
		t.Fatal(err)
	}
	// Own duplicate across slots.
	if err := f.s.Propose(f.ctx, f.bd, f.a, 0, 101); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Propose(f.ctx, f.bd, f.a, 1, 101); !errors.Is(err, ErrOwnDup) {
		t.Fatalf("own dup: %v", err)
	}
	// Changing the same slot is fine.
	if err := f.s.Propose(f.ctx, f.bd, f.a, 0, 102); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Submit(f.ctx, f.bd, f.a); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("incomplete submit: %v", err)
	}
}

func proposeAll(t *testing.T, f *fixture, uid int64, ids ...int64) {
	t.Helper()
	proposeAllOn(t, f, f.bd, uid, ids...)
}

func proposeAllOn(t *testing.T, f *fixture, board, uid int64, ids ...int64) {
	t.Helper()
	for i, id := range ids {
		if err := f.s.Propose(f.ctx, board, uid, i, id); err != nil {
			t.Fatalf("propose slot %d=%d: %v", i, id, err)
		}
	}
	if err := f.s.Submit(f.ctx, board, uid); err != nil {
		t.Fatalf("submit: %v", err)
	}
}

func TestProposalsHiddenUntilBothSubmitted(t *testing.T) {
	f := setupRecon(t)
	proposeAll(t, f, f.a, 101, 102, 103, 150, 151)
	vb, _ := f.s.Recon(f.ctx, f.bd, f.b)
	if len(vb.Mine) != 0 || len(vb.Draws) != 0 || vb.Submitted {
		t.Fatalf("B sees A's proposals: %+v", vb)
	}
	va, _ := f.s.Recon(f.ctx, f.bd, f.a)
	if len(va.Mine) != 5 || !va.Submitted {
		t.Fatalf("A view: %+v", va)
	}
	if err := f.s.Propose(f.ctx, f.bd, f.a, 0, 160); !errors.Is(err, ErrSubmitted) {
		t.Fatalf("change after submit: %v", err)
	}
}

func TestSlotDrawSameProposalAndPool(t *testing.T) {
	f := setupRecon(t)
	// Draw sequence for slots with different proposals: 0 -> A wins, 1 -> B wins.
	f.s.Rand = &seqRand{vals: []int{0, 1, 0}}
	// slot0: same film (103, a candidate of both) -> chosen, no bubblare.
	// slot1: 101 vs 104 -> rand 0 -> A's 101 wins, 104 to pool.
	// slot2: 102 vs 201 -> rand 1 -> B's 201 wins, 102 to pool.
	// slot3: 150 vs 160 -> rand 0 -> 150 wins, 160 to pool.
	// slot4: 151 vs 151 -> same.
	proposeAll(t, f, f.a, 103, 101, 102, 150, 151)
	proposeAll(t, f, f.b, 103, 104, 201, 160, 151)

	if st := f.phase(t); st.Phase != PhaseBoard {
		t.Fatalf("phase %v", st.Phase)
	}
	v, _ := f.s.Recon(f.ctx, f.bd, f.b)
	if len(v.Draws) != 5 {
		t.Fatalf("draws %+v", v.Draws)
	}
	want := []struct {
		winner  int64
		outcome string
	}{{103, "same"}, {101, "draw"}, {201, "draw"}, {150, "draw"}, {151, "same"}}
	for i, d := range v.Draws {
		if d.Winner != want[i].winner || d.Outcome != want[i].outcome {
			t.Fatalf("slot %d: %+v want %+v", i, d, want[i])
		}
	}
	if m := ChosenBy(f.ctx, f.s.DB, f.bd, 103); m != 3 {
		t.Fatalf("same proposal should count as both, got %d", m)
	}
	if m := ChosenBy(f.ctx, f.s.DB, f.bd, 201); m != 2 {
		t.Fatalf("201 chosen by %d", m)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM board_tiles`); n != 50 {
		t.Fatalf("board %d", n)
	}
	if n := f.count(t, `SELECT COUNT(DISTINCT tmdb_id) FROM board_tiles`); n != 50 {
		t.Fatalf("board not distinct: %d", n)
	}
	// Pool: losers 104, 102, 160 + unused candidates (A: none left; B: none left
	// since 103 won, 104 lost, 201 won). Deduped, nothing from the board.
	pool, err := f.s.Pool(f.ctx, f.bd)
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i] < pool[j] })
	if fmt.Sprint(pool) != "[102 104 160]" {
		t.Fatalf("pool %v", pool)
	}
}

func TestPoolCandidatesDeduped(t *testing.T) {
	f := setupRecon(t)
	f.s.Rand = &seqRand{vals: []int{0, 0, 0, 0, 0}}
	// Nobody uses candidates 102, 103 (A) or 103, 104, 201 (B); 103 is in both.
	proposeAll(t, f, f.a, 150, 151, 152, 153, 154)
	proposeAll(t, f, f.b, 160, 161, 162, 163, 101) // 101 is A's candidate
	pool, _ := f.s.Pool(f.ctx, f.bd)
	sort.Slice(pool, func(i, j int) bool { return pool[i] < pool[j] })
	// A wins slots 0-4 -> 160..163 and 101 to pool; candidates 102,103,104,201 join.
	if fmt.Sprint(pool) != "[101 102 103 104 160 161 162 163 201]" {
		t.Fatalf("pool %v", pool)
	}
	if err := f.s.AddBubblare(f.ctx, f.bd, f.a, 103); !errors.Is(err, ErrInPool) {
		t.Fatalf("dup bubblare: %v", err)
	}
	if err := f.s.AddBubblare(f.ctx, f.bd, f.a, 150); !errors.Is(err, ErrOnBoard) {
		t.Fatalf("board film as bubblare: %v", err)
	}
	if err := f.s.AddBubblare(f.ctx, f.bd, f.b, 250); err != nil {
		t.Fatal(err)
	}
}

func TestCrossProposalReopensSlot(t *testing.T) {
	f := newFixture(t)
	// Two shared films -> 2 slots.
	f.fill(t, f.a, rng(1, 25)...)
	f.fill(t, f.b, append(rng(24, 25), rng(26, 48)...)...)
	f.s.Lock(f.ctx, f.bd, f.a)
	f.s.Lock(f.ctx, f.bd, f.b)
	if f.phase(t).Slots != 2 {
		t.Fatal("want 2 slots")
	}
	// slot0: A 200 vs B 201 -> rand 1 -> 201 wins (200 to pool).
	// slot1: A 201 vs B 200? 201 is now on board, 200 is free -> auto 200.
	f.s.Rand = &seqRand{vals: []int{1}}
	proposeAll(t, f, f.a, 200, 201)
	proposeAll(t, f, f.b, 201, 200)
	if f.phase(t).Phase != PhaseBoard {
		t.Fatal("expected board")
	}
	v, _ := f.s.Recon(f.ctx, f.bd, f.a)
	if v.Draws[1].Outcome != "auto" || v.Draws[1].Winner != 200 {
		t.Fatalf("draws %+v", v.Draws)
	}
	pool, _ := f.s.Pool(f.ctx, f.bd)
	if len(pool) != 0 {
		t.Fatalf("200 is on the board and must leave the pool: %v", pool)
	}
}

func TestBothProposalsAlreadyInPotReopens(t *testing.T) {
	f := newFixture(t)
	f.fill(t, f.a, rng(1, 25)...)
	f.fill(t, f.b, append(rng(23, 25), rng(26, 47)...)...) // 3 shared
	f.s.Lock(f.ctx, f.bd, f.a)
	f.s.Lock(f.ctx, f.bd, f.b)
	// slot0: 200 vs 201 -> 201 (rand 1). slot1: 202 vs 200 -> 202 (rand 0).
	// slot2: A 201 vs B 202 -> both already in the pot -> reopen.
	f.s.Rand = &seqRand{vals: []int{1, 0}}
	proposeAll(t, f, f.a, 200, 202, 201)
	proposeAll(t, f, f.b, 201, 200, 202)
	st := f.phase(t)
	if st.Phase != PhaseReconcile || st.Round != 2 {
		t.Fatalf("expected round 2, got %+v", st)
	}
	v, _ := f.s.Recon(f.ctx, f.bd, f.a)
	if fmt.Sprint(v.OpenSlots) != "[2]" || len(v.Mine) != 0 {
		t.Fatalf("open %v mine %v", v.OpenSlots, v.Mine)
	}
	// 200 lost slot1 and is a pool film; proposing it again is allowed.
	if err := f.s.Propose(f.ctx, f.bd, f.a, 2, 200); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Submit(f.ctx, f.bd, f.a); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Propose(f.ctx, f.bd, f.b, 2, 203); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Submit(f.ctx, f.bd, f.b); err != nil {
		t.Fatal(err)
	}
	if f.phase(t).Phase != PhaseBoard || f.count(t, `SELECT COUNT(DISTINCT tmdb_id) FROM board_tiles`) != 50 {
		t.Fatal("board must have 50 distinct films")
	}
	if n := f.count(t, `SELECT COUNT(*) FROM bubblare WHERE tmdb_id IN (SELECT tmdb_id FROM board_tiles)`); n != 0 {
		t.Fatal("pool overlaps board")
	}
}

// boardFixture returns a fixture in the board phase with a non-empty pool.
func boardFixture(t *testing.T) *fixture {
	f := setupRecon(t)
	f.s.Rand = &seqRand{}
	proposeAll(t, f, f.a, 150, 151, 152, 153, 154)
	proposeAll(t, f, f.b, 160, 161, 162, 163, 164)
	f.s.Rand = CryptoRand{}
	return f
}

func tileOf(t *testing.T, f *fixture, film int64) (string, int) {
	var id string
	var pos int
	if err := f.s.DB.QueryRow(`SELECT id, position FROM board_tiles WHERE tmdb_id = ?`, film).Scan(&id, &pos); err != nil {
		t.Fatal(err)
	}
	return id, pos
}

func TestRevealAndHidden(t *testing.T) {
	f := boardFixture(t)
	id, err := f.s.RandomHidden(f.ctx, f.bd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.RevealedFilm(f.ctx, f.bd, id); !errors.Is(err, ErrHidden) {
		t.Fatalf("hidden tile film exposed: %v", err)
	}
	film, err := f.s.Reveal(f.ctx, f.bd, f.a, id)
	if err != nil || film == 0 {
		t.Fatal(err)
	}
	if got, err := f.s.RevealedFilm(f.ctx, f.bd, id); err != nil || got != film {
		t.Fatal("revealed film mismatch")
	}
	tn, ok, _ := f.s.Tonight(f.ctx, f.bd)
	if !ok || tn.TMDBID != film || tn.Source != "board" {
		t.Fatalf("tonight %+v", tn)
	}
}

func TestSwapFlow(t *testing.T) {
	f := boardFixture(t)
	// Reveal a few tiles so some positions are not hidden.
	var revealedPositions []int
	for i := 0; i < 3; i++ {
		id, _ := f.s.RandomHidden(f.ctx, f.bd)
		f.s.Reveal(f.ctx, f.bd, f.a, id)
	}
	rows, _ := f.s.DB.Query(`SELECT position FROM board_tiles WHERE revealed_at IS NOT NULL`)
	for rows.Next() {
		var p int
		rows.Scan(&p)
		revealedPositions = append(revealedPositions, p)
	}
	rows.Close()

	xTile, _ := f.s.RandomHidden(f.ctx, f.bd)
	x, _ := f.s.Reveal(f.ctx, f.bd, f.b, xTile)
	_, xPos := tileOf(t, f, x)
	poolBefore, _ := f.s.Pool(f.ctx, f.bd)
	y := poolBefore[1]
	hiddenIDsBefore, _ := strs(f.ctx, f.s.DB, `SELECT id FROM board_tiles WHERE board_id = ? AND revealed_at IS NULL`, f.bd)

	got, err := f.s.Swap(f.ctx, f.bd, f.b, xTile, y)
	if err != nil || got != y {
		t.Fatalf("swap: %v %d", err, got)
	}
	// Board stays at 50 distinct films, X still on it but hidden somewhere new.
	if n := f.count(t, `SELECT COUNT(DISTINCT tmdb_id) FROM board_tiles`); n != 50 {
		t.Fatalf("board size %d", n)
	}
	newX, newPos := tileOf(t, f, x)
	if newX == xTile {
		t.Fatal("X must get a fresh tile id")
	}
	if newPos == xPos {
		t.Fatal("X must move to a new position")
	}
	var revealed bool
	f.s.DB.QueryRow(`SELECT revealed_at IS NOT NULL FROM board_tiles WHERE tmdb_id = ?`, x).Scan(&revealed)
	if revealed {
		t.Fatal("X must be hidden again")
	}
	// Previously revealed tiles stay where they were.
	for _, p := range revealedPositions {
		var r bool
		f.s.DB.QueryRow(`SELECT revealed_at IS NOT NULL FROM board_tiles WHERE position = ?`, p).Scan(&r)
		if !r {
			t.Fatalf("revealed tile at %d was disturbed", p)
		}
	}
	// No hidden tile kept its old id (client cannot track X).
	for _, old := range hiddenIDsBefore {
		if n := f.count(t, `SELECT COUNT(*) FROM board_tiles WHERE id = ?`, old); n != 0 {
			t.Fatal("hidden tile ids must be reissued")
		}
	}
	// Y left the pool and is tonight's film; log recorded.
	poolAfter, _ := f.s.Pool(f.ctx, f.bd)
	if len(poolAfter) != len(poolBefore)-1 {
		t.Fatal("pool should shrink by one")
	}
	for _, p := range poolAfter {
		if p == y {
			t.Fatal("Y still in pool")
		}
	}
	tn, _, _ := f.s.Tonight(f.ctx, f.bd)
	if tn.TMDBID != y || tn.Source != "bubblare" {
		t.Fatalf("tonight %+v", tn)
	}
	sw, _ := f.s.Swaps(f.ctx, f.bd)
	if len(sw) != 1 || sw[0].Rejected != x || sw[0].Chosen != y {
		t.Fatalf("log %+v", sw)
	}
	// X can be drawn again later.
	if _, err := f.s.Reveal(f.ctx, f.bd, f.a, newX); err != nil {
		t.Fatal(err)
	}
	// ...but it cannot be rejected a second time, neither way.
	if _, err := f.s.Swap(f.ctx, f.bd, f.a, newX, 0); !errors.Is(err, ErrRejectedOnce) {
		t.Fatalf("second swap of X: %v", err)
	}
	if _, err := f.s.Remix(f.ctx, f.bd, f.a, newX); !errors.Is(err, ErrRejectedOnce) {
		t.Fatalf("remix of X after swap: %v", err)
	}
	if !f.s.RejectedBefore(f.ctx, f.bd, x) {
		t.Fatal("X should be marked as rejected")
	}
	// Random bubblare + errors.
	other, _ := f.s.RandomHidden(f.ctx, f.bd)
	if _, err := f.s.Reveal(f.ctx, f.bd, f.a, other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Swap(f.ctx, f.bd, f.a, other, 0); err != nil {
		t.Fatalf("random swap: %v", err)
	}
	hidden, _ := f.s.RandomHidden(f.ctx, f.bd)
	if _, err := f.s.Swap(f.ctx, f.bd, f.a, hidden, 0); !errors.Is(err, ErrNotRevealed) {
		t.Fatalf("swap hidden: %v", err)
	}
}

func TestSwapEmptyPool(t *testing.T) {
	f := newFixture(t)
	f.fill(t, f.a, rng(1, 25)...)
	f.fill(t, f.b, rng(26, 50)...)
	f.s.Lock(f.ctx, f.bd, f.a)
	f.s.Lock(f.ctx, f.bd, f.b)
	id, _ := f.s.RandomHidden(f.ctx, f.bd)
	f.s.Reveal(f.ctx, f.bd, f.a, id)
	if _, err := f.s.Swap(f.ctx, f.bd, f.a, id, 0); !errors.Is(err, ErrPoolEmpty) {
		t.Fatalf("want ErrPoolEmpty, got %v", err)
	}
}

func TestRemix(t *testing.T) {
	f := boardFixture(t)
	xTile, _ := f.s.RandomHidden(f.ctx, f.bd)
	x, _ := f.s.Reveal(f.ctx, f.bd, f.a, xTile)
	_, xPos := tileOf(t, f, x)
	poolBefore, _ := f.s.Pool(f.ctx, f.bd)

	next, err := f.s.Remix(f.ctx, f.bd, f.b, xTile)
	if err != nil {
		t.Fatal(err)
	}
	newX, newPos := tileOf(t, f, x)
	if newX == xTile || newPos == xPos {
		t.Fatal("X must be hidden again on a new tile")
	}
	if n := f.count(t, `SELECT COUNT(*) FROM board_tiles WHERE revealed_at IS NOT NULL`); n != 0 {
		t.Fatalf("%d tiles still revealed", n)
	}
	if next == newX {
		t.Fatal("remix must offer a different film")
	}
	if _, err := f.s.RevealedFilm(f.ctx, f.bd, next); !errors.Is(err, ErrHidden) {
		t.Fatalf("next tile must still be hidden: %v", err)
	}
	if _, ok, _ := f.s.Tonight(f.ctx, f.bd); ok {
		t.Fatal("rejected X must not stay tonight's film")
	}
	poolAfter, _ := f.s.Pool(f.ctx, f.bd)
	if len(poolAfter) != len(poolBefore) {
		t.Fatal("remix must not touch the reserves")
	}
	y, err := f.s.Reveal(f.ctx, f.bd, f.b, next)
	if err != nil || y == x {
		t.Fatalf("reveal next: %v", err)
	}
	if tn, _, _ := f.s.Tonight(f.ctx, f.bd); tn.TMDBID != y {
		t.Fatalf("tonight %+v", tn)
	}
	if _, err := f.s.Remix(f.ctx, f.bd, f.a, newX); !errors.Is(err, ErrNotRevealed) {
		t.Fatalf("remix hidden: %v", err)
	}
	// X turns up again: it stays, and the swap is refused just the same.
	if _, err := f.s.Reveal(f.ctx, f.bd, f.a, newX); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Remix(f.ctx, f.bd, f.a, newX); !errors.Is(err, ErrRejectedOnce) {
		t.Fatalf("second remix of X: %v", err)
	}
	if _, err := f.s.Swap(f.ctx, f.bd, f.a, newX, 0); !errors.Is(err, ErrRejectedOnce) {
		t.Fatalf("swap of remixed X: %v", err)
	}
	if tn, _, _ := f.s.Tonight(f.ctx, f.bd); tn.TMDBID != x {
		t.Fatalf("refused rejection must leave X tonight, got %+v", tn)
	}
	// With every other tile scratched there is nothing new to draw.
	for {
		id, err := f.s.RandomHidden(f.ctx, f.bd)
		if err != nil {
			break
		}
		f.s.Reveal(f.ctx, f.bd, f.a, id)
	}
	if _, err := f.s.Remix(f.ctx, f.bd, f.a, next); !errors.Is(err, ErrNoHidden) {
		t.Fatalf("want ErrNoHidden, got %v", err)
	}
}

var _ = sql.ErrNoRows

func TestSeenRatingsPrivateUntilBoth(t *testing.T) {
	f := boardFixture(t)
	id, _ := f.s.RandomHidden(f.ctx, f.bd)
	hiddenFilm := int64(0)
	f.s.DB.QueryRow(`SELECT tmdb_id FROM board_tiles WHERE id = ?`, id).Scan(&hiddenFilm)
	if err := f.s.MarkSeen(f.ctx, f.a, hiddenFilm); !errors.Is(err, ErrNotWatched) {
		t.Fatalf("hidden film marked seen: %v", err)
	}
	film, _ := f.s.Reveal(f.ctx, f.bd, f.a, id)
	if err := f.s.Rate(f.ctx, f.a, film, 8); !errors.Is(err, ErrNotSeen) {
		t.Fatalf("rate before seen: %v", err)
	}
	if err := f.s.MarkSeen(f.ctx, f.b, film); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []float64{11, 0.5, 10.5, 8.3, 0} {
		if err := f.s.Rate(f.ctx, f.a, film, bad); !errors.Is(err, ErrBadScore) {
			t.Fatalf("score %v accepted: %v", bad, err)
		}
	}
	if err := f.s.Rate(f.ctx, f.a, film, 8.5); err != nil {
		t.Fatalf("half point rejected: %v", err)
	}
	if ea, _, _ := f.s.SeenStatus(f.ctx, []int64{f.a, f.b}, film); ea.Mine != 8.5 {
		t.Fatalf("half point not stored: %+v", ea)
	}
	f.s.Rate(f.ctx, f.a, film, 8)
	eb, _, _ := f.s.SeenStatus(f.ctx, []int64{f.b, f.a}, film)
	if eb.Theirs != 0 || eb.Both {
		t.Fatalf("B must not see A's score yet: %+v", eb)
	}
	f.s.Rate(f.ctx, f.b, film, 6)
	ea, _, _ := f.s.SeenStatus(f.ctx, []int64{f.a, f.b}, film)
	if !ea.Both || ea.Mine != 8 || ea.Theirs != 6 {
		t.Fatalf("after both: %+v", ea)
	}
	list, _ := f.s.Seen(f.ctx, []int64{f.b, f.a})
	if len(list) != 1 || list[0].Mine != 6 || list[0].Theirs != 8 {
		t.Fatalf("seen list %+v", list)
	}
	// Someone who shares no board with them sees none of it.
	var carol int64
	f.s.DB.QueryRow(`INSERT INTO users(username, name) VALUES ('carol', 'Carol') RETURNING id`).Scan(&carol)
	if ps, _ := f.s.Partners(f.ctx, carol); len(ps) != 0 {
		t.Fatalf("carol partners %+v", ps)
	}
	if l, _ := f.s.Seen(f.ctx, []int64{carol}); len(l) != 0 {
		t.Fatalf("outsider sees seen list: %+v", l)
	}
	if err := f.s.Rate(f.ctx, carol, film, 3); !errors.Is(err, ErrNotSeen) {
		t.Fatalf("outsider rated: %v", err)
	}
	if err := f.s.MarkSeen(f.ctx, carol, film); !errors.Is(err, ErrNotWatched) {
		t.Fatalf("outsider marked seen: %v", err)
	}
}
