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
func (s *Service) buildBoard(ctx context.Context, tx *sql.Tx) error {
	ids, err := int64s(ctx, tx, `SELECT tmdb_id FROM pot ORDER BY tmdb_id`)
	if err != nil {
		return err
	}
	s.shuffle(ids)
	for pos, id := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO board_tiles(id, position, tmdb_id) VALUES (?, ?, ?)`, tileID(), pos, id); err != nil {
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

func (s *Service) requireBoard(ctx context.Context, q queryer) error {
	st, err := getState(ctx, q)
	if err != nil {
		return err
	}
	if st.Phase != PhaseBoard {
		return ErrWrongPhase
	}
	return nil
}

// Tiles returns all tiles in position order.
func (s *Service) Tiles(ctx context.Context) ([]Tile, error) {
	if err := s.requireBoard(ctx, s.DB); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, position, tmdb_id, revealed_at IS NOT NULL FROM board_tiles ORDER BY position`)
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
func (s *Service) RandomHidden(ctx context.Context) (string, error) {
	if err := s.requireBoard(ctx, s.DB); err != nil {
		return "", err
	}
	ids, err := strs(ctx, s.DB, `SELECT id FROM board_tiles WHERE revealed_at IS NULL ORDER BY position`)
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
func (s *Service) Reveal(ctx context.Context, uid int64, tile string) (int64, error) {
	var film int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if err := s.requireBoard(ctx, tx); err != nil {
			return err
		}
		var revealed bool
		err := tx.QueryRowContext(ctx, `SELECT tmdb_id, revealed_at IS NOT NULL FROM board_tiles WHERE id = ?`, tile).Scan(&film, &revealed)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err != nil || revealed {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE board_tiles SET revealed_at = ?, revealed_by = ? WHERE id = ?`, s.now(), uid, tile); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO tonight(tmdb_id, source, user_id) VALUES (?, 'board', ?)`, film, uid)
		return err
	})
	return film, err
}

// RevealedFilm returns the film of a revealed tile, or ErrHidden.
func (s *Service) RevealedFilm(ctx context.Context, tile string) (int64, error) {
	var film int64
	var revealed bool
	err := s.DB.QueryRowContext(ctx, `SELECT tmdb_id, revealed_at IS NOT NULL FROM board_tiles WHERE id = ?`, tile).Scan(&film, &revealed)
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

// Pool returns the shared bubblare pool (only once the board exists).
func (s *Service) Pool(ctx context.Context) ([]int64, error) {
	if err := s.requireBoard(ctx, s.DB); err != nil {
		return nil, err
	}
	return int64s(ctx, s.DB, `SELECT tmdb_id FROM bubblare ORDER BY added_at, rowid`)
}

// AddBubblare adds a film to the shared pool.
func (s *Service) AddBubblare(ctx context.Context, uid, tmdbID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := s.requireBoard(ctx, tx); err != nil {
			return err
		}
		if on, err := exists(ctx, tx, `SELECT 1 FROM board_tiles WHERE tmdb_id = ?`, tmdbID); err != nil || on {
			if err != nil {
				return err
			}
			return ErrOnBoard
		}
		if in, err := exists(ctx, tx, `SELECT 1 FROM bubblare WHERE tmdb_id = ?`, tmdbID); err != nil || in {
			if err != nil {
				return err
			}
			return ErrInPool
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO bubblare(tmdb_id, source, added_by) VALUES (?, 'added', ?)`, tmdbID, uid)
		return err
	})
}

// Swap rejects the revealed film X on tile and picks bubblare Y (or a random
// one when y == 0). Y leaves the pool and becomes tonight's film. X is covered
// again and all hidden tiles (including X) are reshuffled among the hidden
// positions with fresh ids, so X lands somewhere new and cannot be tracked.
// The board keeps 50 tiles.
func (s *Service) Swap(ctx context.Context, uid int64, tile string, y int64) (int64, error) {
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if err := s.requireBoard(ctx, tx); err != nil {
			return err
		}
		var x int64
		var revealed bool
		var xPos int
		err := tx.QueryRowContext(ctx, `SELECT tmdb_id, position, revealed_at IS NOT NULL FROM board_tiles WHERE id = ?`, tile).Scan(&x, &xPos, &revealed)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !revealed {
			return ErrNotRevealed
		}
		pool, err := int64s(ctx, tx, `SELECT tmdb_id FROM bubblare ORDER BY added_at, rowid`)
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
		if _, err := tx.ExecContext(ctx, `DELETE FROM bubblare WHERE tmdb_id = ?`, y); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tonight(tmdb_id, source, user_id) VALUES (?, 'bubblare', ?)`, y, uid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO swaps(rejected, chosen, user_id) VALUES (?, ?, ?)`, x, y, uid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE board_tiles SET revealed_at = NULL, revealed_by = NULL WHERE id = ?`, tile); err != nil {
			return err
		}
		return s.reshuffleHidden(ctx, tx, x, xPos)
	})
	if err != nil {
		return 0, err
	}
	return y, nil
}

func (s *Service) reshuffleHidden(ctx context.Context, tx *sql.Tx, x int64, xPos int) error {
	rows, err := tx.QueryContext(ctx, `SELECT position, tmdb_id FROM board_tiles WHERE revealed_at IS NULL ORDER BY position`)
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
	if _, err := tx.ExecContext(ctx, `DELETE FROM board_tiles WHERE revealed_at IS NULL`); err != nil {
		return err
	}
	for i, f := range films {
		if _, err := tx.ExecContext(ctx, `INSERT INTO board_tiles(id, position, tmdb_id) VALUES (?, ?, ?)`, tileID(), positions[i], f); err != nil {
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

// Tonight returns the latest tonight record, if any.
func (s *Service) Tonight(ctx context.Context) (TonightFilm, bool, error) {
	var t TonightFilm
	err := s.DB.QueryRowContext(ctx, `SELECT tmdb_id, source, created_at FROM tonight ORDER BY id DESC LIMIT 1`).Scan(&t.TMDBID, &t.Source, &t.At)
	if err == sql.ErrNoRows {
		return t, false, nil
	}
	return t, err == nil, err
}

// SwapEntry is one line in the swap history.
type SwapEntry struct {
	Rejected, Chosen int64
	UserID           int64
	At               string
}

// Swaps returns the swap log, newest first.
func (s *Service) Swaps(ctx context.Context) ([]SwapEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT rejected, chosen, COALESCE(user_id, 0), created_at FROM swaps ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SwapEntry
	for rows.Next() {
		var e SwapEntry
		if err := rows.Scan(&e.Rejected, &e.Chosen, &e.UserID, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
