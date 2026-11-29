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

func TestInviteLifecycle(t *testing.T) {
	f := newFixture(t)
	var carol int64
	f.s.DB.QueryRow(`INSERT INTO users(username, name) VALUES ('carol', 'Carol') RETURNING id`).Scan(&carol)

	id, err := f.s.CreateBoard(f.ctx, f.a, "Fredag", Rules{Size: 20, Genres: []int{27}})
	if err != nil {
		t.Fatal(err)
	}
	bd, _ := f.s.BoardFor(f.ctx, id, f.a)
	if !bd.Waiting() || !bd.IsCreator() || bd.Members != 1 || bd.Partner != nil {
		t.Fatalf("new board: %+v", bd)
	}
	tok, ok, err := f.s.Invite(f.ctx, id, f.a)
	if err != nil || !ok || len(tok) != 43 {
		t.Fatalf("invite: %q %v %v", tok, ok, err)
	}
	var stored string
	f.s.DB.QueryRow(`SELECT token_hash FROM board_invites WHERE board_id = ?`, id).Scan(&stored)
	if stored != auth.HashToken(tok) {
		t.Fatal("invite lookups go through the hash")
	}
	// Only the creator manages the invite.
	if _, _, err := f.s.Invite(f.ctx, id, f.b); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-member reads invite: %v", err)
	}
	if _, err := f.s.RenewInvite(f.ctx, id, f.b); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-member renews: %v", err)
	}

	info, err := f.s.LookupInvite(f.ctx, tok)
	if err != nil || info.BoardName != "Fredag" || info.Inviter != "Alexander" || !strings.HasPrefix(info.Rules, "20 filmer · Skräck") {
		t.Fatalf("info %+v %v", info, err)
	}
	if !info.IsInviter(f.a) || info.IsInviter(f.b) {
		t.Fatal("IsInviter")
	}
	if _, err := f.s.AcceptInvite(f.ctx, tok, f.a); !errors.Is(err, ErrOwnInvite) {
		t.Fatalf("own invite: %v", err)
	}

	// Regenerate: the old link dies.
	tok2, err := f.s.RenewInvite(f.ctx, id, f.a)
	if err != nil || tok2 == tok {
		t.Fatal(err)
	}
	if _, err := f.s.LookupInvite(f.ctx, tok); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("old token after renew: %v", err)
	}
	if _, err := f.s.AcceptInvite(f.ctx, tok, f.b); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("accept old token: %v", err)
	}
	// Revoke: nothing works until a new link is made.
	if err := f.s.RevokeInvite(f.ctx, id, f.a); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.s.Invite(f.ctx, id, f.a); ok {
		t.Fatal("revoked invite still shown")
	}
	if _, err := f.s.AcceptInvite(f.ctx, tok2, f.b); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("accept revoked: %v", err)
	}
	var plain sql.NullString
	f.s.DB.QueryRow(`SELECT token FROM board_invites WHERE token_hash = ?`, auth.HashToken(tok2)).Scan(&plain)
	if plain.Valid {
		t.Fatal("plain token must be cleared on revoke")
	}

	// The creator can build and lock a list alone, but nothing starts.
	tok3, _ := f.s.RenewInvite(f.ctx, id, f.a)
	f.fillOn(t, id, f.a, rng(1, 10)...)
	if err := f.s.Lock(f.ctx, id, f.a); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.s.State(f.ctx, id); st.Phase != PhaseCollect {
		t.Fatal("reconciliation must wait for a partner")
	}

	// Accept: B becomes position 2 and the invite is used up.
	if got, err := f.s.AcceptInvite(f.ctx, tok3, f.b); err != nil || got != id {
		t.Fatalf("accept: %d %v", got, err)
	}
	bb, _ := f.s.BoardFor(f.ctx, id, f.b)
	if bb.Position != 2 || bb.Waiting() || bb.PartnerName() != "Alexander" || bb.Partner.Username != "alex" {
		t.Fatalf("partner view %+v", bb)
	}
	if _, err := f.s.AcceptInvite(f.ctx, tok3, carol); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("third person: %v", err)
	}
	if _, err := f.s.BoardFor(f.ctx, id, carol); !errors.Is(err, ErrNotFound) {
		t.Fatal("carol must not be a member")
	}
	if _, err := f.s.RenewInvite(f.ctx, id, f.a); !errors.Is(err, ErrBoardFull) {
		t.Fatalf("renew on a full board: %v", err)
	}
	f.s.DB.QueryRow(`SELECT token FROM board_invites WHERE token_hash = ?`, auth.HashToken(tok3)).Scan(&plain)
	if plain.Valid {
		t.Fatal("plain token must be cleared once used")
	}

	// B locks: now both have, so reconciliation (or the board) starts.
	f.fillOn(t, id, f.b, rng(11, 20)...)
	if err := f.s.Lock(f.ctx, id, f.b); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.s.State(f.ctx, id); st.Phase != PhaseBoard {
		t.Fatalf("no overlap: board built directly, got %v", st.Phase)
	}
	for _, bad := range []string{"", "kort", strings.Repeat("a", 43) + "!"} {
		if _, err := f.s.LookupInvite(f.ctx, bad); !errors.Is(err, ErrInviteInvalid) {
			t.Fatalf("token %q: %v", bad, err)
		}
	}
}

