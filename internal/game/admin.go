package game

import (
	"context"
	"database/sql"
	"strings"

	"filmkvall/internal/movies"
)

type AdminUser struct {
	ID                                     int64
	Username, Name, CreatedAt, LastLoginAt string
	Email                                  string
	Boards                                 int
	HasPassword                            bool
}

type AdminBoard struct {
	BoardSummary
	Members []string
}

func (b AdminBoard) MemberNames() string { return strings.Join(b.Members, ", ") }

type AdminCount struct {
	Label string
	Count int
}

// AdminDashboard contains only board metadata, aggregate counts and finished
// board rankings. No film IDs, player secrets or per-user film data are included.
type AdminDashboard struct {
	Users                         []AdminUser
	Boards                        []AdminBoard
	Collect, Reconcile, InPlay    int
	Finished, Revealed, Hidden    int
	ListItems, Distinct, Reserves int
	Seen, Ratings                 int
	Average                       float64
	Genres, Picks, Both, Pool     []AdminCount
}

// AdminDashboard reads the entire dashboard in a single database snapshot.
func (s *Service) AdminDashboard(ctx context.Context) (AdminDashboard, error) {
	var d AdminDashboard
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		if d.Users, err = adminUsers(ctx, tx); err != nil {
			return err
		}
		if d.Boards, err = adminBoards(ctx, tx); err != nil {
			return err
		}
		for _, b := range d.Boards {
			d.Revealed += b.Revealed
			d.Hidden += b.Total - b.Revealed
			switch {
			case b.Done():
				d.Finished++
			case b.Phase == PhaseBoard:
				d.InPlay++
			case b.Phase == PhaseReconcile:
				d.Reconcile++
			case b.Phase == PhaseCollect:
				d.Collect++
			}
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(DISTINCT tmdb_id),
			(SELECT COUNT(*) FROM bubblare), (SELECT COUNT(*) FROM seen),
			(SELECT COUNT(*) FROM film_ratings), (SELECT COALESCE(AVG(score), 0) FROM film_ratings)
			FROM list_items`).Scan(&d.ListItems, &d.Distinct, &d.Reserves, &d.Seen, &d.Ratings, &d.Average); err != nil {
			return err
		}
		if d.Genres, err = adminGenres(ctx, tx); err != nil {
			return err
		}
		if d.Picks, err = adminRanking(ctx, tx, `SELECT board_id, tmdb_id FROM pot`); err != nil {
			return err
		}
		if d.Both, err = adminRanking(ctx, tx, `SELECT board_id, tmdb_id FROM pot WHERE chosen_by = 3`); err != nil {
			return err
		}
		d.Pool, err = adminRanking(ctx, tx, `SELECT board_id, tmdb_id FROM bubblare`)
		return err
	})
	return d, err
}

func adminUsers(ctx context.Context, q queryer) ([]AdminUser, error) {
	// Player sessions record their creation time and expiry, not activity on each request.
	rows, err := q.QueryContext(ctx, `SELECT u.id, u.username, u.name, u.password_hash IS NOT NULL, u.created_at, COALESCE(u.email, ''),
		COALESCE((SELECT MAX(created_at) FROM sessions WHERE user_id = u.id), ''),
		(SELECT COUNT(*) FROM board_members WHERE user_id = u.id)
		FROM users u ORDER BY u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []AdminUser
	for rows.Next() {
		var u AdminUser
		if err := rows.Scan(&u.ID, &u.Username, &u.Name, &u.HasPassword, &u.CreatedAt, &u.Email, &u.LastLoginAt, &u.Boards); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func adminBoards(ctx context.Context, q queryer) ([]AdminBoard, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+boardCols+`,
		(SELECT COUNT(revealed_at) FROM board_tiles WHERE board_id = b.id),
		(SELECT COUNT(*) FROM board_tiles WHERE board_id = b.id)
		FROM boards b ORDER BY b.created_at DESC, b.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var boards []AdminBoard
	for rows.Next() {
		var b AdminBoard
		if err := scanBoard(rows, &b.Board, &b.Revealed, &b.Total); err != nil {
			return nil, err
		}
		boards = append(boards, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range boards {
		b := &boards[i]
		if err := loadRules(ctx, q, &b.Board); err != nil {
			return nil, err
		}
		b.Members, err = adminBoardMembers(ctx, q, b.ID)
		if err != nil {
			return nil, err
		}
		b.Board.Members = len(b.Members)
	}
	return boards, nil
}

func adminBoardMembers(ctx context.Context, q queryer, board int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT u.name FROM board_members bm
		JOIN users u ON u.id = bm.user_id WHERE bm.board_id = ? ORDER BY bm.position`, board)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func adminGenres(ctx context.Context, q queryer) ([]AdminCount, error) {
	rows, err := q.QueryContext(ctx, `SELECT genre.value, COUNT(*)
		FROM list_items l JOIN movies m ON m.tmdb_id = l.tmdb_id
		JOIN json_each(CASE WHEN json_valid(m.genre_ids) THEN m.genre_ids ELSE '[]' END) genre
		WHERE genre.type = 'integer'
		GROUP BY genre.value ORDER BY COUNT(*) DESC, genre.value`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var genres []AdminCount
	for rows.Next() {
		var id, count int
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		if name := movies.GenreName(id); name != "" {
			genres = append(genres, AdminCount{name, count})
		}
	}
	return genres, rows.Err()
}

func adminRanking(ctx context.Context, q queryer, entries string) ([]AdminCount, error) {
	// Match BoardSummary.Done: a board in the board phase with at least one
	// tile, all scratched. Constrain entries before any title is selected.
	rows, err := q.QueryContext(ctx, `WITH finished AS (
		SELECT b.id FROM boards b JOIN board_tiles t ON t.board_id = b.id
		WHERE b.phase = 'board' GROUP BY b.id HAVING COUNT(*) = COUNT(t.revealed_at)
	), entries AS (`+entries+`)
	SELECT m.title, COUNT(*) FROM entries e JOIN finished f ON f.id = e.board_id
		JOIN movies m ON m.tmdb_id = e.tmdb_id
	GROUP BY m.tmdb_id ORDER BY COUNT(*) DESC, m.title, m.tmdb_id LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ranking []AdminCount
	for rows.Next() {
		var r AdminCount
		if err := rows.Scan(&r.Label, &r.Count); err != nil {
			return nil, err
		}
		ranking = append(ranking, r)
	}
	return ranking, rows.Err()
}
