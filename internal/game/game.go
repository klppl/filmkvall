// Package game holds the rules: private lists, locking, reconciliation,
// the scratch board, swaps and ratings. Every per-user function takes the
// logged-in user's id from the caller and filters on it.
package game

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"time"
)

const (
	DefaultSize = 50 // films on a board; each main list is half
	MinSize     = 10
	MaxSize     = 100
	MaxList     = 150
)

// Phase is a board's phase.
type Phase string

const (
	PhaseCollect   Phase = "collect"
	PhaseReconcile Phase = "reconcile"
	PhaseBoard     Phase = "board"
)

// Rand is the randomness source; production uses crypto/rand.
type Rand interface{ Intn(n int) int }

// CryptoRand draws uniformly with crypto/rand.
type CryptoRand struct{}

func (CryptoRand) Intn(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err)
	}
	return int(v.Int64())
}

// Error is a user-facing (Swedish) rule violation with an HTTP status. Base,
// when set, is the sentinel a more specific message belongs to, so
// errors.Is(err, ErrTooFew) holds for "Du behöver minst 10 filmer ...".
type Error struct {
	Status int
	Msg    string
	Base   *Error
}

func (e *Error) Error() string { return e.Msg }

func (e *Error) Unwrap() error {
	if e.Base == nil {
		return nil
	}
	return e.Base
}

func errorf(base *Error, format string, args ...any) *Error {
	return &Error{Status: base.Status, Msg: fmt.Sprintf(format, args...), Base: base}
}

var (
	ErrLocked       = &Error{409, "Listan är låst.", nil}
	ErrDuplicate    = &Error{409, "Filmen finns redan i din lista.", nil}
	ErrListFull     = &Error{409, "Listan är full.", nil}
	ErrTooFew       = &Error{409, "Du behöver fler filmer för att låsa listan.", nil}
	ErrQuota        = &Error{409, "Din huvudlista uppfyller inte brädets genrekrav.", nil}
	ErrGenre        = &Error{409, "Passar inte brädets tema.", nil}
	ErrBadOrder     = &Error{400, "Ordningen stämmer inte med listan. Ladda om sidan.", nil}
	ErrWrongPhase   = &Error{409, "Det går inte just nu.", nil}
	ErrInPot        = &Error{409, "Den finns redan i potten.", nil}
	ErrOwnDup       = &Error{409, "Du har redan föreslagit den filmen.", nil}
	ErrSubmitted    = &Error{409, "Du har redan skickat in dina förslag.", nil}
	ErrIncomplete   = &Error{409, "Fyll alla platser först.", nil}
	ErrNoSlot       = &Error{404, "Platsen finns inte.", nil}
	ErrNotFound     = &Error{404, "Hittades inte.", nil}
	ErrHidden       = &Error{403, "Rutan är inte skrapad än.", nil}
	ErrNotRevealed  = &Error{409, "Rutan måste vara skrapad först.", nil}
	ErrPoolEmpty    = &Error{409, "Det finns inga reserver.", nil}
	ErrNoHidden     = &Error{409, "Det finns inga fler rutor att skrapa.", nil}
	ErrRejectedOnce = &Error{409, "Den här filmen har redan bytts ut en gång. Nu blir det den.", nil}
	ErrInPool       = &Error{409, "Den finns redan bland reserverna.", nil}
	ErrOnBoard      = &Error{409, "Den finns redan på brädet.", nil}
	ErrNotSeen      = &Error{409, "Markera filmen som sedd först.", nil}
	ErrBadScore     = &Error{400, "Betyget ska vara 1–10 i halva steg.", nil}
	ErrNotWatched   = &Error{409, "Bara filmer från brädet eller kvällens film kan markeras som sedda.", nil}
)

// Service implements the rules on top of SQLite.
type Service struct {
	DB   *sql.DB
	Rand Rand
	Now  func() time.Time
}

// New returns a Service using crypto/rand.
func New(db *sql.DB) *Service { return &Service{DB: db, Rand: CryptoRand{}, Now: time.Now} }

const timeFmt = "2006-01-02 15:04:05"

func (s *Service) now() string { return s.Now().UTC().Format(timeFmt) }

// withTx runs fn in a transaction. The DB has a single connection, so fn must
// only use tx (never s.DB) to avoid deadlock.
func (s *Service) withTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type queryer interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

// State is a board's phase plus reconciliation counters and its size.
type State struct {
	Phase Phase
	Slots int
	Round int
	Size  int // films on the board
}

// Main is the length of each person's main list: half the board.
func (st State) Main() int { return st.Size / 2 }

func getState(ctx context.Context, q queryer, board int64) (State, error) {
	var st State
	err := q.QueryRowContext(ctx, `SELECT phase, slots, round, size FROM boards WHERE id = ?`, board).Scan(&st.Phase, &st.Slots, &st.Round, &st.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNotFound
	}
	return st, err
}

// State returns a board's phase.
func (s *Service) State(ctx context.Context, board int64) (State, error) {
	return getState(ctx, s.DB, board)
}

// memberPosition returns a member's position on a board: 1 for the creator,
// 2 for the partner who accepted the invite.
func memberPosition(ctx context.Context, q queryer, board, uid int64) (int, error) {
	var pos int
	err := q.QueryRowContext(ctx, `SELECT position FROM board_members WHERE board_id = ? AND user_id = ?`, board, uid).Scan(&pos)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return pos, err
}

// userIDs returns a board's member ids by position: [0] = position 1 (the
// creator), [1] = position 2 (0 until a partner joins). Reconciliation is
// two-person; the pot's chosen_by mask is position based (bit 1 = position 1).
func userIDs(ctx context.Context, q queryer, board int64) ([2]int64, error) {
	var ids [2]int64
	rows, err := q.QueryContext(ctx, `SELECT user_id, position FROM board_members WHERE board_id = ? ORDER BY position`, board)
	if err != nil {
		return ids, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var pos int
		if err := rows.Scan(&id, &pos); err != nil {
			return ids, err
		}
		if pos == 1 || pos == 2 {
			ids[pos-1] = id
		}
	}
	return ids, rows.Err()
}

func int64s(ctx context.Context, q queryer, query string, args ...any) ([]int64, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func exists(ctx context.Context, q queryer, query string, args ...any) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT EXISTS(`+query+`)`, args...).Scan(&n)
	return n == 1, err
}

// Setting returns a user's boolean setting. Settings used to be global (two
// users), so an old global value is the fallback before def.
func (s *Service) Setting(ctx context.Context, uid int64, key string, def bool) bool {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key IN (?, ?)
		ORDER BY key = ? DESC LIMIT 1`, userKey(uid, key), key, userKey(uid, key)).Scan(&v)
	if err != nil {
		return def
	}
	return v == "1"
}

// SetSetting stores a user's boolean setting.
func (s *Service) SetSetting(ctx context.Context, uid int64, key string, on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, userKey(uid, key), v)
	return err
}

func userKey(uid int64, key string) string { return fmt.Sprintf("%s:%d", key, uid) }
