package game

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxBoardName is the longest board name in runes.
const MaxBoardName = 60

var ErrBoardName = &Error{400, "Ge brädet ett namn (högst 60 tecken)."}

// Board is one scratch board with its own lists, reconciliation and tiles.
type Board struct {
	ID        int64
	Name      string
	CreatedBy int64
	CreatedAt string
	State
}

// BoardSummary is a board as listed on /brader for one member. Locked is the
// caller's own lock state; the other members' lock state is never included.
type BoardSummary struct {
	Board
	Locked   bool
	Revealed int // revealed tiles (board phase)
	Total    int // tiles on the board (board phase)
}

// Done reports whether every tile has been scratched.
func (b BoardSummary) Done() bool {
	return b.Phase == PhaseBoard && b.Total > 0 && b.Revealed >= b.Total
}

// Status is the Swedish status line for the board card.
func (b BoardSummary) Status() string {
	switch {
	case b.Phase == PhaseCollect:
		return "Samlar"
	case b.Phase == PhaseReconcile:
		return "Lottning"
	case b.Done():
		return "Klart"
	default:
		return fmt.Sprintf("Pågår · %d av %d skrapade", b.Revealed, b.Total)
	}
}

func isMember(ctx context.Context, q queryer, board, uid int64) (bool, error) {
	return exists(ctx, q, `SELECT 1 FROM board_members WHERE board_id = ? AND user_id = ?`, board, uid)
}

// requireMember returns ErrNotFound unless uid is a member of board, so an
// unknown board and someone else's board look the same.
func requireMember(ctx context.Context, q queryer, board, uid int64) error {
	ok, err := isMember(ctx, q, board, uid)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

const boardCols = `b.id, b.name, COALESCE(b.created_by, 0), b.created_at, b.phase, b.slots, b.round`

func scanBoard(sc interface{ Scan(...any) error }, b *Board, extra ...any) error {
	return sc.Scan(append([]any{&b.ID, &b.Name, &b.CreatedBy, &b.CreatedAt, &b.Phase, &b.Slots, &b.Round}, extra...)...)
}

// BoardFor returns the board if uid is a member, else ErrNotFound.
func (s *Service) BoardFor(ctx context.Context, board, uid int64) (Board, error) {
	var b Board
	err := scanBoard(s.DB.QueryRowContext(ctx, `SELECT `+boardCols+` FROM boards b
		JOIN board_members m ON m.board_id = b.id AND m.user_id = ? WHERE b.id = ?`, uid, board), &b)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}
	return b, err
}

// Boards lists the boards uid is a member of, newest first.
func (s *Service) Boards(ctx context.Context, uid int64) ([]BoardSummary, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+boardCols+`, m.locked_at IS NOT NULL,
			(SELECT COUNT(*) FROM board_tiles t WHERE t.board_id = b.id AND t.revealed_at IS NOT NULL),
			(SELECT COUNT(*) FROM board_tiles t WHERE t.board_id = b.id)
		FROM boards b JOIN board_members m ON m.board_id = b.id AND m.user_id = ?
		ORDER BY b.created_at DESC, b.id DESC`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BoardSummary
	for rows.Next() {
		var bs BoardSummary
		if err := scanBoard(rows, &bs.Board, &bs.Locked, &bs.Revealed, &bs.Total); err != nil {
			return nil, err
		}
		out = append(out, bs)
	}
	return out, rows.Err()
}

// CurrentBoard picks the board old URLs and / lead to: the newest board that
// is not finished, else the newest one. ok is false when uid has no boards.
func (s *Service) CurrentBoard(ctx context.Context, uid int64) (Board, bool, error) {
	list, err := s.Boards(ctx, uid)
	if err != nil || len(list) == 0 {
		return Board{}, false, err
	}
	for _, b := range list {
		if !b.Done() {
			return b.Board, true, nil
		}
	}
	return list[0].Board, true, nil
}

// CreateBoard starts a new board in the collect phase. For now every user is
// a member (two fixed slots); with more users this becomes a choice.
func (s *Service) CreateBoard(ctx context.Context, uid int64, name string) (int64, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > MaxBoardName {
		return 0, ErrBoardName
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO boards(name, created_by, created_at) VALUES (?, ?, ?)`, name, uid, s.now())
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO board_members(board_id, user_id, joined_at) SELECT ?, id, ? FROM users`, id, s.now())
		if err != nil {
			return err
		}
		return requireMember(ctx, tx, id, uid)
	})
	return id, err
}
