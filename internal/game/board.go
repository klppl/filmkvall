package game

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
)

func tileID() string {
	b := make([]byte, 9)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (s *Service) shuffle(ids []int64) {
	for i := len(ids) - 1; i > 0; i-- {
		j := s.Rand.Intn(i + 1)
		ids[i], ids[j] = ids[j], ids[i]
	}
}

// buildBoard shuffles the pot once and persists the layout.
func (s *Service) buildBoard(ctx context.Context, tx *sql.Tx, board int64) error {
	ids, err := int64s(ctx, tx, `SELECT tmdb_id FROM pot WHERE board_id = ? ORDER BY tmdb_id`, board)
	if err != nil {
		return err
	}
	s.shuffle(ids)
	for pos, id := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO board_tiles(id, board_id, position, tmdb_id) VALUES (?, ?, ?, ?)`, tileID(), board, pos, id); err != nil {
			return err
		}
	}
	return nil
}

// Tile is the server-side view of a tile. Callers must not expose TMDBID or
// anything derived from the film except GenreIDs (for the icon) while hidden.
type Tile struct {
	ID       string
	Position int
	TMDBID   int64
	Revealed bool
}

func (s *Service) requireBoard(ctx context.Context, q queryer, board int64) error {
	st, err := getState(ctx, q, board)
	if err != nil {
		return err
	}
	if st.Phase != PhaseBoard {
		return ErrWrongPhase
	}
	return nil
}

// Tiles returns all tiles of a board in position order.
func (s *Service) Tiles(ctx context.Context, board int64) ([]Tile, error) {
	if err := s.requireBoard(ctx, s.DB, board); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, position, tmdb_id, revealed_at IS NOT NULL FROM board_tiles WHERE board_id = ? ORDER BY position`, board)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Tile
	for rows.Next() {
		var t Tile
		if err := rows.Scan(&t.ID, &t.Position, &t.TMDBID, &t.Revealed); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RandomHidden picks a random unrevealed tile id.
func (s *Service) RandomHidden(ctx context.Context, board int64) (string, error) {
	if err := s.requireBoard(ctx, s.DB, board); err != nil {
		return "", err
	}
	ids, err := strs(ctx, s.DB, `SELECT id FROM board_tiles WHERE board_id = ? AND revealed_at IS NULL ORDER BY position`, board)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", ErrNotFound
	}
	return ids[s.Rand.Intn(len(ids))], nil
}

func strs(ctx context.Context, q queryer, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Reveal scratches a tile open and makes its film tonight's film. Revealing
// an already revealed tile just returns its film.
func (s *Service) Reveal(ctx context.Context, board, uid int64, tile string) (int64, error) {
	var film int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireMember(ctx, tx, board, uid); err != nil {
			return err
		}
		if err := s.requireBoard(ctx, tx, board); err != nil {
			return err
		}
		var revealed bool
		err := tx.QueryRowContext(ctx, `SELECT tmdb_id, revealed_at IS NOT NULL FROM board_tiles WHERE board_id = ? AND id = ?`, board, tile).Scan(&film, &revealed)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err != nil || revealed {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE board_tiles SET revealed_at = ?, revealed_by = ? WHERE board_id = ? AND id = ?`, s.now(), uid, board, tile); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO tonight(board_id, tmdb_id, source, user_id) VALUES (?, ?, 'board', ?)`, board, film, uid)
		return err
	})
	return film, err
}

