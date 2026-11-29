package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrBadCode covers unknown, used, revoked and expired sign-up codes alike.
var ErrBadCode = errors.New("auth: invalid sign-up code")

// codeAlphabet is upper case without look-alikes (0/O, 1/I/L).
const codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// SignupCode is one admin-created code as listed in /admin. The code itself
// is never stored, only its hash.
type SignupCode struct {
	ID        int64
	Note      string
	CreatedAt string
	ExpiresAt string
	UsedAt    string
	UsedBy    string // username of the account that used it
	RevokedAt string
}

// Status is "aktiv", "använd", "återkallad" or "utgången".
func (c SignupCode) Status(now time.Time) string {
	switch {
	case c.UsedAt != "":
		return "använd"
	case c.RevokedAt != "":
		return "återkallad"
	case c.ExpiresAt != "" && c.ExpiresAt <= now.UTC().Format(timeFmt):
		return "utgången"
	}
	return "aktiv"
}

// normalizeCode makes "abcd efgh-jkmn" and "ABCD-EFGH-JKMN" the same code.
func normalizeCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(code) {
		if r != '-' && r != ' ' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// CreateSignupCode makes a single-use code (about 59 bits), shown once.
// A zero expires means no expiry.
func (s *Store) CreateSignupCode(ctx context.Context, note string, expires time.Time) (string, error) {
	code, err := randomGroups(codeAlphabet, 3, 4, "-")
	if err != nil {
		return "", err
	}
	var exp any
	if !expires.IsZero() {
		exp = expires.UTC().Format(timeFmt)
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO signup_codes(code_hash, note, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		hashToken(normalizeCode(code)), note, s.now(), exp)
	return code, err
}

// SignupCodes lists every code, newest first.
func (s *Store) SignupCodes(ctx context.Context) ([]SignupCode, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.note, c.created_at, COALESCE(c.expires_at, ''),
		COALESCE(c.used_at, ''), COALESCE(u.username, ''), COALESCE(c.revoked_at, '')
		FROM signup_codes c LEFT JOIN users u ON u.id = c.used_by ORDER BY c.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SignupCode
	for rows.Next() {
		var c SignupCode
		if err := rows.Scan(&c.ID, &c.Note, &c.CreatedAt, &c.ExpiresAt, &c.UsedAt, &c.UsedBy, &c.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// RevokeSignupCode stops an unused code from working.
func (s *Store) RevokeSignupCode(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE signup_codes SET revoked_at = ?
		WHERE id = ? AND used_at IS NULL AND revoked_at IS NULL`, s.now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrBadCode
	}
	return nil
}

// UseSignupCode consumes a code for a new account inside the registration
// transaction. The lookup is by hash, so no plain code is ever compared.
func (s *Store) UseSignupCode(ctx context.Context, tx *sql.Tx, code string, userID int64) error {
	code = normalizeCode(code)
	if code == "" {
		return ErrBadCode
	}
	res, err := tx.ExecContext(ctx, `UPDATE signup_codes SET used_at = ?, used_by = ?
		WHERE code_hash = ? AND used_at IS NULL AND revoked_at IS NULL
		AND (expires_at IS NULL OR expires_at > ?)`, s.now(), userID, hashToken(code), s.now())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrBadCode
	}
	return nil
}
