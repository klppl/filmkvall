package game

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// mainList is a user's top `main` films (main = board size / 2).
func mainList(ctx context.Context, q queryer, board, uid int64, main int) ([]int64, error) {
	return int64s(ctx, q, `SELECT tmdb_id FROM list_items WHERE board_id = ? AND user_id = ? AND position < ? ORDER BY position`, board, uid, main)
}

// startReconciliation fills the pot from both main lists and opens one slot
// per shared film.
func (s *Service) startReconciliation(ctx context.Context, tx *sql.Tx, board int64) error {
	ids, err := userIDs(ctx, tx, board)
	if err != nil {
		return err
	}
	st, err := getState(ctx, tx, board)
	if err != nil {
		return err
	}
	mask := map[int64]int{}
	var order []int64
	for i, uid := range ids {
		main, err := mainList(ctx, tx, board, uid, st.Main())
		if err != nil {
			return err
		}
		for _, id := range main {
			if mask[id] == 0 {
				order = append(order, id)
			}
			mask[id] |= 1 << i
		}
	}
	shared := 0
	for _, id := range order {
		if mask[id] == 3 {
			shared++
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO pot(board_id, tmdb_id, chosen_by, source) VALUES (?, ?, ?, 'main')`, board, id, mask[id]); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE boards SET phase = 'reconcile', slots = ?, round = 1, started_at = ? WHERE id = ?`, shared, s.now(), board); err != nil {
		return err
	}
	for i := 0; i < shared; i++ {
		if _, err := tx.ExecContext(ctx, `INSERT INTO recon_slots(board_id, slot) VALUES (?, ?)`, board, i); err != nil {
			return err
		}
	}
	if shared == 0 {
		return s.finishReconciliation(ctx, tx, board)
	}
	return nil
}

// Draw is the public result of one slot.
type Draw struct {
	Round   int
	Slot    int
	TMDB1   int64 // proposal by the member at position 1
	TMDB2   int64 // proposal by the member at position 2
	Winner  int64 // 0 when reopened
	Outcome string
}

// ReconView is what one user may see during/after reconciliation.
type ReconView struct {
	State      State
	Shared     []int64       // films both chose (allowed to be shown)
	OpenSlots  []int         // slots still to fill this round
	Mine       map[int]int64 // my proposals for open slots
	Submitted  bool          // whether I have submitted this round
	Draws      []Draw        // all completed draws (public)
	Candidates []int64       // my own bubblare candidates (list beyond size/2)
	MyPosition int           // 1 or 2, to label draws
}

// Recon returns the reconciliation view of a board for uid. Nothing about the
// other user's hidden proposals or list is included.
func (s *Service) Recon(ctx context.Context, board, uid int64) (ReconView, error) {
	var v ReconView
	if err := requireMember(ctx, s.DB, board, uid); err != nil {
		return v, err
	}
	st, err := getState(ctx, s.DB, board)
	if err != nil {
		return v, err
	}
	v.State = st
	if st.Phase == PhaseCollect {
		return v, ErrWrongPhase
	}
	if v.MyPosition, err = memberPosition(ctx, s.DB, board, uid); err != nil {
		return v, err
	}
	if v.Shared, err = int64s(ctx, s.DB, `SELECT tmdb_id FROM pot WHERE board_id = ? AND chosen_by = 3 AND source = 'main' ORDER BY rowid`, board); err != nil {
		return v, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT slot FROM recon_slots WHERE board_id = ? AND status = 'open' ORDER BY slot`, board)
	if err != nil {
		return v, err
	}
	for rows.Next() {
		var sl int
		rows.Scan(&sl)
		v.OpenSlots = append(v.OpenSlots, sl)
	}
	rows.Close()
	v.Mine = map[int]int64{}
	rows, err = s.DB.QueryContext(ctx, `SELECT slot, tmdb_id FROM proposals WHERE board_id = ? AND user_id = ?`, board, uid)
	if err != nil {
		return v, err
	}
	for rows.Next() {
		var sl int
		var id int64
		rows.Scan(&sl, &id)
		v.Mine[sl] = id
	}
	rows.Close()
	if v.Submitted, err = exists(ctx, s.DB, `SELECT 1 FROM recon_submitted WHERE board_id = ? AND user_id = ?`, board, uid); err != nil {
		return v, err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT round, slot, tmdb_1, tmdb_2, COALESCE(winner, 0), outcome FROM draws WHERE board_id = ? ORDER BY round, slot`, board)
	if err != nil {
		return v, err
	}
	for rows.Next() {
		var d Draw
		rows.Scan(&d.Round, &d.Slot, &d.TMDB1, &d.TMDB2, &d.Winner, &d.Outcome)
		v.Draws = append(v.Draws, d)
	}
	rows.Close()
	v.Candidates, err = int64s(ctx, s.DB, `SELECT tmdb_id FROM list_items WHERE board_id = ? AND user_id = ? AND position >= ? ORDER BY position`, board, uid, st.Main())
	return v, err
}

func inPot(ctx context.Context, q queryer, board, id int64) (bool, error) {
	return exists(ctx, q, `SELECT 1 FROM pot WHERE board_id = ? AND tmdb_id = ?`, board, id)
}

func (s *Service) checkProposable(ctx context.Context, tx *sql.Tx, board, uid int64, slot int) error {
	if err := requireMember(ctx, tx, board, uid); err != nil {
		return err
	}
	st, err := getState(ctx, tx, board)
	if err != nil {
		return err
	}
	if st.Phase != PhaseReconcile {
		return ErrWrongPhase
	}
	open, err := exists(ctx, tx, `SELECT 1 FROM recon_slots WHERE board_id = ? AND slot = ? AND status = 'open'`, board, slot)
	if err != nil {
		return err
	}
	if !open {
		return ErrNoSlot
	}
	sub, err := exists(ctx, tx, `SELECT 1 FROM recon_submitted WHERE board_id = ? AND user_id = ?`, board, uid)
	if err != nil {
		return err
	}
	if sub {
		return ErrSubmitted
	}
	return nil
}

// Propose sets the user's proposal for an open slot. A film already in the pot
// is rejected without saying whose it is.
func (s *Service) Propose(ctx context.Context, board, uid int64, slot int, tmdbID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := s.checkProposable(ctx, tx, board, uid, slot); err != nil {
			return err
		}
		if err := checkGenre(ctx, tx, board, tmdbID); err != nil {
			return err
		}
		if p, err := inPot(ctx, tx, board, tmdbID); err != nil || p {
			if err != nil {
				return err
			}
			return ErrInPot
		}
		dup, err := exists(ctx, tx, `SELECT 1 FROM proposals WHERE board_id = ? AND user_id = ? AND tmdb_id = ? AND slot <> ?`, board, uid, tmdbID, slot)
		if err != nil {
			return err
		}
		if dup {
			return ErrOwnDup
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO proposals(board_id, user_id, slot, tmdb_id) VALUES (?, ?, ?, ?)
			ON CONFLICT(board_id, user_id, slot) DO UPDATE SET tmdb_id = excluded.tmdb_id`, board, uid, slot, tmdbID)
		return err
	})
}

// Unpropose clears the user's proposal for a slot.
func (s *Service) Unpropose(ctx context.Context, board, uid int64, slot int) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := s.checkProposable(ctx, tx, board, uid, slot); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM proposals WHERE board_id = ? AND user_id = ? AND slot = ?`, board, uid, slot)
		return err
	})
}

