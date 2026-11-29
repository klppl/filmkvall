// Package auth implements accounts, passwords, sessions and sign-up codes.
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
	ErrNotFound           = errors.New("auth: user not found")
	ErrBadPassword        = errors.New("auth: wrong password")
	ErrNoPassword         = errors.New("auth: no password set")
	ErrPasswordShort      = errors.New("auth: password too short")
	ErrPasswordLong       = errors.New("auth: password too long")
	ErrUsername           = errors.New("auth: invalid username")
	ErrUsernameTaken      = errors.New("auth: username taken")
	ErrDisplayName        = errors.New("auth: display name length")
	ErrDisplayNameControl = errors.New("auth: control character in display name")
)

// User is an account. Username is the login name; Name is the display name
// shown to board partners.
type User struct {
	ID          int64
	Username    string
	Name        string
	HasPassword bool
	CreatedAt   string
}

// Store wraps the database for auth operations.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

// NewStore returns a Store using the real clock.
func NewStore(db *sql.DB) *Store { return &Store{DB: db, Now: time.Now} }

func (s *Store) now() string { return s.Now().UTC().Format(timeFmt) }

type queryer interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

const userCols = `u.id, u.username, u.name, u.password_hash IS NOT NULL, u.created_at`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.Name, &u.HasPassword, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// NormalizeUsername lowercases and validates a username: 3-32 characters of
// a-z 0-9 . _ -, starting with a letter or digit.
func NormalizeUsername(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) < 3 || len(s) > 32 {
		return "", ErrUsername
	}
	for i, r := range s {
		alnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if !alnum && (i == 0 || (r != '.' && r != '_' && r != '-')) {
			return "", ErrUsername
		}
	}
	return s, nil
}

// Users returns every account, oldest first. Only the admin dashboard may
// use it: players never see a list of users.
func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+userCols+` FROM users u ORDER BY u.id`)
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

// UserByID looks up a user by id.
func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.id = ?`, id))
}

// UserByUsername looks up a user by (case-insensitive) username.
func (s *Store) UserByUsername(ctx context.Context, username string) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.username = ?`,
		strings.ToLower(strings.TrimSpace(username))))
}

// CountUsers returns the number of accounts.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// CreateUser inserts an account without credentials inside tx; the login
// method adds its credential in the same transaction. username must already
// be normalized and name validated (see CleanDisplayName).
func (s *Store) CreateUser(ctx context.Context, tx *sql.Tx, username, name string) (User, error) {
	u, err := scanUser(tx.QueryRowContext(ctx, `INSERT INTO users(username, name, created_at, updated_at)
		VALUES (?, ?, ?, ?) ON CONFLICT(username) DO NOTHING
		RETURNING id, username, name, password_hash IS NOT NULL, created_at`, username, name, s.now(), s.now()))
	if errors.Is(err, ErrNotFound) {
		return u, ErrUsernameTaken
	}
	return u, err
}

// RenameUser saves a new display name. Display names need not be unique.
func (s *Store) RenameUser(ctx context.Context, userID int64, name string) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `UPDATE users SET name = ?, updated_at = ? WHERE id = ?
		RETURNING id, username, name, password_hash IS NOT NULL, created_at`, name, s.now(), userID))
}

// SetPassword sets a user's password inside q (a tx or the DB).
func (s *Store) SetPassword(ctx context.Context, q queryer, userID int64, pw string) error {
	if err := CheckPasswordRules(pw); err != nil {
		return err
	}
	h, err := HashPassword(pw)
	if err != nil {
		return err
	}
	res, err := q.ExecContext(ctx, `UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`, h, s.now(), userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ResetPassword is the admin reset: it replaces the password and ends all of
// the user's sessions.
func (s *Store) ResetPassword(ctx context.Context, userID int64, pw string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.SetPassword(ctx, tx, userID, pw); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// ChangePassword replaces the password after checking the current one and
// ends every other session of the user (keepToken is the caller's cookie).
func (s *Store) ChangePassword(ctx context.Context, userID int64, current, next, keepToken string) error {
	if err := s.CheckPassword(ctx, userID, current); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.SetPassword(ctx, tx, userID, next); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, hashToken(keepToken)); err != nil {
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

// dummyHash is verified against when the username does not exist, so a
// failed login takes about as long either way.
var dummyHash, _ = HashPassword("filmkvall-timing-equalizer")

// Login checks username and password. Unknown users and wrong passwords give
// the same ErrBadPassword; ErrNoPassword means the account has no password
// (e.g. created before passwords were required) and needs an admin reset.
func (s *Store) Login(ctx context.Context, username, pw string) (User, error) {
	u, err := s.UserByUsername(ctx, username)
	if errors.Is(err, ErrNotFound) {
		_, _ = VerifyPassword(pw, dummyHash)
		return User{}, ErrBadPassword
	}
	if err != nil {
		return User{}, err
	}
	if err := s.CheckPassword(ctx, u.ID, pw); err != nil {
		return User{}, err
	}
	return u, nil
}

// RevokeSessions ends every session of a user.
func (s *Store) RevokeSessions(ctx context.Context, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

func hashToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

// HashToken is the SHA-256 (hex) used to store session, invite and other
// bearer tokens.
func HashToken(tok string) string { return hashToken(tok) }

// NewToken returns 32 random bytes, base64url without padding.
func NewToken() (string, error) { return newSessionToken() }

func newSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CreateSession starts a session and returns the raw cookie token.
func (s *Store) CreateSession(ctx context.Context, userID int64) (string, time.Time, error) {
	return s.createSession(ctx, s.DB, userID, SessionTTL)
}

// CreateSessionTTL is CreateSession with a chosen lifetime.
func (s *Store) CreateSessionTTL(ctx context.Context, userID int64, ttl time.Duration) (string, time.Time, error) {
	return s.createSession(ctx, s.DB, userID, ttl)
}

func (s *Store) createSession(ctx context.Context, q queryer, userID int64, ttl time.Duration) (string, time.Time, error) {
	tok, err := newSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	exp := s.Now().UTC().Add(ttl)
	_, err = q.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		hashToken(tok), userID, s.now(), exp.Format(timeFmt))
	if err != nil {
		return "", time.Time{}, err
	}
	// Opportunistic cleanup of expired sessions.
	_, _ = q.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, s.now())
	return tok, exp, nil
}

// SessionUser resolves a raw cookie token to its user.
func (s *Store) SessionUser(ctx context.Context, tok string) (User, error) {
	if tok == "" {
		return User{}, ErrNotFound
	}
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+`
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, hashToken(tok), s.now()))
}

// DeleteSession ends a session (logout).
func (s *Store) DeleteSession(ctx context.Context, tok string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(tok))
	return err
}