// v020DB builds a database shaped like release v0.2.0 (migrations up to
// 0009): Malin has id 1 but slot 2, Alexander id 2 and slot 1, both with
// passwords and a session, and board 1 mid-reconciliation.
func v020DB(t *testing.T) (*sql.DB, int64, int64, string) {
	t.Helper()
	d, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { d.Close() })
	if err := db.MigrateTo(d, 9); err != nil {
		t.Fatal(err)
	}
	ha, _ := auth.HashPassword("popcorn-alex")
	hm, _ := auth.HashPassword("popcorn-malin")
	mustExec(t, d, `INSERT INTO users(id, slot, name, password_hash, name_custom) VALUES (1, 2, 'Malin', ?, 0), (2, 1, 'Alex Ström', ?, 1)`, hm, ha)
	ctx := context.Background()
	for id := int64(1); id <= 300; id++ {
		if err := movies.UpsertBasic(ctx, d, movies.Movie{TMDBID: id, Title: fmt.Sprintf("Film %d", id)}); err != nil {
			t.Fatal(err)
		}
	}
	alex, malin := int64(2), int64(1)
	mustExec(t, d, `INSERT INTO boards(id, name, created_by, phase, slots, round, started_at) VALUES (1, 'Vårt bräde', ?, 'reconcile', 5, 1, datetime('now'))`, alex)
	mustExec(t, d, `INSERT INTO board_members(board_id, user_id, locked_at) VALUES (1, ?, datetime('now')), (1, ?, datetime('now'))`, malin, alex)
	for i, id := range append(rng(1, 25), 101) {
		mustExec(t, d, `INSERT INTO list_items(board_id, user_id, tmdb_id, position) VALUES (1, ?, ?, ?)`, alex, id, i)
	}
	for i, id := range rng(21, 45) {
		mustExec(t, d, `INSERT INTO list_items(board_id, user_id, tmdb_id, position) VALUES (1, ?, ?, ?)`, malin, id, i)
	}
	// chosen_by: bit 1 = slot 1 (Alex), bit 2 = slot 2 (Malin).
	for id := int64(1); id <= 45; id++ {
		mask := 1
		if id > 25 {
			mask = 2
		}
		if id >= 21 && id <= 25 {
			mask = 3
		}
		mustExec(t, d, `INSERT INTO pot(board_id, tmdb_id, chosen_by, source) VALUES (1, ?, ?, 'main')`, id, mask)
	}
	for sl := 0; sl < 5; sl++ {
		mustExec(t, d, `INSERT INTO recon_slots(board_id, slot) VALUES (1, ?)`, sl)
		mustExec(t, d, `INSERT INTO proposals(board_id, user_id, slot, tmdb_id) VALUES (1, ?, ?, ?)`, alex, sl, 150+sl)
	}
	mustExec(t, d, `INSERT INTO recon_submitted(board_id, user_id) VALUES (1, ?)`, alex)
	mustExec(t, d, `INSERT INTO seen(tmdb_id, user_id) VALUES (7, ?)`, malin)
	mustExec(t, d, `INSERT INTO film_ratings(user_id, tmdb_id, score) VALUES (?, 7, 9)`, malin)
	mustExec(t, d, `INSERT INTO settings(key, value) VALUES ('show_chosen_by', '0')`)
	as := auth.NewStore(d)
	tok, _, err := as.CreateSession(ctx, malin)
	if err != nil {
		t.Fatal(err)
	}
	return d, alex, malin, tok
}

