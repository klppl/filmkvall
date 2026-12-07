package game

import (
	"context"
	"database/sql"
	"testing"

	"filmkvall/internal/db"
	"filmkvall/internal/movies"
)

// With several partners, "theirs" is their average rounded to the nearest
// half point, not to a whole number.
func TestSeenTheirsAverageHalfPoints(t *testing.T) {
	f := boardFixture(t)
	id, _ := f.s.RandomHidden(f.ctx, f.bd)
	film, _ := f.s.Reveal(f.ctx, f.bd, f.a, id)
	if err := f.s.MarkSeen(f.ctx, f.a, film); err != nil {
		t.Fatal(err)
	}
	f.s.Rate(f.ctx, f.a, film, 9)
	f.s.Rate(f.ctx, f.b, film, 6)
	var carol int64
	f.s.DB.QueryRow(`INSERT INTO users(username, name) VALUES ('carol', 'Carol') RETURNING id`).Scan(&carol)
	mustExec(t, f.s.DB, `INSERT INTO film_ratings(user_id, tmdb_id, score) VALUES (?, ?, 7.5)`, carol, film)
	e, _, _ := f.s.SeenStatus(f.ctx, []int64{f.a, f.b, carol}, film)
	if e.Mine != 9 || e.Theirs != 7 { // (6 + 7.5) / 2 = 6.75 → 7
		t.Fatalf("average %+v", e)
	}
	mustExec(t, f.s.DB, `UPDATE film_ratings SET score = 7 WHERE user_id = ?`, carol)
	if e, _, _ := f.s.SeenStatus(f.ctx, []int64{f.a, f.b, carol}, film); e.Theirs != 6.5 {
		t.Fatalf("average %+v", e)
	}
}

// Migration 0013 keeps the whole-number ratings made before it and then
// allows half points, but nothing finer.
func TestMigrationHalfRatingsKeepsOldScores(t *testing.T) {
	d, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { d.Close() })
	if err := db.MigrateTo(d, 12); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	mustExec(t, d, `INSERT INTO users(id, username, name) VALUES (1, 'alex', 'Alex'), (2, 'malin', 'Malin')`)
	for id := int64(1); id <= 2; id++ {
		if err := movies.UpsertBasic(ctx, d, movies.Movie{TMDBID: id, Title: "Film"}); err != nil {
			t.Fatal(err)
		}
		mustExec(t, d, `INSERT INTO seen(tmdb_id, user_id) VALUES (?, 1)`, id)
	}
	mustExec(t, d, `INSERT INTO film_ratings(user_id, tmdb_id, score, rated_at) VALUES
		(1, 1, 8, '2026-01-02 20:00:00'), (2, 1, 10, '2026-01-02 21:00:00'), (1, 2, 1, '2026-01-03 20:00:00')`)
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	rows, err := d.Query(`SELECT user_id, tmdb_id, score, rated_at FROM film_ratings ORDER BY user_id, tmdb_id`)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		u, m  int64
		score float64
		at    string
	}
	var got []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.u, &r.m, &r.score, &r.at); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	rows.Close()
	want := []row{{1, 1, 8, "2026-01-02 20:00:00"}, {1, 2, 1, "2026-01-03 20:00:00"}, {2, 1, 10, "2026-01-02 21:00:00"}}
	if len(got) != len(want) {
		t.Fatalf("rows %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("row %d: got %+v want %+v", i, got[i], want[i])
		}
	}
	mustExec(t, d, `UPDATE film_ratings SET score = 8.5 WHERE user_id = 1 AND tmdb_id = 1`)
	for _, bad := range []string{"8.3", "0.5", "10.5"} {
		if _, err := d.Exec(`UPDATE film_ratings SET score = ` + bad + ` WHERE user_id = 1 AND tmdb_id = 2`); err == nil {
			t.Fatalf("score %s passed the CHECK", bad)
		}
	}
	// The foreign keys survived the rebuild.
	if _, err := d.Exec(`INSERT INTO film_ratings(user_id, tmdb_id, score) VALUES (1, 99, 5)`); err == nil {
		t.Fatal("rating for an unknown film accepted")
	}
	mustExec(t, d, `DELETE FROM users WHERE id = 2`)
	var n int
	d.QueryRow(`SELECT COUNT(*) FROM film_ratings WHERE user_id = 2`).Scan(&n)
	if n != 0 {
		t.Fatal("ratings outlived their user")
	}
}
