// Package game holds the rules: private lists, locking, reconciliation,
// the scratch board, swaps and ratings. Every per-user function takes the
// logged-in user's id from the caller and filters on it.
package game

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"time"
)

const (
	MainSize  = 25
	BoardSize = 50
	MaxList   = 150
)

// Phase is the global game phase.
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

// Error is a user-facing (Swedish) rule violation with an HTTP status.
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

var (
	ErrLocked      = &Error{409, "Listan är låst."}
	ErrDuplicate   = &Error{409, "Filmen finns redan i din lista."}
	ErrListFull    = &Error{409, "Listan är full."}
	ErrTooFew      = &Error{409, "Du behöver minst 25 filmer för att låsa listan."}
	ErrBadOrder    = &Error{400, "Ordningen stämmer inte med listan. Ladda om sidan."}
	ErrWrongPhase  = &Error{409, "Det går inte just nu."}
	ErrInPot       = &Error{409, "Den finns redan i potten."}
	ErrOwnDup      = &Error{409, "Du har redan föreslagit den filmen."}
	ErrSubmitted   = &Error{409, "Du har redan skickat in dina förslag."}
	ErrIncomplete  = &Error{409, "Fyll alla platser först."}
	ErrNoSlot      = &Error{404, "Platsen finns inte."}
	ErrNotFound    = &Error{404, "Hittades inte."}
	ErrHidden      = &Error{403, "Brickan är inte skrapad än."}
	ErrNotRevealed = &Error{409, "Brickan måste vara skrapad först."}
	ErrPoolEmpty   = &Error{409, "Det finns inga bubblare."}
	ErrInPool      = &Error{409, "Den finns redan bland bubblarna."}
	ErrOnBoard     = &Error{409, "Den finns redan på brädet."}
	ErrNotSeen     = &Error{409, "Markera filmen som sedd först."}
	ErrBadScore    = &Error{400, "Betyget ska vara 1–10."}
	ErrNotWatched  = &Error{409, "Bara filmer från brädet eller kvällens film kan markeras som sedda."}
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

// State is the global phase plus reconciliation counters.
type State struct {
	Phase Phase
	Slots int
	Round int
}

func getState(ctx context.Context, q queryer) (State, error) {
	var st State
	err := q.QueryRowContext(ctx, `SELECT phase, slots, round FROM game WHERE id = 1`).Scan(&st.Phase, &st.Slots, &st.Round)
	return st, err
}

// State returns the global phase.
func (s *Service) State(ctx context.Context) (State, error) { return getState(ctx, s.DB) }

// userSlot returns the slot (1 or 2) of a user id.
func userSlot(ctx context.Context, q queryer, uid int64) (int, error) {
	var slot int
	err := q.QueryRowContext(ctx, `SELECT slot FROM users WHERE id = ?`, uid).Scan(&slot)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return slot, err
}

// userIDs returns the user ids by slot: [0] = slot 1, [1] = slot 2.
func userIDs(ctx context.Context, q queryer) ([2]int64, error) {
	var ids [2]int64
	rows, err := q.QueryContext(ctx, `SELECT id, slot FROM users ORDER BY slot`)
	if err != nil {
		return ids, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var slot int
		if err := rows.Scan(&id, &slot); err != nil {
			return ids, err
		}
		if slot == 1 || slot == 2 {
			ids[slot-1] = id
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

// Setting returns a boolean app setting.
func (s *Service) Setting(ctx context.Context, key string, def bool) bool {
	var v string
	if err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v); err != nil {
		return def
	}
	return v == "1"
}

// SetSetting stores a boolean app setting.
func (s *Service) SetSetting(ctx context.Context, key string, on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, v)
	return err
}
