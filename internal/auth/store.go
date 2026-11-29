// Package auth implements the two fixed user slots, passwords and sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// SessionTTL is how long a login lasts.
const SessionTTL = 60 * 24 * time.Hour

const timeFmt = "2006-01-02 15:04:05"

var (
	ErrNotFound      = errors.New("auth: user not found")
	ErrBadPassword   = errors.New("auth: wrong password")
	ErrNoPassword    = errors.New("auth: password not set yet")
	ErrAlreadySet    = errors.New("auth: password already set")
	ErrPasswordShort = errors.New("auth: password too short")
	ErrNameTaken     = errors.New("auth: name already taken")
)

// User is one of the two fixed slots.
type User struct {
	ID          int64
	Slot        int
	Name        string
	HasPassword bool
}

// Store wraps the database for auth operations.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

// NewStore returns a Store using the real clock.
func NewStore(db *sql.DB) *Store { return &Store{DB: db, Now: time.Now} }

// EnsureUsers creates missing user slots and syncs names that have not been customized.
func (s *Store) EnsureUsers(ctx context.Context, name1, name2 string) error {
	for slot, name := range map[int]string{1: name1, 2: name2} {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO users(slot, name) VALUES (?, ?)
			ON CONFLICT(slot) DO UPDATE SET name = excluded.name
			WHERE users.name_custom = 0 AND users.name <> excluded.name`, slot, name)
		if err != nil {
			return err
		}
	}
	return nil
}

const userCols = `id, slot, name, password_hash IS NOT NULL`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Slot, &u.Name, &u.HasPassword)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// Users returns both users ordered by slot.
func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+userCols+` FROM users ORDER BY slot`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UserBySlot looks up a user by slot (1 or 2).
func (s *Store) UserBySlot(ctx context.Context, slot int) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE slot = ?`, slot))
}

// UserByID looks up a user by id.
func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
}

// RenameUser saves a custom display name if the other slot does not use it.
func (s *Store) RenameUser(ctx context.Context, userID int64, name string) (User, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	var otherName string
	err = tx.QueryRowContext(ctx, `SELECT name FROM users WHERE id <> ?`, userID).Scan(&otherName)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return User{}, err
	}
	if err == nil && strings.EqualFold(name, otherName) {
		return User{}, ErrNameTaken
	}

	u, err := scanUser(tx.QueryRowContext(ctx, `UPDATE users
		SET name = ?, name_custom = 1, updated_at = datetime('now')
		WHERE id = ? RETURNING `+userCols, name, userID))
	if err != nil {
		return User{}, err
	}
	return u, tx.Commit()
}

// SetInitialPassword sets the password for a user that has none yet.
func (s *Store) SetInitialPassword(ctx context.Context, userID int64, pw string) error {
	if len([]rune(pw)) < MinPasswordLen {
		return ErrPasswordShort
	}
	h, err := HashPassword(pw)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE users SET password_hash = ?, updated_at = datetime('now')
		WHERE id = ? AND password_hash IS NULL`, h, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAlreadySet
	}
	return nil
}

// ResetPassword replaces the password with no verification (by design: the
// two users trust each other) and ends all of the user's existing sessions.
func (s *Store) ResetPassword(ctx context.Context, userID int64, pw string) error {
	if len([]rune(pw)) < MinPasswordLen {
		return ErrPasswordShort
	}
	h, err := HashPassword(pw)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, updated_at = datetime('now') WHERE id = ?`, h, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// CheckPassword verifies a user's password.
func (s *Store) CheckPassword(ctx context.Context, userID int64, pw string) error {
	var h sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !h.Valid {
		return ErrNoPassword
	}
	ok, err := VerifyPassword(pw, h.String)
	if err != nil {
		return err
	}
	if !ok {
		return ErrBadPassword
	}
	return nil
}

func hashToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

func newSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CreateSession starts a session and returns the raw cookie token.
func (s *Store) CreateSession(ctx context.Context, userID int64) (string, time.Time, error) {
	tok, err := newSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	exp := s.Now().UTC().Add(SessionTTL)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		hashToken(tok), userID, exp.Format(timeFmt))
	if err != nil {
		return "", time.Time{}, err
	}
	// Opportunistic cleanup of expired sessions.
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, s.Now().UTC().Format(timeFmt))
	return tok, exp, nil
}

// SessionUser resolves a raw cookie token to its user.
func (s *Store) SessionUser(ctx context.Context, tok string) (User, error) {
	if tok == "" {
		return User{}, ErrNotFound
	}
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT u.id, u.slot, u.name, u.password_hash IS NOT NULL
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, hashToken(tok), s.Now().UTC().Format(timeFmt)))
}

// DeleteSession ends a session (logout).
func (s *Store) DeleteSession(ctx context.Context, tok string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(tok))
	return err
}
