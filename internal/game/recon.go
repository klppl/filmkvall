package game

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func mainList(ctx context.Context, q queryer, uid int64) ([]int64, error) {
	return int64s(ctx, q, `SELECT tmdb_id FROM list_items WHERE user_id = ? AND position < ? ORDER BY position`, uid, MainSize)
}

// startReconciliation fills the pot from both main lists and opens one slot
// per shared film.
func (s *Service) startReconciliation(ctx context.Context, tx *sql.Tx) error {
	ids, err := userIDs(ctx, tx)
	if err != nil {
		return err
	}
	mask := map[int64]int{}
	var order []int64
	for i, uid := range ids {
		main, err := mainList(ctx, tx, uid)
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
		if _, err := tx.ExecContext(ctx, `INSERT INTO pot(tmdb_id, chosen_by, source) VALUES (?, ?, 'main')`, id, mask[id]); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE game SET phase = 'reconcile', slots = ?, round = 1, started_at = ? WHERE id = 1`, shared, s.now()); err != nil {
		return err
	}
	for i := 0; i < shared; i++ {
		if _, err := tx.ExecContext(ctx, `INSERT INTO recon_slots(slot) VALUES (?)`, i); err != nil {
			return err
		}
	}
	if shared == 0 {
		return s.finishReconciliation(ctx, tx)
	}
	return nil
}

// Draw is the public result of one slot.
type Draw struct {
	Round   int
	Slot    int
	TMDB1   int64 // proposal by user slot 1
	TMDB2   int64 // proposal by user slot 2
	Winner  int64 // 0 when reopened
	Outcome string
}

// ReconView is what one user may see during/after reconciliation.
type ReconView struct {
	State       State
	Shared      []int64       // films both chose (allowed to be shown)
	OpenSlots   []int         // slots still to fill this round
	Mine        map[int]int64 // my proposals for open slots
	Submitted   bool          // whether I have submitted this round
	Draws       []Draw        // all completed draws (public)
	Candidates  []int64       // my own bubblare candidates (list beyond 25)
	MySlotIndex int           // 1 or 2, to label draws
}

// Recon returns the reconciliation view for uid. Nothing about the other
// user's hidden proposals or list is included.
func (s *Service) Recon(ctx context.Context, uid int64) (ReconView, error) {
	var v ReconView
	st, err := getState(ctx, s.DB)
	if err != nil {
		return v, err
	}
	v.State = st
	if st.Phase == PhaseCollect {
		return v, ErrWrongPhase
	}
	if v.MySlotIndex, err = userSlot(ctx, s.DB, uid); err != nil {
		return v, err
	}
	if v.Shared, err = int64s(ctx, s.DB, `SELECT tmdb_id FROM pot WHERE chosen_by = 3 AND source = 'main' ORDER BY rowid`); err != nil {
		return v, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT slot FROM recon_slots WHERE status = 'open' ORDER BY slot`)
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
	rows, err = s.DB.QueryContext(ctx, `SELECT slot, tmdb_id FROM proposals WHERE user_id = ?`, uid)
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
	if v.Submitted, err = exists(ctx, s.DB, `SELECT 1 FROM recon_submitted WHERE user_id = ?`, uid); err != nil {
		return v, err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT round, slot, tmdb_1, tmdb_2, COALESCE(winner, 0), outcome FROM draws ORDER BY round, slot`)
	if err != nil {
		return v, err
	}
	for rows.Next() {
		var d Draw
		rows.Scan(&d.Round, &d.Slot, &d.TMDB1, &d.TMDB2, &d.Winner, &d.Outcome)
		v.Draws = append(v.Draws, d)
	}
	rows.Close()
	v.Candidates, err = int64s(ctx, s.DB, `SELECT tmdb_id FROM list_items WHERE user_id = ? AND position >= ? ORDER BY position`, uid, MainSize)
	return v, err
}

func inPot(ctx context.Context, q queryer, id int64) (bool, error) {
	return exists(ctx, q, `SELECT 1 FROM pot WHERE tmdb_id = ?`, id)
}

func (s *Service) checkProposable(ctx context.Context, tx *sql.Tx, uid int64, slot int) error {
	st, err := getState(ctx, tx)
	if err != nil {
		return err
	}
	if st.Phase != PhaseReconcile {
		return ErrWrongPhase
	}
	open, err := exists(ctx, tx, `SELECT 1 FROM recon_slots WHERE slot = ? AND status = 'open'`, slot)
	if err != nil {
		return err
	}
	if !open {
		return ErrNoSlot
	}
	sub, err := exists(ctx, tx, `SELECT 1 FROM recon_submitted WHERE user_id = ?`, uid)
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
func (s *Service) Propose(ctx context.Context, uid int64, slot int, tmdbID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := s.checkProposable(ctx, tx, uid, slot); err != nil {
			return err
		}
		if p, err := inPot(ctx, tx, tmdbID); err != nil || p {
			if err != nil {
				return err
			}
			return ErrInPot
		}
		dup, err := exists(ctx, tx, `SELECT 1 FROM proposals WHERE user_id = ? AND tmdb_id = ? AND slot <> ?`, uid, tmdbID, slot)
		if err != nil {
			return err
		}
		if dup {
			return ErrOwnDup
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO proposals(user_id, slot, tmdb_id) VALUES (?, ?, ?)
			ON CONFLICT(user_id, slot) DO UPDATE SET tmdb_id = excluded.tmdb_id`, uid, slot, tmdbID)
		return err
	})
}