// Submit locks in the user's proposals for this round. When both have
// submitted, every open slot is drawn.
func (s *Service) Submit(ctx context.Context, board, uid int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireMember(ctx, tx, board, uid); err != nil {
			return err
		}
		st, err := getState(ctx, tx, board)
		if err != nil {
			return err
		}
		if st.Phase != PhaseReconcile {
			return ErrWrongPhase
		}
		if sub, err := exists(ctx, tx, `SELECT 1 FROM recon_submitted WHERE board_id = ? AND user_id = ?`, board, uid); err != nil || sub {
			if err != nil {
				return err
			}
			return ErrSubmitted
		}
		var open, filled int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM recon_slots WHERE board_id = ? AND status = 'open'`, board).Scan(&open); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM proposals p JOIN recon_slots r ON r.board_id = p.board_id AND r.slot = p.slot
			WHERE p.board_id = ? AND p.user_id = ? AND r.status = 'open'`, board, uid).Scan(&filled); err != nil {
			return err
		}
		if filled < open {
			return ErrIncomplete
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recon_submitted(board_id, user_id) VALUES (?, ?)`, board, uid); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM recon_submitted WHERE board_id = ?`, board).Scan(&n); err != nil {
			return err
		}
		if n == 2 {
			return s.draw(ctx, tx, board, st.Round)
		}
		return nil
	})
}