// RevealedFilm returns the film of a revealed tile, or ErrHidden.
func (s *Service) RevealedFilm(ctx context.Context, board int64, tile string) (int64, error) {
	var film int64
	var revealed bool
	err := s.DB.QueryRowContext(ctx, `SELECT tmdb_id, revealed_at IS NOT NULL FROM board_tiles WHERE board_id = ? AND id = ?`, board, tile).Scan(&film, &revealed)
	if err == sql.ErrNoRows {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if !revealed {
		return 0, ErrHidden
	}
	return film, nil
}

// Pool returns a board's shared bubblare pool (only once the board exists).
func (s *Service) Pool(ctx context.Context, board int64) ([]int64, error) {
	if err := s.requireBoard(ctx, s.DB, board); err != nil {
		return nil, err
	}
	return int64s(ctx, s.DB, `SELECT tmdb_id FROM bubblare WHERE board_id = ? ORDER BY added_at, rowid`, board)
}

// AddBubblare adds a film to the shared pool.
func (s *Service) AddBubblare(ctx context.Context, board, uid, tmdbID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireMember(ctx, tx, board, uid); err != nil {
			return err
		}
		if err := s.requireBoard(ctx, tx, board); err != nil {
			return err
		}
		if err := checkGenre(ctx, tx, board, tmdbID); err != nil {
			return err
		}
		if on, err := exists(ctx, tx, `SELECT 1 FROM board_tiles WHERE board_id = ? AND tmdb_id = ?`, board, tmdbID); err != nil || on {
			if err != nil {
				return err
			}
			return ErrOnBoard
		}
		if in, err := exists(ctx, tx, `SELECT 1 FROM bubblare WHERE board_id = ? AND tmdb_id = ?`, board, tmdbID); err != nil || in {
			if err != nil {
				return err
			}
			return ErrInPool
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO bubblare(board_id, tmdb_id, source, added_by) VALUES (?, ?, 'added', ?)`, board, tmdbID, uid)
		return err
	})
}

// Swap rejects the revealed film X on tile and picks bubblare Y (or a random
// one when y == 0). Y leaves the pool and becomes tonight's film. X is covered
// again and all hidden tiles (including X) are reshuffled among the hidden
// positions with fresh ids, so X lands somewhere new and cannot be tracked.
// The board keeps its size. Y comes from the pool, whose films all passed the
// genre lock on the way in, so a swap never adds a new film.
func (s *Service) Swap(ctx context.Context, board, uid int64, tile string, y int64) (int64, error) {
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireMember(ctx, tx, board, uid); err != nil {
			return err
		}
		if err := s.requireBoard(ctx, tx, board); err != nil {
			return err
		}
		var x int64
		var revealed bool
		var xPos int
		err := tx.QueryRowContext(ctx, `SELECT tmdb_id, position, revealed_at IS NOT NULL FROM board_tiles WHERE board_id = ? AND id = ?`, board, tile).Scan(&x, &xPos, &revealed)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !revealed {
			return ErrNotRevealed
		}
		if err := markRejected(ctx, tx, board, x); err != nil {
			return err
		}
		pool, err := int64s(ctx, tx, `SELECT tmdb_id FROM bubblare WHERE board_id = ? ORDER BY added_at, rowid`, board)
		if err != nil {
			return err
		}
		if len(pool) == 0 {
			return ErrPoolEmpty
		}
		if y == 0 {
			y = pool[s.Rand.Intn(len(pool))]
		} else {
			found := false
			for _, p := range pool {
				found = found || p == y
			}
			if !found {
				return ErrNotFound
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM bubblare WHERE board_id = ? AND tmdb_id = ?`, board, y); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tonight(board_id, tmdb_id, source, user_id) VALUES (?, ?, 'bubblare', ?)`, board, y, uid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO swaps(board_id, rejected, chosen, user_id) VALUES (?, ?, ?, ?)`, board, x, y, uid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE board_tiles SET revealed_at = NULL, revealed_by = NULL WHERE board_id = ? AND id = ?`, board, tile); err != nil {
			return err
		}
		return s.reshuffleHidden(ctx, tx, board, x, xPos)
	})
	if err != nil {
		return 0, err
	}
	return y, nil
}

// Remix rejects the revealed film X on tile without picking a reserve: X is
// covered again, all hidden tiles are reshuffled (as in Swap), and a random
// hidden tile with another film is returned for the caller to scratch. X stops
// being tonight's film; the new tile becomes it when it is revealed.
func (s *Service) Remix(ctx context.Context, board, uid int64, tile string) (string, error) {
	var next string
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if err := requireMember(ctx, tx, board, uid); err != nil {
			return err
		}
		if err := s.requireBoard(ctx, tx, board); err != nil {
			return err
		}
		var x int64
		var revealed bool
		var xPos int
		err := tx.QueryRowContext(ctx, `SELECT tmdb_id, position, revealed_at IS NOT NULL FROM board_tiles WHERE board_id = ? AND id = ?`, board, tile).Scan(&x, &xPos, &revealed)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !revealed {
			return ErrNotRevealed
		}
		if err := markRejected(ctx, tx, board, x); err != nil {
			return err
		}
		if more, err := exists(ctx, tx, `SELECT 1 FROM board_tiles WHERE board_id = ? AND revealed_at IS NULL`, board); err != nil || !more {
			if err != nil {
				return err
			}
			return ErrNoHidden
		}
		if _, err := tx.ExecContext(ctx, `UPDATE board_tiles SET revealed_at = NULL, revealed_by = NULL WHERE board_id = ? AND id = ?`, board, tile); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM tonight WHERE id = (SELECT MAX(id) FROM tonight WHERE board_id = ?) AND tmdb_id = ?`, board, x); err != nil {
			return err
		}
		if err := s.reshuffleHidden(ctx, tx, board, x, xPos); err != nil {
			return err
		}
		ids, err := strs(ctx, tx, `SELECT id FROM board_tiles WHERE board_id = ? AND revealed_at IS NULL AND tmdb_id <> ? ORDER BY position`, board, x)
		if err != nil {
			return err
		}
		next = ids[s.Rand.Intn(len(ids))]
		return nil
	})
	return next, err
}

