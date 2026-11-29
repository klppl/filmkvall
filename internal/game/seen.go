package game

import (
	"context"
	"database/sql"
)

// watchable: a film can be marked as seen if it is revealed on, or has been
// tonight's film of, any board the user is a member of. Seen films and
// ratings are global across boards.
func watchable(ctx context.Context, q queryer, uid, tmdbID int64) (bool, error) {
	return exists(ctx, q, `SELECT 1 FROM board_tiles t JOIN board_members m ON m.board_id = t.board_id AND m.user_id = ?
			WHERE t.tmdb_id = ? AND t.revealed_at IS NOT NULL
		UNION SELECT 1 FROM tonight t JOIN board_members m ON m.board_id = t.board_id AND m.user_id = ?
			WHERE t.tmdb_id = ?`, uid, tmdbID, uid, tmdbID)
}

// MarkSeen records that the two have watched a film (idempotent).
func (s *Service) MarkSeen(ctx context.Context, uid, tmdbID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		ok, err := watchable(ctx, tx, uid, tmdbID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotWatched
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO seen(tmdb_id, user_id, seen_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, tmdbID, uid, s.now())
		return err
	})
}

// Rate stores the user's private score for a seen film.
func (s *Service) Rate(ctx context.Context, uid, tmdbID int64, score int) error {
	if score < 1 || score > 10 {
		return ErrBadScore
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		ok, err := exists(ctx, tx, `SELECT 1 FROM seen WHERE tmdb_id = ?`, tmdbID)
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

// SeenEntry is one watched film from the caller's point of view. Theirs is
// only set when both have rated.
type SeenEntry struct {
	TMDBID int64
	SeenAt string
	Mine   int
	Theirs int
	Both   bool
}

const seenQuery = `SELECT s.tmdb_id, s.seen_at,
		COALESCE((SELECT score FROM film_ratings WHERE tmdb_id = s.tmdb_id AND user_id = ?), 0),
		COALESCE((SELECT score FROM film_ratings WHERE tmdb_id = s.tmdb_id AND user_id <> ?), 0)
	FROM seen s`

func scanSeen(rows *sql.Rows) (SeenEntry, error) {
	var e SeenEntry
	if err := rows.Scan(&e.TMDBID, &e.SeenAt, &e.Mine, &e.Theirs); err != nil {
		return e, err
	}
	e.Both = e.Mine > 0 && e.Theirs > 0
	if !e.Both {
		e.Theirs = 0 // the other score stays private until both have rated
	}
	return e, nil
}

// Seen returns all watched films, newest first.
func (s *Service) Seen(ctx context.Context, uid int64) ([]SeenEntry, error) {
	rows, err := s.DB.QueryContext(ctx, seenQuery+` ORDER BY s.seen_at DESC, s.rowid DESC`, uid, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SeenEntry
	for rows.Next() {
		e, err := scanSeen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SeenStatus returns the entry for one film, if seen.
func (s *Service) SeenStatus(ctx context.Context, uid, tmdbID int64) (SeenEntry, bool, error) {
	rows, err := s.DB.QueryContext(ctx, seenQuery+` WHERE s.tmdb_id = ?`, uid, uid, tmdbID)
	if err != nil {
		return SeenEntry{}, false, err
	}
	defer rows.Close()
	if !rows.Next() {
		return SeenEntry{}, false, rows.Err()
	}
	e, err := scanSeen(rows)
	return e, err == nil, err
}
