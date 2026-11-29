package game

import (
	"context"
	"database/sql"
	"errors"
)

// List returns the user's own list on a board as ordered TMDB ids.
func (s *Service) List(ctx context.Context, board, uid int64) ([]int64, error) {
	return int64s(ctx, s.DB, `SELECT tmdb_id FROM list_items WHERE board_id = ? AND user_id = ? ORDER BY position`, board, uid)
}

// Locked reports whether the user has locked their list on a board.
func (s *Service) Locked(ctx context.Context, board, uid int64) (bool, error) {
	return lockedTx(ctx, s.DB, board, uid)
}

// lockedTx also acts as the membership check for list operations: a
// non-member has no board_members row and gets ErrNotFound.
func lockedTx(ctx context.Context, q queryer, board, uid int64) (bool, error) {
	var at sql.NullString
	err := q.QueryRowContext(ctx, `SELECT locked_at FROM board_members WHERE board_id = ? AND user_id = ?`, board, uid).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return at.Valid, err
}

func requireUnlocked(ctx context.Context, q queryer, board, uid int64) error {
	l, err := lockedTx(ctx, q, board, uid)
	if err != nil {
		return err
	}
	if l {
		return ErrLocked
	}
	return nil
}

// Add appends a cached movie to the user's list on a board. The film must
// fit the board's genre lock.
func (s *Service) Add(ctx context.Context, board, uid, tmdbID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireUnlocked(ctx, tx, board, uid); err != nil {
			return err
		}
		if err := checkGenre(ctx, tx, board, tmdbID); err != nil {
			return err
		}
		if dup, err := exists(ctx, tx, `SELECT 1 FROM list_items WHERE board_id = ? AND user_id = ? AND tmdb_id = ?`, board, uid, tmdbID); err != nil || dup {
			if err != nil {
				return err
			}
			return ErrDuplicate
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_items WHERE board_id = ? AND user_id = ?`, board, uid).Scan(&n); err != nil {
			return err
		}
		if n >= MaxList {
			return ErrListFull
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO list_items(board_id, user_id, tmdb_id, position) VALUES (?, ?, ?, ?)`, board, uid, tmdbID, n)
		return err
	})
}

// Remove deletes a movie from the user's list and closes the gap.
func (s *Service) Remove(ctx context.Context, board, uid, tmdbID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireUnlocked(ctx, tx, board, uid); err != nil {
			return err
		}
		var pos int
		err := tx.QueryRowContext(ctx, `SELECT position FROM list_items WHERE board_id = ? AND user_id = ? AND tmdb_id = ?`, board, uid, tmdbID).Scan(&pos)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM list_items WHERE board_id = ? AND user_id = ? AND tmdb_id = ?`, board, uid, tmdbID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE list_items SET position = position - 1 WHERE board_id = ? AND user_id = ? AND position > ?`, board, uid, pos)
		return err
	})
}

// Reorder sets the order of the user's list; order must be a permutation of
// the current list.
func (s *Service) Reorder(ctx context.Context, board, uid int64, order []int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireUnlocked(ctx, tx, board, uid); err != nil {
			return err
		}
		cur, err := int64s(ctx, tx, `SELECT tmdb_id FROM list_items WHERE board_id = ? AND user_id = ?`, board, uid)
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
			if _, err := tx.ExecContext(ctx, `UPDATE list_items SET position = ? WHERE board_id = ? AND user_id = ? AND tmdb_id = ?`, i, board, uid, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// Lock finalises the user's list. It needs at least size/2 films, and the
// main list (the top size/2) must meet the board's genre quotas. The creator
// may lock before a partner has joined; once both members have locked,
// reconciliation starts in the same transaction.
func (s *Service) Lock(ctx context.Context, board, uid int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireUnlocked(ctx, tx, board, uid); err != nil {
			return err
		}
		st, err := getState(ctx, tx, board)
		if err != nil {
			return err
		}
		if st.Phase != PhaseCollect {
			return ErrWrongPhase
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_items WHERE board_id = ? AND user_id = ?`, board, uid).Scan(&n); err != nil {
			return err
		}
		if n < st.Main() {
			return errorf(ErrTooFew, "Du behöver minst %d filmer för att låsa listan.", st.Main())
		}
		qs, err := quotaProgress(ctx, tx, board, uid)
		if err != nil {
			return err
		}
		if err := quotaError(qs); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE board_members SET locked_at = ? WHERE board_id = ? AND user_id = ?`, s.now(), board, uid); err != nil {
			return err
		}
		var members, locked int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(locked_at) FROM board_members WHERE board_id = ?`, board).Scan(&members, &locked); err != nil {
			return err
		}
		if members == 2 && locked == 2 {
			return s.startReconciliation(ctx, tx, board)
		}
		return nil
	})
}