// draw resolves every open slot. Per slot: identical proposals are simply
// chosen; otherwise the winner is drawn with s.Rand among proposals that are
// not already in the pot (an earlier slot may have added one). If both are
// already in the pot the slot is reopened for a new round.
func (s *Service) draw(ctx context.Context, tx *sql.Tx, board int64, round int) error {
	ids, err := userIDs(ctx, tx, board)
	if err != nil {
		return err
	}
	type pair struct{ a, b int64 }
	var slots []int
	props := map[int]*pair{}
	rows, err := tx.QueryContext(ctx, `SELECT r.slot, p.user_id, p.tmdb_id FROM recon_slots r
		JOIN proposals p ON p.board_id = r.board_id AND p.slot = r.slot
		WHERE r.board_id = ? AND r.status = 'open' ORDER BY r.slot`, board)
	if err != nil {
		return err
	}
	for rows.Next() {
		var sl int
		var uid, id int64
		if err := rows.Scan(&sl, &uid, &id); err != nil {
			rows.Close()
			return err
		}
		p, ok := props[sl]
		if !ok {
			p = &pair{}
			props[sl] = p
			slots = append(slots, sl)
		}
		if uid == ids[0] {
			p.a = id
		} else if uid == ids[1] {
			p.b = id
		}
	}
	rows.Close()

	reopened := 0
	for _, sl := range slots {
		p := props[sl]
		if p.a == 0 || p.b == 0 {
			return fmt.Errorf("slot %d incomplete", sl)
		}
		var winner, loser int64
		var mask int
		outcome := "draw"
		aFree, err := inPot(ctx, tx, board, p.a)
		if err != nil {
			return err
		}
		bFree, err := inPot(ctx, tx, board, p.b)
		if err != nil {
			return err
		}
		aFree, bFree = !aFree, !bFree
		switch {
		case p.a == p.b && aFree:
			winner, mask, outcome = p.a, 3, "same"
		case p.a != p.b && aFree && bFree:
			if s.Rand.Intn(2) == 0 {
				winner, mask, loser = p.a, 1, p.b
			} else {
				winner, mask, loser = p.b, 2, p.a
			}
		case p.a != p.b && aFree:
			winner, mask, outcome = p.a, 1, "auto"
		case p.a != p.b && bFree:
			winner, mask, outcome = p.b, 2, "auto"
		default:
			outcome = "reopen"
			reopened++
		}
		var w any
		if winner != 0 {
			w = winner
			if _, err := tx.ExecContext(ctx, `INSERT INTO pot(board_id, tmdb_id, chosen_by, source) VALUES (?, ?, ?, 'draw')`, board, winner, mask); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM bubblare WHERE board_id = ? AND tmdb_id = ?`, board, winner); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE recon_slots SET status = 'drawn' WHERE board_id = ? AND slot = ?`, board, sl); err != nil {
				return err
			}
		}
		if loser != 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO bubblare(board_id, tmdb_id, source) VALUES (?, ?, 'draw') ON CONFLICT DO NOTHING`, board, loser); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO draws(board_id, round, slot, tmdb_1, tmdb_2, winner, outcome) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			board, round, sl, p.a, p.b, w, outcome); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM proposals WHERE board_id = ?`, board); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recon_submitted WHERE board_id = ?`, board); err != nil {
		return err
	}
	if reopened > 0 {
		_, err := tx.ExecContext(ctx, `UPDATE boards SET round = round + 1 WHERE id = ?`, board)
		return err
	}
	return s.finishReconciliation(ctx, tx, board)
}

// finishReconciliation moves both users' candidates into the shared pool
// (deduped against the pot and the pool) and builds the board.
func (s *Service) finishReconciliation(ctx context.Context, tx *sql.Tx, board int64) error {
	ids, err := userIDs(ctx, tx, board)
	if err != nil {
		return err
	}
	st, err := getState(ctx, tx, board)
	if err != nil {
		return err
	}
	for _, uid := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO bubblare(board_id, tmdb_id, source, added_by)
			SELECT board_id, tmdb_id, 'candidate', user_id FROM list_items
			WHERE board_id = ? AND user_id = ? AND position >= ?
			AND tmdb_id NOT IN (SELECT tmdb_id FROM pot WHERE board_id = ?)
			ORDER BY position
			ON CONFLICT DO NOTHING`, board, uid, st.Main(), board); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM bubblare WHERE board_id = ? AND tmdb_id IN (SELECT tmdb_id FROM pot WHERE board_id = ?)`, board, board); err != nil {
		return err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM pot WHERE board_id = ?`, board).Scan(&n); err != nil {
		return err
	}
	if n != st.Size {
		return fmt.Errorf("pot has %d films, want %d", n, st.Size)
	}
	if err := s.buildBoard(ctx, tx, board); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE boards SET phase = 'board', done_at = ? WHERE id = ?`, s.now(), board)
	return err
}

// ChosenBy returns the pot attribution mask (1, 2, 3 by member position) on a board, or 0 if the
// film is not in that board's pot.
func ChosenBy(ctx context.Context, q queryer, board, tmdbID int64) int {
	var m int
	if err := q.QueryRowContext(ctx, `SELECT chosen_by FROM pot WHERE board_id = ? AND tmdb_id = ?`, board, tmdbID).Scan(&m); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0
	}
	return m
}