func TestMigrationFromV020(t *testing.T) {
	d, alex, malin, malinSession := v020DB(t)
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	as := auth.NewStore(d)

	// Logins and sessions keep working; usernames come from display names.
	for user, pw := range map[string]string{"alex.strom": "popcorn-alex", "malin": "popcorn-malin"} {
		if _, err := as.Login(ctx, user, pw); err != nil {
			t.Fatalf("login %s: %v", user, err)
		}
	}
	if u, err := as.SessionUser(ctx, malinSession); err != nil || u.ID != malin || u.Name != "Malin" {
		t.Fatalf("session: %+v %v", u, err)
	}
	if u, _ := as.UserByID(ctx, alex); u.Name != "Alex Ström" || u.Username != "alex.strom" {
		t.Fatalf("alex: %+v", u)
	}

	// Positions follow the old slots, not the ids.
	s := New(d)
	s.Rand = &seqRand{}
	ba, err := s.BoardFor(ctx, 1, alex)
	if err != nil || ba.Position != 1 || ba.PartnerName() != "Malin" || ba.Phase != PhaseReconcile {
		t.Fatalf("alex's board: %+v %v", ba, err)
	}
	bm, _ := s.BoardFor(ctx, 1, malin)
	if bm.Position != 2 || bm.Partner.UserID != alex {
		t.Fatalf("malin's board: %+v", bm)
	}
	// chosen_by keeps its meaning: 1 = Alex's film, 2 = Malin's.
	if ChosenBy(ctx, d, 1, 1) != 1 || ChosenBy(ctx, d, 1, 30) != 2 || ChosenBy(ctx, d, 1, 22) != 3 {
		t.Fatal("pot masks changed")
	}
	// Malin finishes the round; the draws label proposals by position.
	f := &fixture{s: s, a: alex, b: malin, bd: 1, ctx: ctx}
	proposeAll(t, f, malin, 160, 161, 162, 163, 164)
	v, _ := s.Recon(ctx, 1, malin)
	if v.MyPosition != 2 || len(v.Draws) != 5 || v.Draws[0].TMDB1 != 150 || v.Draws[0].TMDB2 != 160 {
		t.Fatalf("draws %+v", v.Draws)
	}
	if st, _ := s.State(ctx, 1); st.Phase != PhaseBoard {
		t.Fatalf("phase %v", st.Phase)
	}
	// Seen marks and ratings survive and are shared with the partner.
	if l, _ := s.Seen(ctx, []int64{alex, malin}); len(l) != 1 || l[0].TMDBID != 7 {
		t.Fatalf("seen %+v", l)
	}
	// The old global setting is everyone's default.
	if s.Setting(ctx, alex, "show_chosen_by", true) {
		t.Fatal("old global setting lost")
	}
	s.SetSetting(ctx, alex, "show_chosen_by", true)
	if !s.Setting(ctx, alex, "show_chosen_by", false) || s.Setting(ctx, malin, "show_chosen_by", true) {
		t.Fatal("settings must be per user")
	}
	// Schema: no slot column, every user has a valid username.
	var n int
	d.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name IN ('slot', 'name_custom', 'locked_at')`).Scan(&n)
	if n != 0 {
		t.Fatal("old user columns left behind")
	}
	if err := d.QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("foreign keys: %d %v", n, err)
	}
	var fk int
	d.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
	if fk != 1 {
		t.Fatal("foreign keys must be back on after the migration")
	}
}

func TestUsernameFromName(t *testing.T) {
	d, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	defer d.Close()
	if err := db.MigrateTo(d, 9); err != nil {
		t.Fatal(err)
	}
	mustExec(t, d, `INSERT INTO users(slot, name) VALUES (1, 'Åsa'), (2, 'åsa')`)
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	var got []string
	rows, _ := d.Query(`SELECT username FROM users ORDER BY id`)
	for rows.Next() {
		var u string
		rows.Scan(&u)
		got = append(got, u)
	}
	rows.Close()
	if fmt.Sprint(got) != "[asa asa2]" {
		t.Fatalf("usernames %v", got)
	}
}