// Unpropose clears the user's proposal for a slot.
func (s *Service) Unpropose(ctx context.Context, uid int64, slot int) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := s.checkProposable(ctx, tx, uid, slot); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM proposals WHERE user_id = ? AND slot = ?`, uid, slot)
		return err
	})
}

// Submit locks in the user's proposals for this round. When both have
// submitted, every open slot is drawn.
func (s *Service) Submit(ctx context.Context, uid int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		st, err := getState(ctx, tx)
		if err != nil {
			return err
		}
		if st.Phase != PhaseReconcile {
			return ErrWrongPhase
		}
		if sub, err := exists(ctx, tx, `SELECT 1 FROM recon_submitted WHERE user_id = ?`, uid); err != nil || sub {
			if err != nil {
				return err
			}
			return ErrSubmitted
		}
		var open, filled int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM recon_slots WHERE status = 'open'`).Scan(&open); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM proposals p JOIN recon_slots r ON r.slot = p.slot
			WHERE p.user_id = ? AND r.status = 'open'`, uid).Scan(&filled); err != nil {
			return err
		}
		if filled < open {
			return ErrIncomplete
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recon_submitted(user_id) VALUES (?)`, uid); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM recon_submitted`).Scan(&n); err != nil {
			return err
		}
		if n == 2 {
			return s.draw(ctx, tx, st.Round)
		}
		return nil
	})
}

// draw resolves every open slot. Per slot: identical proposals are simply
// chosen; otherwise the winner is drawn with s.Rand among proposals that are
// not already in the pot (an earlier slot may have added one). If both are
// already in the pot the slot is reopened for a new round.
func (s *Service) draw(ctx context.Context, tx *sql.Tx, round int) error {
	ids, err := userIDs(ctx, tx)
	if err != nil {
		return err
	}
	type pair struct{ a, b int64 }
	var slots []int
	props := map[int]*pair{}
	rows, err := tx.QueryContext(ctx, `SELECT r.slot, p.user_id, p.tmdb_id FROM recon_slots r
		JOIN proposals p ON p.slot = r.slot WHERE r.status = 'open' ORDER BY r.slot`)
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
		aFree, err := inPot(ctx, tx, p.a)
		if err != nil {
			return err
		}
		bFree, err := inPot(ctx, tx, p.b)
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
			if _, err := tx.ExecContext(ctx, `INSERT INTO pot(tmdb_id, chosen_by, source) VALUES (?, ?, 'draw')`, winner, mask); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM bubblare WHERE tmdb_id = ?`, winner); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE recon_slots SET status = 'drawn' WHERE slot = ?`, sl); err != nil {
				return err
			}
		}
		if loser != 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO bubblare(tmdb_id, source) VALUES (?, 'draw') ON CONFLICT DO NOTHING`, loser); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO draws(round, slot, tmdb_1, tmdb_2, winner, outcome) VALUES (?, ?, ?, ?, ?, ?)`,
			round, sl, p.a, p.b, w, outcome); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM proposals`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recon_submitted`); err != nil {
		return err
	}
	if reopened > 0 {
		_, err := tx.ExecContext(ctx, `UPDATE game SET round = round + 1 WHERE id = 1`)
		return err
	}
	return s.finishReconciliation(ctx, tx)
}

// finishReconciliation moves both users' candidates into the shared pool
// (deduped against the pot and the pool) and builds the board.
func (s *Service) finishReconciliation(ctx context.Context, tx *sql.Tx) error {
	ids, err := userIDs(ctx, tx)
	if err != nil {
		return err
	}
	for _, uid := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO bubblare(tmdb_id, source, added_by)
			SELECT tmdb_id, 'candidate', user_id FROM list_items
			WHERE user_id = ? AND position >= ? AND tmdb_id NOT IN (SELECT tmdb_id FROM pot)
			ORDER BY position
			ON CONFLICT DO NOTHING`, uid, MainSize); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM bubblare WHERE tmdb_id IN (SELECT tmdb_id FROM pot)`); err != nil {
		return err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM pot`).Scan(&n); err != nil {
		return err
	}
	if n != BoardSize {
		return fmt.Errorf("pot has %d films, want %d", n, BoardSize)
	}
	if err := s.buildBoard(ctx, tx); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE game SET phase = 'board', done_at = ? WHERE id = 1`, s.now())
	return err
}

// ChosenBy returns the pot attribution mask (1, 2, 3) or 0 if not in the pot.
func ChosenBy(ctx context.Context, q queryer, tmdbID int64) int {
	var m int
	if err := q.QueryRowContext(ctx, `SELECT chosen_by FROM pot WHERE tmdb_id = ?`, tmdbID).Scan(&m); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0
	}
	return m
}
