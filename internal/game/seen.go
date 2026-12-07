package game

import (
	"context"
	"database/sql"
	"math"
	"strings"
)

// Seen films and private ratings. A mark belongs to whoever made it and is
// shown to that user and to their board partners (the "circle"), never to
// anyone else. On a board page the circle is the two members of that board;
// on /sedda it is the user and everyone they share a board with.

// watchable: a film can be marked as seen if it is revealed on, or has been
// tonight's film of, any board the user is a member of.
func watchable(ctx context.Context, q queryer, uid, tmdbID int64) (bool, error) {
	return exists(ctx, q, `SELECT 1 FROM board_tiles t JOIN board_members m ON m.board_id = t.board_id AND m.user_id = ?
			WHERE t.tmdb_id = ? AND t.revealed_at IS NOT NULL
		UNION SELECT 1 FROM tonight t JOIN board_members m ON m.board_id = t.board_id AND m.user_id = ?
			WHERE t.tmdb_id = ?`, uid, tmdbID, uid, tmdbID)
}

func circle(ctx context.Context, q queryer, uid int64) ([]int64, error) {
	others, err := int64s(ctx, q, `SELECT DISTINCT o.user_id FROM board_members m
		JOIN board_members o ON o.board_id = m.board_id AND o.user_id <> m.user_id
		WHERE m.user_id = ? ORDER BY o.user_id`, uid)
	return append([]int64{uid}, others...), err
}

// BoardCircle is uid and the board partner, if any.
func BoardCircle(b Board, uid int64) []int64 {
	if b.Partner == nil {
		return []int64{uid}
	}
	return []int64{uid, b.Partner.UserID}
}

// MarkSeen records that the user has watched a film (idempotent).
func (s *Service) MarkSeen(ctx context.Context, uid, tmdbID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		ok, err := watchable(ctx, tx, uid, tmdbID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotWatched
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO seen(user_id, tmdb_id, seen_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, uid, tmdbID, s.now())
		return err
	})
}

// Rate stores the user's private score for a film seen in their circle.
func (s *Service) Rate(ctx context.Context, uid, tmdbID int64, score float64) error {
	if !ValidScore(score) {
		return ErrBadScore
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		c, err := circle(ctx, tx, uid)
		if err != nil {
			return err
		}
		in, args := inList(c)
		ok, err := exists(ctx, tx, `SELECT 1 FROM seen WHERE tmdb_id = ? AND user_id IN `+in, append([]any{tmdbID}, args...)...)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotSeen
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO film_ratings(user_id, tmdb_id, score, rated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT(user_id, tmdb_id) DO UPDATE SET score = excluded.score, rated_at = excluded.rated_at`, uid, tmdbID, score, s.now())
		return err
	})
}

// ValidScore reports whether score is 1 to 10 in steps of 0.5.
func ValidScore(score float64) bool {
	return score >= 1 && score <= 10 && score*2 == math.Trunc(score*2)
}

// SeenEntry is one watched film from the caller's point of view. Theirs is
// only set when both have rated (with several partners, their average rounded
// to the nearest half point).
type SeenEntry struct {
	TMDBID int64
	SeenAt string
	Mine   float64
	Theirs float64
	Both   bool
}

func inList(ids []int64) (string, []any) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return "(" + strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",") + ")", args
}

// seenRows reads the films seen within circle (circle[0] is the caller).
func (s *Service) seenRows(ctx context.Context, circle []int64, filter string, extra ...any) ([]SeenEntry, error) {
	uid := circle[0]
	in, ids := inList(circle)
	args := []any{uid}
	args = append(args, ids...)
	args = append(args, uid)
	args = append(args, ids...)
	args = append(args, extra...)
	rows, err := s.DB.QueryContext(ctx, `SELECT s.tmdb_id, MIN(s.seen_at),
			COALESCE((SELECT score FROM film_ratings WHERE tmdb_id = s.tmdb_id AND user_id = ?), 0),
			COALESCE((SELECT ROUND(AVG(score) * 2) / 2.0 FROM film_ratings
				WHERE tmdb_id = s.tmdb_id AND user_id IN `+in+` AND user_id <> ?), 0)
		FROM seen s WHERE s.user_id IN `+in+filter+`
		GROUP BY s.tmdb_id ORDER BY MIN(s.seen_at) DESC, MAX(s.rowid) DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SeenEntry
	for rows.Next() {
		var e SeenEntry
		if err := rows.Scan(&e.TMDBID, &e.SeenAt, &e.Mine, &e.Theirs); err != nil {
			return nil, err
		}
		e.Both = e.Mine > 0 && e.Theirs > 0
		if !e.Both {
			e.Theirs = 0 // the other score stays private until both have rated
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Seen returns the films seen within circle, newest first.
func (s *Service) Seen(ctx context.Context, circle []int64) ([]SeenEntry, error) {
	return s.seenRows(ctx, circle, "")
}

// SeenStatus returns the entry for one film, if seen within circle.
func (s *Service) SeenStatus(ctx context.Context, circle []int64, tmdbID int64) (SeenEntry, bool, error) {
	list, err := s.seenRows(ctx, circle, ` AND s.tmdb_id = ?`, tmdbID)
	if err != nil || len(list) == 0 {
		return SeenEntry{}, false, err
	}
	return list[0], true, nil
}

// Partners returns everyone uid shares a board with (display names only go
// to people who share a board).
func (s *Service) Partners(ctx context.Context, uid int64) ([]Member, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT u.id, u.username, u.name FROM board_members m
		JOIN board_members o ON o.board_id = m.board_id AND o.user_id <> m.user_id
		JOIN users u ON u.id = o.user_id WHERE m.user_id = ? ORDER BY u.id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Username, &m.Name); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