// markRejected records that x was rejected on board, or refuses with
// ErrRejectedOnce if it already was: a film can only be rejected once.
func markRejected(ctx context.Context, tx *sql.Tx, board, x int64) error {
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO board_rejects(board_id, tmdb_id) VALUES (?, ?)`, board, x)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		if err != nil {
			return err
		}
		return ErrRejectedOnce
	}
	return nil
}

// RejectedBefore reports whether film was already rejected once on board.
func (s *Service) RejectedBefore(ctx context.Context, board, film int64) bool {
	ok, err := exists(ctx, s.DB, `SELECT 1 FROM board_rejects WHERE board_id = ? AND tmdb_id = ?`, board, film)
	return err == nil && ok
}

func (s *Service) reshuffleHidden(ctx context.Context, tx *sql.Tx, board, x int64, xPos int) error {
	rows, err := tx.QueryContext(ctx, `SELECT position, tmdb_id FROM board_tiles WHERE board_id = ? AND revealed_at IS NULL ORDER BY position`, board)
	if err != nil {
		return err
	}
	var positions []int
	var films []int64
	for rows.Next() {
		var p int
		var f int64
		if err := rows.Scan(&p, &f); err != nil {
			rows.Close()
			return err
		}
		positions = append(positions, p)
		films = append(films, f)
	}
	rows.Close()
	for {
		s.shuffle(films)
		ok := len(films) < 2
		for i, f := range films {
			if f == x {
				ok = ok || positions[i] != xPos
			}
		}
		if ok {
			break
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM board_tiles WHERE board_id = ? AND revealed_at IS NULL`, board); err != nil {
		return err
	}
	for i, f := range films {
		if _, err := tx.ExecContext(ctx, `INSERT INTO board_tiles(id, board_id, position, tmdb_id) VALUES (?, ?, ?, ?)`, tileID(), board, positions[i], f); err != nil {
			return err
		}
	}
	return nil
}

// TonightFilm is the current "kvällens film".
type TonightFilm struct {
	TMDBID int64
	Source string
	At     string
}

// Tonight returns a board's latest tonight record, if any.
func (s *Service) Tonight(ctx context.Context, board int64) (TonightFilm, bool, error) {
	var t TonightFilm
	err := s.DB.QueryRowContext(ctx, `SELECT tmdb_id, source, created_at FROM tonight WHERE board_id = ? ORDER BY id DESC LIMIT 1`, board).Scan(&t.TMDBID, &t.Source, &t.At)
	if err == sql.ErrNoRows {
		return t, false, nil
	}
	return t, err == nil, err
}

// SwapEntry is one line in the swap history.
type SwapEntry struct {
	Rejected, Chosen int64
	UserID           int64
	By               string // display name of the member who swapped
	At               string
	BoardID          int64
	BoardName        string
}

// Swaps returns a board's swap log, newest first.
func (s *Service) Swaps(ctx context.Context, board int64) ([]SwapEntry, error) {
	return s.swaps(ctx, `WHERE w.board_id = ?`, board)
}

// AllSwaps returns the swap log of every board uid is a member of, newest first.
func (s *Service) AllSwaps(ctx context.Context, uid int64) ([]SwapEntry, error) {
	return s.swaps(ctx, `JOIN board_members m ON m.board_id = w.board_id AND m.user_id = ?`, uid)
}

func (s *Service) swaps(ctx context.Context, filter string, arg int64) ([]SwapEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT w.rejected, w.chosen, COALESCE(w.user_id, 0), COALESCE(u.name, ''), w.created_at, b.id, b.name
		FROM swaps w JOIN boards b ON b.id = w.board_id LEFT JOIN users u ON u.id = w.user_id `+filter+` ORDER BY w.id DESC LIMIT 100`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SwapEntry
	for rows.Next() {
		var e SwapEntry
		if err := rows.Scan(&e.Rejected, &e.Chosen, &e.UserID, &e.By, &e.At, &e.BoardID, &e.BoardName); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
