package game

import (
	"context"
	"database/sql"
	"errors"
)

// List returns the user's own list as ordered TMDB ids.
func (s *Service) List(ctx context.Context, uid int64) ([]int64, error) {
	return int64s(ctx, s.DB, `SELECT tmdb_id FROM list_items WHERE user_id = ? ORDER BY position`, uid)
}

// Locked reports whether the user has locked their list.
func (s *Service) Locked(ctx context.Context, uid int64) (bool, error) {
	var at sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT locked_at FROM users WHERE id = ?`, uid).Scan(&at)
	return at.Valid, err
}

func lockedTx(ctx context.Context, q queryer, uid int64) (bool, error) {
	var at sql.NullString
	err := q.QueryRowContext(ctx, `SELECT locked_at FROM users WHERE id = ?`, uid).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return at.Valid, err
}

// Add appends a cached movie to the user's list.
func (s *Service) Add(ctx context.Context, uid, tmdbID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if l, err := lockedTx(ctx, tx, uid); err != nil || l {
			if err != nil {
				return err
			}
			return ErrLocked
		}
		if dup, err := exists(ctx, tx, `SELECT 1 FROM list_items WHERE user_id = ? AND tmdb_id = ?`, uid, tmdbID); err != nil || dup {
			if err != nil {
				return err
			}
			return ErrDuplicate
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_items WHERE user_id = ?`, uid).Scan(&n); err != nil {
			return err
		}
		if n >= MaxList {
			return ErrListFull
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO list_items(user_id, tmdb_id, position) VALUES (?, ?, ?)`, uid, tmdbID, n)
		return err
	})
}

// Remove deletes a movie from the user's list and closes the gap.
func (s *Service) Remove(ctx context.Context, uid, tmdbID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if l, err := lockedTx(ctx, tx, uid); err != nil || l {
			if err != nil {
				return err
			}
			return ErrLocked
		}
		var pos int
		err := tx.QueryRowContext(ctx, `SELECT position FROM list_items WHERE user_id = ? AND tmdb_id = ?`, uid, tmdbID).Scan(&pos)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM list_items WHERE user_id = ? AND tmdb_id = ?`, uid, tmdbID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE list_items SET position = position - 1 WHERE user_id = ? AND position > ?`, uid, pos)
		return err
	})
}

// Reorder sets the order of the user's list; order must be a permutation of
// the current list.
func (s *Service) Reorder(ctx context.Context, uid int64, order []int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if l, err := lockedTx(ctx, tx, uid); err != nil || l {
			if err != nil {
				return err
			}
			return ErrLocked
		}
		cur, err := int64s(ctx, tx, `SELECT tmdb_id FROM list_items WHERE user_id = ?`, uid)
		if err != nil {
			return err
		}
		if len(cur) != len(order) {
			return ErrBadOrder
		}
		have := map[int64]bool{}
		for _, id := range cur {
			have[id] = true
		}
		seen := map[int64]bool{}
		for _, id := range order {
			if !have[id] || seen[id] {
				return ErrBadOrder
			}
			seen[id] = true
		}
		for i, id := range order {
			if _, err := tx.ExecContext(ctx, `UPDATE list_items SET position = ? WHERE user_id = ? AND tmdb_id = ?`, i, uid, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// Lock finalises the user's list (needs at least MainSize films). When the
// second user locks, reconciliation starts in the same transaction.
func (s *Service) Lock(ctx context.Context, uid int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		st, err := getState(ctx, tx)
		if err != nil {
			return err
		}
		if st.Phase != PhaseCollect {
			return ErrWrongPhase
		}
		if l, err := lockedTx(ctx, tx, uid); err != nil || l {
			if err != nil {
				return err
			}
			return ErrLocked
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_items WHERE user_id = ?`, uid).Scan(&n); err != nil {
			return err
		}
		if n < MainSize {
			return ErrTooFew
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET locked_at = ? WHERE id = ?`, s.now(), uid); err != nil {
			return err
		}
		var unlocked int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE locked_at IS NULL`).Scan(&unlocked); err != nil {
			return err
		}
		if unlocked == 0 {
			return s.startReconciliation(ctx, tx)
		}
		return nil
	})
}
